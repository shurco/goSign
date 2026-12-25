package netguard

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
)

// Describe replaces the error of a connection with one that a user may see. The errors of Go have the
// URL and the address that its host resolved to. ErrForbidden stays ErrForbidden.
func Describe(err error) error {
	if errors.Is(err, ErrForbidden) {
		return ErrForbidden
	}
	if failure, ok := errors.AsType[net.Error](err); errors.Is(err, context.DeadlineExceeded) || ok && failure.Timeout() {
		return errors.New("no answer in time")
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return errors.New("the name of the host cannot be resolved")
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return errors.New("the certificate is not valid")
	}
	return errors.New("the connection failed")
}
