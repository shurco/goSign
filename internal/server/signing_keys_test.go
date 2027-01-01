package server

import (
	"bytes"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"testing"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/internal/testutil"
)

const (
	signingKeys     = "/v1/settings/signing-keys"
	keyFilePassword = "hidden-password"
	formBoundary    = "form-of-a-test"
)

// standCert is one certificate for all stands.
var standCert = sync.OnceValue(func() *testutil.Cert {
	return testutil.NewCert("Acme", testutil.ECKey(elliptic.P256()), nil, nil)
})

// form is the body of a form with a key file, for accessApp.send.
func form(t *testing.T, file []byte, values map[string]string) string {
	t.Helper()
	return formWith(t, "file", "key.p12", file, values)
}

// formWith is the body of a form with a file in the field.
func formWith(t *testing.T, field, filename string, file []byte, values map[string]string) string {
	t.Helper()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.SetBoundary(formBoundary); err != nil {
		t.Fatal(err)
	}
	for name, value := range values {
		if err := w.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(file); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

// keyForm is the body of a request that loads the key.
func keyForm(t *testing.T, cert *testutil.Cert, name string) string {
	t.Helper()

	file, err := pkcs12.Modern2023.Encode(cert.Key, cert.Certificate, nil, keyFilePassword)
	if err != nil {
		t.Fatalf("make a PKCS#12 file: %v", err)
	}
	return form(t, file, map[string]string{"password": keyFilePassword, "name": name})
}

func keyOf(t *testing.T, got answer, status int) sealing.KeyInfo {
	t.Helper()

	var key sealing.KeyInfo
	if err := json.Unmarshal(got.Data, &key); err != nil || got.status != status || key.ID == "" {
		t.Fatalf("signing key: %d %s, want %d with a key", got.status, got.body, status)
	}
	return key
}

func TestKeys_MemberForbidden(t *testing.T) {
	app := newAccessApp(t)
	org := app.organization(t, models.OrganizationRoleMember)
	body := keyForm(t, standCert(), "")
	key := keyOf(t, app.send(t, as(t, testutil.User1, org), http.MethodPost, signingKeys+"/import", body), http.StatusCreated)

	for name, sender := range map[string]auth{"member": as(t, testutil.User2, org), "API key": app.asKey(t, org)} {
		for _, r := range []settingsRequest{
			{http.MethodGet, signingKeys, ""},
			{http.MethodPost, signingKeys + "/generate", ""},
			{http.MethodPost, signingKeys + "/import", body},
			{http.MethodPost, signingKeys + "/" + key.ID + "/activate", ""},
			{http.MethodGet, signingKeys + "/" + key.ID + "/certificate", ""},
		} {
			if got := app.send(t, sender, r.method, r.path, r.body); got.status != http.StatusForbidden || got.Code != "forbidden" {
				t.Errorf("%s: %s %s: %d %s, want 403", name, r.method, r.path, got.status, got.body)
			}
		}
	}
}

// Neither an answer nor the log has a private key or the password of a file.
func TestKeys_NoSecretInAnswers(t *testing.T) {
	log := testutil.CaptureLog(t) // before the app, which keeps its logger
	app := newAccessApp(t)
	owner := as(t, testutil.User1, "")
	pkcs8, err := x509.MarshalPKCS8PrivateKey(standCert().Key)
	if err != nil {
		t.Fatal(err)
	}
	body := keyForm(t, standCert(), "Contracts")
	var answers strings.Builder
	send := func(method, path, body string) answer {
		got := app.send(t, owner, method, path, body)
		answers.WriteString(got.body + "\n")
		return got
	}

	loaded := keyOf(t, send(http.MethodPost, signingKeys+"/import", body), http.StatusCreated)
	if loaded.Kind != "imported" || loaded.Name != "Contracts" || !loaded.Active {
		t.Errorf("loaded key = %+v", loaded)
	}
	made := keyOf(t, send(http.MethodPost, signingKeys+"/generate", ""), http.StatusCreated)
	if made.Kind != "generated" || !made.Active {
		t.Errorf("new key = %+v", made)
	}
	if back := keyOf(t, send(http.MethodPost, signingKeys+"/"+loaded.ID+"/activate", ""), http.StatusOK); !back.Active {
		t.Errorf("activated key = %+v", back)
	}
	if got := send(http.MethodGet, signingKeys, ""); got.status != http.StatusOK || !strings.Contains(got.body, loaded.ID) || !strings.Contains(got.body, made.ID) {
		t.Errorf("list: %d %s, want both keys", got.status, got.body)
	}
	certificate := send(http.MethodGet, signingKeys+"/"+loaded.ID+"/certificate", "")
	if certificate.status != http.StatusOK || certificate.header.Get("Content-Type") != "application/x-pem-file" ||
		!strings.HasPrefix(certificate.body, "-----BEGIN CERTIFICATE-----") {
		t.Errorf("certificate: %d %s", certificate.status, certificate.body)
	}
	broken := strings.Replace(body, keyFilePassword, keyFilePassword+"-wrong", 1)
	if got := send(http.MethodPost, signingKeys+"/import", broken); got.status != http.StatusUnprocessableEntity || got.Code != "key_password_wrong" {
		t.Errorf("wrong password: %d %s", got.status, got.body)
	}
	app.exec(t, `UPDATE signing_key SET cert_der = 'damaged'`)
	if got := send(http.MethodGet, signingKeys, ""); got.status != http.StatusInternalServerError {
		t.Errorf("damaged certificate: %d %s", got.status, got.body)
	}

	if !strings.Contains(log.String(), signingKeys) {
		t.Fatal("the log has no request, so the search proves nothing")
	}
	for name, text := range map[string]string{"answers": answers.String(), "log": log.String()} {
		for _, secret := range []string{keyFilePassword, "PRIVATE", "private", "enc:v1:", base64.StdEncoding.EncodeToString(pkcs8)[:60]} {
			if strings.Contains(text, secret) {
				t.Errorf("the %s: %q is there", name, secret)
			}
		}
	}
}

func TestKeys_ImportForm(t *testing.T) {
	app := newAccessApp(t)
	owner := as(t, testutil.User1, "")
	path := signingKeys + "/import"

	for _, tt := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"JSON", `{"password":"x"}`, http.StatusBadRequest, "validation_failed"},
		{"too large", form(t, make([]byte, 64<<10+1), nil), http.StatusUnprocessableEntity, "key_file_invalid"},
		{"long password", form(t, nil, map[string]string{"password": strings.Repeat("a", 1025)}), http.StatusBadRequest, "validation_failed"},
		{"longest password", form(t, nil, map[string]string{"password": strings.Repeat("a", 1024)}), http.StatusUnprocessableEntity, "key_file_invalid"},
		{"zero byte in the name", keyForm(t, standCert(), "a\x00"), http.StatusBadRequest, "validation_failed"},
		{"broken name", keyForm(t, standCert(), "\xff"), http.StatusBadRequest, "validation_failed"},
		{"long name", keyForm(t, standCert(), strings.Repeat("я", 101)), http.StatusBadRequest, "validation_failed"},
	} {
		if got := app.send(t, owner, http.MethodPost, path, tt.body); got.status != tt.status || got.Code != tt.code {
			t.Errorf("%s: %d %s, want %d %s", tt.name, got.status, got.body, tt.status, tt.code)
		}
	}
	keyOf(t, app.send(t, owner, http.MethodPost, path, keyForm(t, standCert(), strings.Repeat("я", 100))), http.StatusCreated)
}
