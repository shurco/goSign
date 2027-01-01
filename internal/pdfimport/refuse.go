package pdfimport

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/verify"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// The refusals of a file. A message never has the name or the content of the file.
var (
	errEncrypted     = refusal(webutil.CodePDFEncrypted, "The file has a password or restrictions. Firmisto does not remove the protection of a file.")
	errSigned        = refusal(webutil.CodePDFSigned, "The file is already signed. Splitting it into pages would destroy the signature.")
	errXFA           = refusal(webutil.CodePDFXFA, "The file has an XFA form, which cannot be read")
	errDamaged       = refusal(webutil.CodePDFDamaged, "The file is damaged or too complex to read")
	errTimeout       = refusal(webutil.CodePDFDamaged, "The file takes too long to read")
	errTooLarge      = refusal(webutil.CodePDFTooLarge, "The file is too large: a file has at most 50 MB, the pages of a template 40 MB together, the pictures of the pages of a file 1 GB together")
	errTooManyPages  = refusal(webutil.CodePDFTooManyPages, "A template has at most 500 pages")
	errActiveContent = refusal(webutil.CodePDFActiveContent, "The pages of the file have scripts, actions or attached files")
	errHiddenLayers  = refusal(webutil.CodePDFHiddenLayers, "The file has hidden layers, which would become visible")
)

func refusal(code, message string) error {
	return webutil.NewError(fiber.StatusUnprocessableEntity, code, message)
}

// check refuses a file that cannot become a template.
func check(info page.Info) error {
	switch {
	case info.Encrypted:
		return errEncrypted
	case info.Signed:
		return errSigned
	case info.XFA:
		return errXFA
	case info.HiddenLayers:
		return errHiddenLayers
	case len(info.Pages) > files.MaxPages:
		return errTooManyPages
	}
	return nil
}

// lostValue refuses a file with a value that it does not show and that no field takes over: the pages would
// lose it without anybody noticing.
func lostValue(name string) error {
	if name == "" {
		return nil
	}
	return webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodePDFValueWithoutAppearance,
		"A field of the form has a value that the file does not show", map[string]any{"field": name})
}

// fits refuses pages that would make the template too long or too large.
func fits(ctx context.Context, tx pgx.Tx, orgID string, pages []docform.Page, d document) error {
	if len(pages)+len(d.pages) > files.MaxPages {
		return errTooManyPages
	}
	ids := make([]string, len(pages))
	for n, p := range pages {
		ids[n] = p.FileID
	}
	kept, err := queries.NewFileQueries(tx).Pages(ctx, orgID, ids)
	if err != nil {
		return err
	}
	size := d.size
	for _, id := range ids {
		size += kept[id].Size // a page that is there twice is twice in the finished file
	}
	if size > files.MaxPagesSize {
		return errTooLarge
	}
	return nil
}

// refused is the answer for an error of the engine or of the check. Other errors stay as they are.
func refused(err error) error {
	for cause, answer := range map[error]error{
		engine.ErrEncrypted:      errEncrypted,
		engine.ErrDamaged:        errDamaged,
		engine.ErrTimeout:        errTimeout,
		engine.ErrTooLarge:       errTooLarge,
		engine.ErrTooManyPages:   errTooManyPages,
		engine.ErrTooManyFields:  errTooLarge, // what a form draws is over the budget of objects
		engine.ErrActiveContent:  errActiveContent,
		verify.ErrAmbiguous:      errDamaged,
		verify.ErrTooLarge:       errDamaged,
		context.DeadlineExceeded: errTimeout, // of the request
	} {
		if errors.Is(err, cause) {
			return answer
		}
	}
	return err
}
