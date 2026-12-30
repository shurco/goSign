// Package verify tells whether a PDF is still what its signers signed, and who they are.
//
// The library pdfsign checks the hash, the signature and the certificates. It does not find every
// change of what a reader sees, so the rest is checked here: the bytes that a signature covers, and the
// revisions after it. Every doubt means that the file is modified. A mistake in the other direction
// would show a forged file as good.
package verify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/digitorus/pdf"

	"github.com/shurco/gosign/pkg/pdf/engine"
)

const (
	maxBytes  = 50 << 20
	timeLimit = 60 * time.Second // of one file, with the requests about revocation
)

var (
	// ErrNotPDF means that there is no result: the file is something else, is damaged or has a password.
	ErrNotPDF = errors.New("the file cannot be read as a PDF")
	// ErrTooLarge means that there is no result, because the file goes over a limit.
	ErrTooLarge = errors.New("the PDF is too large or too complex to check")

	errPassword = fmt.Errorf("%w: it has a password or restrictions", ErrNotPDF)
)

// Options are what a file is checked against.
type Options struct {
	Roots  *x509.CertPool // nil counts as empty, never as the roots of the system
	HTTP   *http.Client   // nil: no request about revocation
	Now    time.Time
	Own    func(fingerprint string) bool // whether a certificate is from this server. nil: never
	Engine *engine.Engine                // reads and draws the file like the programs that show it
}

// slots are for the files that are read at the same time: the parser of the library runs without a sandbox.
var slots = make(chan struct{}, 2)

// Document checks all signatures of a file. An error is never a result, not even a bad one.
func Document(ctx context.Context, data []byte, o Options) (*Report, error) {
	if o.Engine == nil {
		return nil, errors.New("verify: an engine is needed")
	}
	if len(data) > maxBytes {
		return nil, ErrTooLarge
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, ErrNotPDF
	}
	if o.Roots == nil {
		o.Roots = x509.NewCertPool()
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	limited, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	file := newSource(limited, data)
	report, err := file.report(o)
	if file.refused && ctx.Err() == nil {
		return nil, ErrTooLarge
	}
	if limited.Err() != nil { // what was read after that is not a result
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrTooLarge
	}
	return report, err
}

// shownPages is the number of pages in PDFium, or -1 if it cannot open the file.
func shownPages(ctx context.Context, data []byte, e *engine.Engine) (int, error) {
	count := -1
	err := e.Do(ctx, data, func(doc *engine.Doc) error {
		count = doc.Pages()
		return nil
	})
	switch {
	case errors.Is(err, engine.ErrEncrypted):
		return 0, errPassword
	case isEngineLimit(err):
		return 0, ErrTooLarge
	case errors.Is(err, engine.ErrDamaged):
		return -1, nil
	}
	return count, err
}

// report must not let a panic out: the library has them for damaged files.
func (s *source) report(o Options) (report *Report, err error) {
	defer func() {
		if recover() != nil {
			report, err = nil, ErrNotPDF
		}
	}()

	hash := sha256.Sum256(s.data)
	report = &Report{Status: StatusUnsigned, SHA256: hex.EncodeToString(hash[:]), Signatures: []Signature{}}
	reader, _ := s.open(len(s.data)) // without one the file can still have a signature in an earlier revision
	var present []pdf.Value
	if reader != nil {
		if present, err = signatures(reader); err != nil {
			return nil, err
		}
	}
	if s.refused { // before PDFium works on it for seconds
		return nil, ErrTooLarge
	}
	shown, err := shownPages(s.ctx, s.data, o.Engine)
	if err != nil {
		return nil, err
	}
	report.Pages = max(shown, 0)
	lost, err := s.lost(reader, present, func(signature pdf.Value) Signature {
		checked := s.signature(signature, o)
		checked.Coverage = CheckFailed
		return checked
	})
	if err != nil {
		return nil, err
	}
	if reader == nil && len(lost) == 0 && (shown < 0 || !s.hasBrokenSignature(nil)) {
		return nil, ErrNotPDF
	}

	intact := false // both programs see the same pages
	if reader != nil {
		found, err := pages(reader)
		intact = err == nil && len(found) == shown
	}
	addedTo := map[pdf.Ptr]int{}
	for _, signature := range present {
		checked := s.signature(signature, o)
		checked.Coverage = CheckFailed
		if intact && checked.Integrity == CheckPassed {
			fields, err := s.changes(signature, reader, o.Engine)
			switch {
			case err == nil:
				checked.Coverage = CheckPassed
			case !isFault(err):
				return nil, err
			}
			for _, field := range fields {
				if !field.empty {
					addedTo[field.signature] = field.page + 1
				}
			}
		}
		report.Signatures = append(report.Signatures, checked)
	}
	for i, signature := range present {
		report.Signatures[i].AddedToPage = addedTo[signature.GetPtr()]
	}
	report.Signatures = append(report.Signatures, lost...)
	if report.setStatus(); len(report.Signatures) == 0 && (shown < 0 || s.hasBrokenSignature(reader)) {
		report.Status = StatusModified // without a signature that could be shown
	}
	return report, nil
}

// changes checks the coverage of a signature. The fields are those of later signatures on the pages.
func (s *source) changes(signature pdf.Value, now *pdf.Reader, e *engine.Engine) ([]drawnField, error) {
	end, err := covered(s.data, signature)
	if err != nil {
		return nil, err
	}
	return s.unchanged(end, now, e)
}
