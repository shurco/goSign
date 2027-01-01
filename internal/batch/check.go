package batch

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

const (
	// maxText is the longest name or phone number of a signer, and message of an error, in characters.
	maxText = 255
	// maxRowErrors are kept of a row. A large form can have hundreds, in each of 1000 rows.
	maxRowErrors = 20
)

// Codes of RowError.
const (
	codeRequired     = "required"
	codeInvalidEmail = "invalid_email"
	codeInvalidValue = "invalid_value"
	codeTooLong      = "too_long"
	codeTooManyCells = "too_many_cells"
	codeInvalid      = "invalid"     // a rule of the document
	codeSendFailed   = "send_failed" // after the check
)

// Types of the targets of signers. The other types are those of the fields.
const (
	TargetSignerName  = "signer_name"
	TargetSignerEmail = "signer_email"
	TargetSignerPhone = "signer_phone"
)

// Target is something that a column of the file can give: a contact of a signer, or the value of a field.
type Target struct {
	Key      string `json:"key"` // of the mapping
	Type     string `json:"type"`
	RoleID   string `json:"role_id"`
	Role     string `json:"role"` // the name of the role
	Name     string `json:"name"` // of the field, empty for a contact
	Required bool   `json:"required"`
}

func signerKey(roleID, part string) string { return "signer." + roleID + "." + part }

// Targets are what the columns can give to a form. The mapping needs the required contacts. A required
// field without a column is left to its signer.
func Targets(form docform.Form) []Target {
	targets := []Target{}
	roles := map[string]string{}
	for _, role := range form.Roles {
		roles[role.ID] = role.Name
		targets = append(targets,
			Target{Key: signerKey(role.ID, "name"), Type: TargetSignerName, RoleID: role.ID, Role: role.Name, Required: true},
			Target{Key: signerKey(role.ID, "email"), Type: TargetSignerEmail, RoleID: role.ID, Role: role.Name, Required: true},
			Target{Key: signerKey(role.ID, "phone"), Type: TargetSignerPhone, RoleID: role.ID, Role: role.Name})
	}
	for _, field := range form.Fields {
		// Such a field is filled only by its signer.
		if field.IsSignature() || field.Type == docform.TypeImage || field.Type == docform.TypeFile {
			continue
		}
		targets = append(targets, Target{Key: "field." + field.ID, Type: field.Type, RoleID: field.RoleID,
			Role: roles[field.RoleID], Name: field.Name, Required: field.Required})
	}
	return targets
}

// checkMapping tells what is wrong with the choice of columns, by the key in the request.
func checkMapping(targets []Target, mapping map[string]int, columns int) map[string]string {
	problems := map[string]string{}
	known := map[string]bool{}
	for _, target := range targets {
		known[target.Key] = true
		if _, found := mapping[target.Key]; !found && target.Required && strings.HasPrefix(target.Key, "signer.") {
			problems["mapping."+target.Key] = "Choose a column"
		}
	}
	for key, column := range mapping {
		switch {
		case !known[key]:
			problems["mapping."+key] = "The template has no such target"
		case column < 0 || column >= columns:
			problems["mapping."+key] = fmt.Sprintf("The file has the columns 0 to %d", columns-1)
		}
	}
	return problems
}

// plan is how every row of a batch becomes a document.
type plan struct {
	batch queries.Batch // with Form and Mapping
}

