package sealing

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"slices"
	"time"

	"github.com/gofiber/fiber/v3"
	"software.sslmate.com/src/go-pkcs12"

	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	minRSABits = 2048
	maxRSABits = 8192 // a larger one would keep the worker busy with every document

	maxFileCerts = 20 // more would take seconds to put in order, and the issuers go into every seal
)

// Reasons to refuse a file. The texts of the library can quote the file, so they are not here.
var (
	errKeyFile        = refusal(webutil.CodeKeyFileInvalid, "This is not a PKCS#12 file (.p12 or .pfx), or it is damaged")
	errKeyRounds      = refusal(webutil.CodeKeyFileInvalid, "The password protection of the file takes too many iterations. Export the file again with fewer")
	errKeyCerts       = refusal(webutil.CodeKeyFileInvalid, "The file has more than 20 certificates. Export it again with only the certificate of the key and its issuers")
	errKeyPassword    = refusal(webutil.CodeKeyPasswordWrong, "The password of the file is wrong")
	errKeyMissing     = refusal(webutil.CodeKeyMissing, "The file has no private key for its certificate")
	errCertExpired    = refusal(webutil.CodeCertExpired, "The certificate in the file has expired")
	errCertNotYet     = refusal(webutil.CodeCertNotYetValid, "The certificate in the file is not valid yet")
	errCertNotForSign = refusal(webutil.CodeCertNotForSigning, "The certificate is not for signing documents")
	errKeyWeak        = refusal(webutil.CodeKeyTooWeak, "The key must be RSA with 2048 to 8192 bits, or ECDSA P-256, P-384 or P-521")

	errReadersBusy = fiber.NewError(fiber.StatusServiceUnavailable, "The server is busy with other key files. Try again later")
)

func refusal(code, message string) error {
	return webutil.NewError(fiber.StatusUnprocessableEntity, code, message)
}

// keyFile is a private key and its certificate.
type keyFile struct {
	signer crypto.Signer
	cert   *x509.Certificate
	chain  []*x509.Certificate // the issuer of cert first, without the root
}

// maxReadersWait is the longest wait for a place among the readers.
const maxReadersWait = 10 * time.Second

// readers has a place for every file that is being read. Our copy of the library limits the work for
// the password and the key, and maxFileCerts the work for the certificates. A crafted file still takes
// a processor for seconds, and everybody who signs up can send it.
var readers = make(chan struct{}, 2)

// readKeyFile reads a file of a user when there is a place for it.
func readKeyFile(ctx context.Context, p12 []byte, password string) (keyFile, error) {
	ctx, cancel := context.WithTimeout(ctx, maxReadersWait)
	defer cancel()

	select {
	case readers <- struct{}{}:
		defer func() { <-readers }()
		return decodeKeyFile(p12, password)
	case <-ctx.Done():
		return keyFile{}, errReadersBusy
	}
}

func decodeKeyFile(p12 []byte, password string) (keyFile, error) {
	private, first, others, err := pkcs12.DecodeChain(p12, password)
	switch {
	case err == nil:
	case errors.Is(err, pkcs12.ErrIncorrectPassword), errors.Is(err, pkcs12.ErrDecryption):
		return keyFile{}, errKeyPassword
	case errors.Is(err, pkcs12.ErrTooManyIterations):
		return keyFile{}, errKeyRounds
	case errors.Is(err, pkcs12.ErrRSAKeyTooLarge):
		return keyFile{}, errKeyWeak
	case err.Error() == "pkcs12: private key missing": // the library has no value for it
		return keyFile{}, errKeyMissing
	default:
		return keyFile{}, errKeyFile
	}

	signer, ok := private.(crypto.Signer)
	if !ok {
		return keyFile{}, errKeyWeak // a key that cannot sign
	}
	certs := append([]*x509.Certificate{first}, others...)
	if len(certs) > maxFileCerts {
		return keyFile{}, errKeyCerts
	}
	own := slices.IndexFunc(certs, func(cert *x509.Certificate) bool { return sign.IsKeyOf(signer, cert) })
	if own < 0 {
		return keyFile{}, errKeyMissing
	}
	return keyFile{signer: signer, cert: certs[own], chain: issuers(certs[own], certs)}, nil
}

// issuers returns the certificates between cert and the root, in the order of the chain.
func issuers(cert *x509.Certificate, certs []*x509.Certificate) []*x509.Certificate {
	var chain []*x509.Certificate
	rest := slices.DeleteFunc(slices.Clone(certs), func(c *x509.Certificate) bool {
		return c == cert || bytes.Equal(c.RawSubject, c.RawIssuer) // a root: who verifies has to know it
	})
	for {
		next := slices.IndexFunc(rest, func(c *x509.Certificate) bool {
			return bytes.Equal(cert.RawIssuer, c.RawSubject) && cert.CheckSignatureFrom(c) == nil
		})
		if next < 0 {
			return chain
		}
		cert = rest[next]
		chain, rest = append(chain, cert), slices.Delete(rest, next, next+1)
	}
}

// check tells why the key must not sign documents.
func (f keyFile) check(now time.Time) error {
	switch {
	case now.After(f.cert.NotAfter):
		return errCertExpired
	case now.Before(f.cert.NotBefore):
		return errCertNotYet
	case !sign.MaySign(f.cert):
		return errCertNotForSign
	case !isStrong(f.signer):
		return errKeyWeak
	default:
		return nil
	}
}

func isStrong(signer crypto.Signer) bool {
	switch key := signer.(type) {
	case *rsa.PrivateKey:
		return key.N.BitLen() >= minRSABits && key.N.BitLen() <= maxRSABits
	case *ecdsa.PrivateKey:
		return key.Curve == elliptic.P256() || key.Curve == elliptic.P384() || key.Curve == elliptic.P521()
	default:
		return false
	}
}
