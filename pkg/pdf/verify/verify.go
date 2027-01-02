// Package verify tells whether a PDF is still what its signers signed, and who they are.
//
// The library pdfsign checks the hash, the signature and the certificates. It does not find every
// change of what a reader sees, so the rest is checked here: the bytes that a signature covers, and the
// revisions after it. Every doubt means that the file is modified. A mistake in the other direction
// would show a forged file as good. A signature of an algorithm that nothing here has is unverified,
// which is no good answer either.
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

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

const (
	maxBytes  = 50 << 20
	timeLimit = 60 * time.Second // of one file, with the requests about revocation
)

var (
	// ErrNotPDF means that there is no result: the file is something else, is damaged or has a password.
	ErrNotPDF = errors.New("the file cannot be read as a PDF")
	// ErrAmbiguous means that programs can show different things for the same bytes. Such a file is worth no
	// signature: Document calls it modified.
	ErrAmbiguous = errors.New("programs can read the PDF in different ways")
	// ErrTooLarge means that there is no result, because the file goes over a limit.
	ErrTooLarge = errors.New("the PDF is too large or too complex to check")

	errPassword = fmt.Errorf("%w: it has a password or restrictions", ErrNotPDF)
)

// Options are what a file is checked against.
type Options struct {
	Roots  *x509.CertPool // nil counts as empty, never as the roots of the system
	NoList bool           // there is no list to look in and none will come: Trust is then unknown, not failed
	HTTP   *http.Client   // nil: no request about revocation
	Now    time.Time
	Own    func(fingerprint string) bool // whether nobody but this server has the key of the certificate. nil: never
	Engine *engine.Engine                // reads and draws the file like the programs that show it
}

// slot is for one file at a time: the parser of the library runs without a sandbox, and beside the memory of
// PDFium a server of 1 GB has room for one file.
var slot = make(chan struct{}, 1)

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
	var report *Report
	err := read(ctx, data, func(file *source) (err error) {
		report, err = file.report(o)
		return err
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// Sound tells whether a signature over this file can be valid later. The error is ErrAmbiguous if not.
func Sound(ctx context.Context, data []byte) error {
	return read(ctx, data, func(file *source) error {
		if _, err := file.checkWhole(); err != nil {
			return err
		}
		reader, err := file.open(len(data))
		if err != nil {
			return err
		}
		_, err = pages(reader)
		return err
	})
}

// read lets work read the file when its turn comes, within the limits.
func read(ctx context.Context, data []byte, work func(*source) error) error {
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	limited, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	file := newSource(limited, data)
	err := file.attempt(work)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case file.refused, limited.Err() != nil: // what was read after that is not a result
		return ErrTooLarge
	case errors.Is(err, errDoubt):
		return ErrAmbiguous
	}
	return err
}

// attempt lets no panic out: the library has them for damaged files.
func (s *source) attempt(work func(*source) error) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrNotPDF
		}
	}()
	return work(s)
}

// shownPages is the number of pages in PDFium, or -1 if it cannot open the file.
func (s *source) shownPages(e *engine.Engine) (int, error) {
	count := -1
	err := s.show(e, func(doc *engine.Doc) error {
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

func (s *source) report(o Options) (*Report, error) {
	hash := sha256.Sum256(s.data)
	report := &Report{Status: StatusUnsigned, SHA256: hex.EncodeToString(hash[:]), Signatures: []Signature{}}
	reader, _ := s.open(len(s.data)) // without one the file can still have a signature in an earlier revision
	var present []pdf.Value
	if reader != nil {
		var err error
		if present, err = signatures(reader); err != nil {
			return nil, err
		}
	}
	if s.refused { // before PDFium works on it for seconds
		return nil, ErrTooLarge
	}
	shown, err := s.shownPages(o.Engine)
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
		switch {
		case !intact || checked.Integrity == CheckFailed:
		case checked.Integrity == CheckUnknown && !hasRange(signature):
			checked.Coverage = CheckUnknown
		default:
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