// input makes the document of a row, or tells what is wrong with the row. The id is not set. What the
// options leave out, signing takes from the organization when it makes the document.
func (p plan) input(cells []string) (signing.CreateInput, []queries.RowError) {
	b := p.batch
	var problems []queries.RowError
	add := func(target, code, message string) {
		problems = append(problems, queries.RowError{Target: target, Code: code, Message: message})
	}
	cell := func(key string) (string, bool) {
		column, found := b.Mapping[key]
		if !found || column >= len(cells) {
			return "", false
		}
		return cells[column], true
	}

	if len(cells) > len(b.Columns) {
		add("", codeTooManyCells, "The row has more cells than the file has columns")
	}
	in := signing.CreateInput{
		CopiedFrom: b.TemplateID, Title: b.Form.Title, Message: b.Options.Message, Locale: b.Options.Locale,
		ExpiresAt: b.Options.ExpiresAt, ReminderDays: b.Options.ReminderDays, Send: true,
	}
	for _, role := range b.Form.Roles {
		signer := signing.SignerInput{RoleID: role.ID, Delivery: "email"}
		for _, part := range []struct {
			name     string
			to       *string
			required bool
		}{{"name", &signer.Name, true}, {"email", &signer.Email, true}, {"phone", &signer.Phone, false}} {
			key := signerKey(role.ID, part.name)
			*part.to, _ = cell(key)
			switch {
			case *part.to == "" && part.required:
				add(key, codeRequired, "This is required")
			case utf8.RuneCountInString(*part.to) > maxText:
				add(key, codeTooLong, fmt.Sprintf("This is longer than %d characters", maxText))
			}
		}
		// The rule of the document itself, which would refuse the whole of it.
		if signer.Email != "" && webutil.ValidateStruct(signing.SignerInput{RoleID: role.ID, Email: signer.Email, Delivery: "email"}) != nil {
			add(signerKey(role.ID, "email"), codeInvalidEmail, "This is not an email address")
		}
		in.Signers = append(in.Signers, signer)
	}

	values := map[string]any{}
	for _, field := range b.Form.Fields {
		// An empty cell gives nothing: the signer answers.
		if text, mapped := cell("field." + field.ID); mapped && text != "" {
			values[field.ID] = fieldValue(field, text)
		}
	}
	form, refused := b.Form.Prefill(values)
	for id, message := range refused {
		target := ""
		if id != "" {
			target = "field." + id
		}
		add(target, codeInvalidValue, message)
	}
	in.Form = &form
	slices.SortStableFunc(problems, func(a, b queries.RowError) int { return strings.Compare(a.Target, b.Target) })
	return in, problems
}

// fieldValue reads a cell as the field wants its value. What it cannot read stays a text, which the check
// of the field refuses.
func fieldValue(field docform.Field, text string) any {
	switch field.Type {
	case docform.TypeCheckbox:
		switch strings.ToLower(text) {
		case "1", "true", "yes", "y", "x", "+", "да":
			return true
		case "0", "false", "no", "n", "-", "нет":
			return false
		}
	case docform.TypeNumber:
		// A spreadsheet can write 1 000,50.
		plain := strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(text)
		if !strings.Contains(plain, ".") {
			plain = strings.Replace(plain, ",", ".", 1)
		}
		if number, err := strconv.ParseFloat(plain, 64); err == nil {
			return number
		}
	case docform.TypeDate:
		if date, err := time.Parse("2.1.2006", text); err == nil {
			return date.Format("2006-01-02")
		}
	case docform.TypeMultiple:
		var choices []any
		for choice := range strings.SplitSeq(text, ";") {
			if choice = strings.TrimSpace(choice); choice != "" {
				choices = append(choices, choice)
			}
		}
		return choices
	}
	return text
}

// check sets the state and the errors of every row. It makes no document.
//
// ponytail: the rows are checked within the request. A job if 1000 rows of a large form take too long.
func check(ctx context.Context, service *signing.Service, b queries.Batch, rows []queries.BatchRow) error {
	p, checker := plan{batch: b}, service.Checker(b.OrganizationID)
	for i := range rows {
		in, problems := p.input(rows[i].Cells)
		if len(problems) == 0 {
			refusals, err := checker(ctx, in)
			if err != nil {
				return err
			}
			for _, refusal := range refusals {
				target := ""
				if refusal.FieldID != "" {
					target = "field." + refusal.FieldID
				}
				problems = append(problems, queries.RowError{Target: target, Code: cmp.Or(refusal.Code, codeInvalid), Message: refusal.Message})
			}
		}
		rows[i].State, rows[i].Errors = queries.RowReady, bounded(problems)
		if len(problems) > 0 {
			rows[i].State = queries.RowInvalid
		}
	}
	return nil
}

// bounded keeps what is stored and shown of the errors of a row small.
func bounded(problems []queries.RowError) []queries.RowError {
	problems = problems[:min(len(problems), maxRowErrors)]
	for i := range problems {
		if runes := []rune(problems[i].Message); len(runes) > maxText {
			problems[i].Message = string(runes[:maxText])
		}
	}
	return problems
}
