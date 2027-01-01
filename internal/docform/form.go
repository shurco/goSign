// Package docform holds the form of a document: what is asked, of whom, where the
// answers stand on the pages, and the rules an answer has to pass.
package docform

import "encoding/json/v2"

// Version is the number of the form shape.
const Version = 1

// SigningDate is the default value that becomes the date of signing.
const SigningDate = "{{date}}"

// Types of fields. A type outside this list does not pass Form.Check.
const (
	TypeText      = "text"
	TypeNumber    = "number"
	TypeSignature = "signature"
	TypeInitials  = "initials"
	TypeDate      = "date"
	TypeImage     = "image"
	TypeFile      = "file"
	TypeCheckbox  = "checkbox"
	TypeRadio     = "radio"
	TypeSelect    = "select"
	TypeMultiple  = "multiple"
	TypeCells     = "cells"
	TypeStamp     = "stamp"
	TypePhone     = "phone"
)

// Kinds of checks. They tell an editor what to show: Validate reads the limits and the
// type of the field.
const (
	CheckNumber  = "number"  // Min and Max of the value
	CheckLength  = "length"  // Min and Max of the number of characters
	CheckPattern = "pattern" // Pattern and Message
)

// Ways to put a signature.
const (
	MethodDrawn  = "drawn"
	MethodTyped  = "typed"
	MethodUpload = "upload"
)

// What a rule does with its field.
const (
	ActionShow    = "show"
	ActionHide    = "hide"
	ActionRequire = "require"
	ActionDisable = "disable"
)

// How the conditions of a rule are joined.
const (
	MatchAll = "all"
	MatchAny = "any"
)

// Operators of a condition.
const (
	OpEquals      = "equals"
	OpNotEquals   = "not_equals"
	OpContains    = "contains"
	OpNotContains = "not_contains"
	OpGreaterThan = "greater_than"
	OpLessThan    = "less_than"
	OpIsEmpty     = "is_empty"
	OpIsNotEmpty  = "is_not_empty"
)

// Form is the form of one document. Its JSON is the snapshot of a sent document, which
// is never changed afterwards: a new key needs a new Version, unless it is left out when
// empty and changes nothing of how a document is shown or signed.
type Form struct {
	Version  int     `json:"version"`
	Title    string  `json:"title"`
	Locale   string  `json:"locale"`
	Timezone string  `json:"timezone"`
	Roles    []Role  `json:"roles"`
	Pages    []Page  `json:"pages"`
	Fields   []Field `json:"fields"`
}

// MarshalJSON writes every key of the shape. An empty list is [] and not null.
func (f Form) MarshalJSON() ([]byte, error) {
	type plain Form // without this method
	return json.Marshal(plain(f), json.Deterministic(true))
}

// Role is one signer of the form.
type Role struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Page is one page of the document, in the order of the list.
type Page struct {
	ID     string `json:"id"`
	FileID string `json:"file_id"`
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// Field is one question to a signer.
type Field struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	RoleID string `json:"role_id"`
	Name   string `json:"name"`
	// ExternalName is the name that a program knows the field by, such as that of a field of a PDF form.
	ExternalName string            `json:"external_name,omitempty"`
	Translations map[string]string `json:"translations"` // locale -> name
	Hint         Hint              `json:"hint"`
	Required     bool              `json:"required"`
	ReadOnly     bool              `json:"read_only"`
	Default      any               `json:"default"`
	Options      []Option          `json:"options"`
	Check        Check             `json:"check"`
	Look         Look              `json:"look"`
	Rules        []Rule            `json:"rules"`
	Places       []Place           `json:"places"`
}

// Hint is the explanation next to a field.
type Hint struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Option is one choice of a radio, select or multiple field. The answer is the label.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Check limits the answer.
type Check struct {
	Kind    string   `json:"kind"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Step    *float64 `json:"step"`
	Pattern string   `json:"pattern"`
	Message string   `json:"message"` // shown when Pattern does not match
}

// Look is how the field is shown and printed.
type Look struct {
	Format   string   `json:"format"` // of a date or a number
	Size     int      `json:"size"`
	Color    string   `json:"color"`
	Style    string   `json:"style"` // bold, italic, bold_italic
	Align    string   `json:"align"` // left, center, right
	Methods  []string `json:"methods"`
	ShowID   bool     `json:"show_id"` // print the number of the signature
	WithLogo bool     `json:"with_logo"`
	Reasons  []string `json:"reasons"`
}

// Rule changes the state of its field while its conditions hold.
type Rule struct {
	Action string      `json:"action"`
	Match  string      `json:"match"`
	When   []Condition `json:"when"`
}

// Condition compares the answer of another field with a value.
type Condition struct {
	FieldID string `json:"field_id"`
	Op      string `json:"op"`
	Value   any    `json:"value"`
}

// Place is where the field stands. Coordinates are parts 0..1 of the visible page, from
// its top left corner.
type Place struct {
	PageID   string  `json:"page_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	OptionID string  `json:"option_id"` // the choice marked here
	Cells    int     `json:"cells"`     // of a cells field
}
