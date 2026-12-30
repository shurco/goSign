package signing

import (
	"cmp"
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/pdf/engine"
	"github.com/shurco/gosign/pkg/pdf/overlay"
)

// widestDate is the longest date in every format with the name of the month.
const widestDate = "2026-09-30"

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

// fixedTexts are the texts that the field can print and that the signer does not write: a value or an option of the
// author, a date. The shortest answer of the other fields is one character.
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
	}
	return []any{"0"}
}
