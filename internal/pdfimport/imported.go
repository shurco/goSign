package pdfimport

import (
	"slices"
	"strconv"
	"strings"
	"uuid"

	"github.com/shurco/firmisto/internal/docform"
)

// Options say what of the files becomes fields of the template.
type Options struct {
	Form, Tags bool // the fields of PDF forms, the tags in the text
	// Strict refuses the files if a tag of theirs cannot become a field. Without it such a tag stays in the text.
	Strict bool
	// OnlySigners are the roles of the signers that a tag may name, of a document. nil: a new name adds a signer.
	OnlySigners []string
	// BlankOnly leaves a field of a form on its page if the file answers it already: of a document.
	BlankOnly bool
}

// everything is what an upload in the screens takes: the person sees what has not worked and corrects it.
var everything = Options{Form: true, Tags: true}

// Problem is a tag that has not become a field.
type Problem struct {
	Code   string  `json:"code"`             // see pkg/pdf/detect
	Page   int     `json:"page"`             // from 1, over the pages of all files of the request
	PageID string  `json:"page_id,omitzero"` // of the stored page; none if the files are refused
	Text   string  `json:"text"`             // the tag, cut after 200 characters
	X      float64 `json:"x"`                // its place in parts 0..1 of the page
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
}

// Summary is what the files of a request have given besides their pages.
type Summary struct {
	FormFields int       `json:"form_fields"` // fields from PDF forms
	TagFields  int       `json:"tag_fields"`  // fields from tags; tags with one name are one field
	Problems   []Problem `json:"problems,omitempty"`
}

// Report is what an import tells.
type Report struct {
	Warnings []string // what the files lose or may show wrong
	Summary  Summary
}

// Imported are the fields of the files on the stored pages. They have no signer yet, see Assign.
type Imported struct {
	Fields  []docform.Field
	Signers map[string]string // by the id of a field the signer= of its tag; without one it is the first signer
}

// Assign adds the fields to the form for their signers, who are added if the form has them not. A field whose
// tag names nobody is for the first signer. A signer who is added for such a field has an empty name: the
// screens name them in the language of their reader.
func (im Imported) Assign(content *docform.Form) {
	if len(im.Fields) == 0 {
		return
	}
	for n := range im.Fields {
		ref := im.Signers[im.Fields[n].ID]
		if ref == "" {
			continue
		}
		roles, at := signerOf(content.Roles, ref)
		if at >= 0 {
			content.Roles, im.Fields[n].RoleID = roles, roles[at].ID
		}
	}
	if len(content.Roles) == 0 {
		content.Roles = []docform.Role{{ID: uuid.NewV4().String()}}
	}
	for n := range im.Fields {
		if im.Fields[n].RoleID == "" {
			im.Fields[n].RoleID = content.Roles[0].ID
		}
	}
	content.Fields = append(content.Fields, im.Fields...)
}

// signerOf is the signer that ref stands for: the id or a name of a role, or a number that counts the roles
// from 1. The id wins over the number: the roles of a document have the ids that its request has chosen. It
// returns the roles with those that have to be added for ref, and the place of the signer among them, -1 if
// they would be too many.
func signerOf(roles []docform.Role, ref string) ([]docform.Role, int) {
	roles = slices.Clip(roles) // the list of the caller does not change
	if at := slices.IndexFunc(roles, func(r docform.Role) bool { return r.ID == ref }); at >= 0 {
		return roles, at
	}
	if n, err := strconv.Atoi(ref); err == nil {
		if n < 1 || n > docform.MaxRoles {
			return roles, -1
		}
		for len(roles) < n {
			roles = append(roles, docform.Role{ID: uuid.NewV4().String()})
		}
		return roles, n - 1
	}
	at := slices.IndexFunc(roles, func(r docform.Role) bool { return strings.EqualFold(r.Name, ref) })
	if at < 0 {
		if len(roles) >= docform.MaxRoles {
			return roles, -1
		}
		roles = append(roles, docform.Role{ID: uuid.NewV4().String(), Name: ref})
		at = len(roles) - 1
	}
	return roles, at
}
