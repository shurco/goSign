// Package sign seals finished PDF files with a PAdES signature.
package sign

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/digitorus/pdfsign"

	"github.com/shurco/firmisto/pkg/netguard"
)

// tsaTimeout is how long a time service may take.
const tsaTimeout = 30 * time.Second

// ErrTSA means that the time service did not answer or answered wrong. The text has no part of its
// answer: whoever controls the service could write anything there.
var ErrTSA = errors.New("sign: the time service failed")

// TSA is a time service (RFC 3161).
type TSA struct{ URL, User, Password string }

// Options are the key and the texts of a seal.
type Options struct {
	Signer crypto.Signer
	Cert   *x509.Certificate
	Chain  []*x509.Certificate // the issuer of Cert first, without the root
	Name   string              // who seals
	Reason string
	TSA    *TSA // nil: level B-B
}

// Level is the PAdES level of a file that Seal makes with the options.
func Level(o Options) string {
	if o.TSA != nil {
		return "B-T"
	}
	return "B-B"
}

// Seal adds the first and only signature to a file. It certifies the file and allows no change after
// it. The bytes of data stay as they are, the signature comes after them. If the time service fails,
// the file is not sealed: it never gets a lower level than the options ask for.
func Seal(ctx context.Context, data []byte, o Options) ([]byte, error) {
	if o.Signer == nil || o.Cert == nil {
		return nil, errors.New("sign: a key and its certificate are needed")
	}
	if !IsKeyOf(o.Signer, o.Cert) {
		return nil, errors.New("sign: the certificate is for another key")
	}

	doc, err := pdfsign.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	// The library refuses a certification if the file has a signature.
	seal := doc.Sign(o.Signer, o.Cert, o.Chain...).
		Type(pdfsign.CertificationSignature).Permission(pdfsign.NoChanges).Format(pdfsign.PAdES_B).
		SignerName(o.Name).Reason(o.Reason)

	if o.TSA != nil {
		// The library connects with a client of its own, so the address is checked here every time.
		// It follows redirects unchecked: the administrator of the server has chosen the service.
		if err := netguard.CheckURL(ctx, o.TSA.URL, netguard.Internal); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrTSA, err)
		}
		ctx, cancel := context.WithTimeout(ctx, tsaTimeout)
		defer cancel()
		seal.Format(pdfsign.PAdES_B_T).Timestamp(o.TSA.URL).TimestampAuth(o.TSA.User, o.TSA.Password).Context(ctx)
	}

	var sealed bytes.Buffer
	if _, err := doc.Write(&sealed); err != nil {
		return nil, sealError(err)
	}
	return sealed.Bytes(), nil
}

// sealError finds the errors of the time service. The library has only texts for them, and puts the
// answer of the service at their end.
func sealError(err error) error {
	const refused = "non success response ("
	text := err.Error()
	if !strings.Contains(text, "get timestamp: ") && !strings.Contains(text, "parse timestamp") {
		return fmt.Errorf("sign: %w", err)
	}
	if _, ok := errors.AsType[*url.Error](err); ok {
		return fmt.Errorf("%w: no answer", ErrTSA)
	}
	if _, answer, ok := strings.Cut(text, refused); ok {
		status, _, _ := strings.Cut(answer, ")") // the number, before the answer
		return fmt.Errorf("%w: status %s", ErrTSA, status)
	}
	return fmt.Errorf("%w: wrong answer", ErrTSA)
}
