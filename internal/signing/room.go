package signing

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/overlay"
)

const (
	// widestDate is the longest date in every format with the name of the month.
	widestDate = "2026-09-30"
	// maxTrial is more characters than a place has room for. A form can ask for any number of them.
	maxTrial = 10_000
)

// pageFiles are the ids of the files of the pages, in the order of the pages.
func pageFiles(form docform.Form) []string {
	ids := make([]string, len(form.Pages))
	for i, page := range form.Pages {
		ids[i] = page.FileID
	}
	return ids
}

// pageSizes are the sizes of the pages by the id of the page. Files are by their own id.
func pageSizes(form docform.Form, files map[string]queries.File) map[string]engine.Size {
	sizes := make(map[string]engine.Size, len(form.Pages))
	for _, page := range form.Pages {
		if file, found := files[page.FileID]; found {
			sizes[page.ID] = engine.Size{W: file.Width, H: file.Height}
		}
	}
	return sizes
}

// checkRoom gives a text for every answer that has no room in its place, by the id of the field. The finished
// document would show only a part of it.
func checkRoom(ctx context.Context, tx pgx.Tx, doc *Document, answers map[string]any) (map[string]string, error) {
	files, err := queries.NewFileQueries(tx).Pages(ctx, doc.OrganizationID, pageFiles(*doc.Form))
	if err != nil {
		return nil, fmt.Errorf("signing: read the pages: %w", err)
	}
	sizes := pageSizes(*doc.Form, files)
	for _, page := range doc.Form.Pages {
		if _, found := sizes[page.ID]; !found { // nobody signs what cannot be finished
			return nil, fmt.Errorf("signing: the file of page %q is missing", page.ID)
		}
	}
	return overlay.Fit(*doc.Form, sizes, answers), nil
}

// checkFixedTexts finds the texts without room that a signer could not make shorter.
func checkFixedTexts(form docform.Form, sizes map[string]engine.Size) []docform.Problem {
	// Each text is the answer of a field of its own, so that all of them are checked at once.
	trial := docform.Form{Pages: form.Pages}
	texts := map[string]any{}
	var owners []docform.Field // of the fields of the trial
	for _, field := range form.Fields {
		for _, text := range fixedTexts(field) {
			single := field
			single.ID = strconv.Itoa(len(owners))
			trial.Fields, texts[single.ID] = append(trial.Fields, single), text
			owners = append(owners, field)
		}
	}

	var problems []docform.Problem
	faults := overlay.Fit(trial, sizes, texts)
	for i, field := range owners {
		if faults[strconv.Itoa(i)] == "" || len(problems) > 0 && problems[len(problems)-1].FieldID == field.ID {
			continue // it fits, or another text of the field is reported already
		}
		problems = append(problems, docform.Problem{FieldID: field.ID, Message: fmt.Sprintf(
			"Field %q has a place that is too small for its text", cmp.Or(field.Name, field.ID))})
	}
	return problems
}

// fixedTexts are the texts that the signer cannot make shorter: a value or an option of the author, a date, and the
// shortest answer that the field accepts.
func fixedTexts(field docform.Field) []any {
	switch {
	case field.ReadOnly && field.Default != docform.SigningDate:
		return []any{field.Default}
	case field.ReadOnly || field.Type == docform.TypeDate:
		return []any{widestDate}
	}
	switch field.Type {
	case docform.TypeRadio, docform.TypeSelect, docform.TypeMultiple:
		labels := make([]any, len(field.Options))
		for i, option := range field.Options {
			labels[i] = option.Label
		}
		return labels
	case docform.TypeNumber:
		return []any{shortestNumber(field.Check)}
	case docform.TypeFile: // the hash of a file is printed with its name, and it is never shorter
		return []any{docform.Attachment{FileID: "0", Name: "0", SHA256: strings.Repeat("0", 2*sha256.Size)}.Answer()}
	case docform.TypeCells: // each cell of the first place gets a character, see checkCells of docform
		if len(field.Places) > 0 {
			return []any{zeros(float64(field.Places[0].Cells))}
		}
	case docform.TypeText:
		if field.Check.Min != nil {
			return []any{zeros(*field.Check.Min)}
		}
	}
	return []any{"0"}
}

// zeros is an answer with this number of characters, one at least.
func zeros(count float64) string {
	return strings.Repeat("0", int(max(1, min(count, maxTrial))))
}

// shortestNumber is the accepted number that is next to 0.
func shortestNumber(check docform.Check) float64 {
	number := 0.0
	if check.Min != nil {
		number = max(number, *check.Min)
	}
	if check.Max != nil {
		number = min(number, *check.Max)
	}
	return number
}
