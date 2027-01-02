package config

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

// secretKey is a valid FIRMISTO_SECRET_KEY.
var secretKey = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))

func TestSplitCommaNonEmpty(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{",,,", nil},
		{"a", []string{"a"}},
		{"a, b ,c", []string{"a", "b", "c"}},
		{"  ,x,  y,", []string{"x", "y"}},
	}
	for _, tt := range tests {
		got := splitCommaNonEmpty(tt.in)
		if len(got) == 0 && len(tt.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("splitCommaNonEmpty(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestGetenvBool(t *testing.T) {
	cases := map[string]bool{
		"":      false,
		"true":  true,
		"True":  true,
		"1":     true,
		"yes":   true,
		"false": false,
		"0":     false,
		"no":    false,
	}
	for raw, want := range cases {
		t.Setenv(envPrefix+"TEST_FLAG", raw)
		def := !want // choose default opposite of want so we verify parsing, not default
		if raw == "" {
			def = want
		}
		if got := getenvBool("TEST_FLAG", def); got != want {
			t.Errorf("getenvBool(%q, default=%v) = %v, want %v", raw, def, got, want)
		}
	}
}

func TestLoadRequiresJWTSecret(t *testing.T) {
	t.Setenv(envPrefix+"JWT_SECRET", "")
	if err := Load(); err == nil {
		t.Fatal("Load() must fail when JWT_SECRET is empty")
	}
}

// The key is never made up: a new one after a restart could not read the secrets of the first.
func TestConfig_SecretKeyRequired(t *testing.T) {
	encode := func(size int) string { return base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", size))) }

	for _, devMode := range []string{"false", "true"} {
		t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
		t.Setenv(envPrefix+"APP_URL", "https://app.example.com")
		t.Setenv(envPrefix+"DEV_MODE", devMode)

		for name, value := range map[string]string{
			"missing": "", "short": encode(31), "long": encode(33), "not base64": strings.Repeat("?", 44), "plain text": strings.Repeat("k", 32),
		} {
			t.Setenv(envPrefix+"SECRET_KEY", value)
			err := Load()
			if err == nil || !strings.Contains(err.Error(), "FIRMISTO_SECRET_KEY") || !strings.Contains(err.Error(), "openssl rand -base64 32") {
				t.Errorf("%s key, dev mode %s: %v, want an error that tells how to make a key", name, devMode, err)
			} else if value != "" && strings.Contains(err.Error(), value) {
				t.Errorf("%s key: the error has the key in it", name)
			}
		}

		t.Setenv(envPrefix+"SECRET_KEY", secretKey)
		if err := Load(); err != nil || string(Data().SecretKey[:]) != strings.Repeat("k", 32) {
			t.Errorf("good key, dev mode %s: %v", devMode, err)
		}
	}
}

func TestLoad_AppURL(t *testing.T) {
	tests := []struct {
		name, devMode, value string
		want                 string // empty: Load must fail and name the variable
	}{
		{"missing", "false", "", ""},
		{"without a scheme", "false", "app.example.com", ""},
		{"another scheme", "true", "ftp://app.example.com", ""},
		{"without a host", "true", "https://", ""},
		{"a port without a host", "true", "https://:8080", ""},
		{"https", "false", "https://app.example.com/", "https://app.example.com"},
		{"http with a port", "false", "http://localhost:8080", "http://localhost:8080"},
		{"default of the dev mode", "true", "", "http://localhost:5173"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
			t.Setenv(envPrefix+"SECRET_KEY", secretKey)
			t.Setenv(envPrefix+"DEV_MODE", tt.devMode)
			t.Setenv(envPrefix+"APP_URL", tt.value)

			err := Load()
			if tt.want == "" {
				if err == nil || !strings.Contains(err.Error(), "FIRMISTO_APP_URL") {
					t.Fatalf("Load() = %v, want an error that names FIRMISTO_APP_URL", err)
				}
				return
			}
			if err != nil || Data().AppURL != tt.want {
				t.Errorf("AppURL = %q, %v, want %q", Data().AppURL, err, tt.want)
			}
		})
	}
}

// Fiber only logs a proxy it cannot read, and the server would start with the wrong addresses.
func TestConfig_BadTrustedProxy(t *testing.T) {
	tests := []struct {
		value string
		want  []string // nil: Load must fail and name the variable
	}{
		{"10.21.0.0/33", nil},
		{"10.21.0/16", nil},
		{"nginx", nil},
		{"*", nil},
		{"10.21.0.2:80", nil},
		{"10.21.0.2, 10.21.0.300", nil},
		{"::ffff:10.21.0.0/112", nil}, // would match no address
		{"0.0.0.0/0", nil},            // everybody could forge the address
		{"10.21.0.2, ::/0", nil},
		{"", []string{}},
		{" 10.21.0.2 ,,2001:DB8::1, 192.0.2.0/24,2001:db8:a::/48", []string{"10.21.0.2/32", "2001:db8::1/128", "192.0.2.0/24", "2001:db8:a::/48"}},
		{"::ffff:10.21.0.2", []string{"10.21.0.2/32"}},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
			t.Setenv(envPrefix+"SECRET_KEY", secretKey)
			t.Setenv(envPrefix+"APP_URL", "https://app.example.com")
			t.Setenv(envPrefix+"TRUSTED_PROXIES", tt.value)

			err := Load()
			if tt.want == nil {
				if err == nil || !strings.Contains(err.Error(), "FIRMISTO_TRUSTED_PROXIES") {
					t.Fatalf("Load() = %v, want an error that names FIRMISTO_TRUSTED_PROXIES", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() = %v", err)
			}
			got := []string{}
			for _, proxy := range Data().TrustedProxies {
				got = append(got, proxy.String())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("TrustedProxies = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConfig_AllowedPrivateNets(t *testing.T) {
	t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
	t.Setenv(envPrefix+"SECRET_KEY", secretKey)
	t.Setenv(envPrefix+"APP_URL", "https://app.example.com")

	for _, value := range []string{"10.0.0.0/33", "intranet", "::ffff:10.0.0.0/112", "0.0.0.0/0", "10.0.0.5, ::/0"} {
		t.Setenv(envPrefix+"ALLOWED_PRIVATE_NETS", value)
		if err := Load(); err == nil || !strings.Contains(err.Error(), "FIRMISTO_ALLOWED_PRIVATE_NETS") {
			t.Errorf("%q: Load() = %v, want an error that names FIRMISTO_ALLOWED_PRIVATE_NETS", value, err)
		}
	}

	for value, want := range map[string]string{"": "[]", "10.0.0.5, fd12::/16": "[10.0.0.5/32 fd12::/16]"} {
		t.Setenv(envPrefix+"ALLOWED_PRIVATE_NETS", value)
		if err := Load(); err != nil {
			t.Fatalf("%q: Load() = %v", value, err)
		}
		if got := fmt.Sprint(Data().AllowedPrivateNets); got != want {
			t.Errorf("%q: AllowedPrivateNets = %s, want %s", value, got, want)
		}
	}
}

func TestLoadAppliesDevCORSOriginsWhenDevMode(t *testing.T) {
	t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
	t.Setenv(envPrefix+"SECRET_KEY", secretKey)
	t.Setenv(envPrefix+"DEV_MODE", "true")
	t.Setenv(envPrefix+"CORS_ALLOWED_ORIGINS", "")

	if err := Load(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := append([]string(nil), Data().CORSAllowedOrigins...)
	sort.Strings(got)
	want := append([]string(nil), defaultDevCORSOrigins...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dev-mode CORS origins mismatch:\n got:  %v\n want: %v", got, want)
	}
}

func TestLoadRespectsExplicitCORSOrigins(t *testing.T) {
	t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
	t.Setenv(envPrefix+"SECRET_KEY", secretKey)
	t.Setenv(envPrefix+"DEV_MODE", "true")
	t.Setenv(envPrefix+"CORS_ALLOWED_ORIGINS", "https://example.com, https://foo.bar")

	if err := Load(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"https://example.com", "https://foo.bar"}
	if !reflect.DeepEqual(Data().CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", Data().CORSAllowedOrigins, want)
	}
}

func TestLoad_SourceURL(t *testing.T) {
	tests := []struct {
		name, value string
		want        string // empty: Load must fail and name the variable
	}{
		{"default", "", "https://github.com/shurco/firmisto"},
		{"a changed version", "https://git.example.com/me/firmisto", "https://git.example.com/me/firmisto"},
		{"not a web address", "javascript:alert(1)", ""},
		{"without a scheme", "git.example.com/me", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
			t.Setenv(envPrefix+"SECRET_KEY", secretKey)
			t.Setenv(envPrefix+"APP_URL", "https://app.example.com")
			t.Setenv(envPrefix+"SOURCE_URL", tt.value)

			err := Load()
			if tt.want == "" {
				if err == nil || !strings.Contains(err.Error(), "FIRMISTO_SOURCE_URL") {
					t.Fatalf("Load() = %v, want an error that names FIRMISTO_SOURCE_URL", err)
				}
				return
			}
			if err != nil || Data().SourceURL != tt.want {
				t.Errorf("SourceURL = %q, %v, want %q", Data().SourceURL, err, tt.want)
			}
		})
	}
}

// Both calls to other hosts are made unless the operator turns them off.
func TestLoad_OutgoingChecks(t *testing.T) {
	for value, want := range map[string]bool{"": true, "true": true, "false": false, "0": false} {
		t.Setenv(envPrefix+"JWT_SECRET", "test-secret")
		t.Setenv(envPrefix+"SECRET_KEY", secretKey)
		t.Setenv(envPrefix+"APP_URL", "https://app.example.com")
		t.Setenv(envPrefix+"TRUST_LIST_DOWNLOAD", value)
		t.Setenv(envPrefix+"REVOCATION_CHECK", value)

		if err := Load(); err != nil {
			t.Fatalf("Load() = %v", err)
		}
		if cfg := Data(); cfg.TrustListDownload != want || cfg.RevocationCheck != want {
			t.Errorf("%q: TrustListDownload = %v, RevocationCheck = %v, want %v", value, cfg.TrustListDownload, cfg.RevocationCheck, want)
		}
	}
}
