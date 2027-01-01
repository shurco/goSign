package trust

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/internal/models"
)

const (
	settingsFile = "SecuritySettings.xml"
	maxSettings  = 100 << 20 // unpacked, the largest one has 10 MB in 2026
)

// deleted is the action for a certificate that Acrobat has to forget: Adobe or a country withdrew it.
// Adobe does not document the values. In the lists of December 2026 almost half of the entries have
// this one, and other readers of the lists leave them out too.
const deleted = 3

type securitySettings struct {
	Identities []struct {
		ImportAction int    `xml:"ImportAction"`
		Certificate  string `xml:"Certificate"`
		Root         int    `xml:"Trust>Root"` // 1: a signature may rely on it
	} `xml:"TrustedIdentities>Identity"`
}

// parse reads the certificates that signatures may rely on. A list without any is an error.
func parse(file []byte) (certs []models.TrustCert, err error) {
	defer func() {
		if recover() != nil { // the library has panics for damaged files
			certs, err = nil, errors.New("the file is damaged")
		}
	}()

	text, err := attachment(file, settingsFile)
	if err != nil {
		return nil, err
	}
	var settings securitySettings
	if err := xml.Unmarshal(text, &settings); err != nil {
		return nil, fmt.Errorf("read %s: %w", settingsFile, err)
	}
	for _, identity := range settings.Identities {
		if identity.ImportAction == deleted || identity.Root != 1 {
			continue
		}
		der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(identity.Certificate))
		if err != nil {
			return nil, errors.New("a certificate is not base64")
		}
		cert, err := pkcs7.ParseCertificate(der)
		if err != nil {
			continue // some have curves that neither Go nor the shim knows
		}
		certs = append(certs, models.TrustCert{Name: cert.Subject.CommonName, DER: cert.Raw})
	}
	if len(certs) == 0 {
		return nil, errors.New("the list has no certificates")
	}
	return certs, nil
}

// attachment returns a file inside of a PDF.
func attachment(file []byte, name string) ([]byte, error) {
	reader, err := pdf.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		return nil, fmt.Errorf("read the PDF: %w", err)
	}
	names := reader.Trailer().Key("Root").Key("Names").Key("EmbeddedFiles").Key("Names") // name, file, name, file
	for i := 0; i+1 < names.Len(); i += 2 {
		if names.Index(i).Text() != name {
			continue
		}
		stream := names.Index(i + 1).Key("EF").Key("F")
		content, err := io.ReadAll(io.LimitReader(stream.Reader(), maxSettings+1))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		if len(content) > maxSettings {
			return nil, fmt.Errorf("%s is too large", name)
		}
		return content, nil
	}
	return nil, fmt.Errorf("the PDF has no %s", name)
}
