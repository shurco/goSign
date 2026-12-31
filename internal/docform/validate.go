package docform

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"time"
	"unicode/utf16"
)

const (
	// AllFields is the key of an error about the answers as a whole.
	AllFields = "*"
	// SignatureIDSuffix behind the id of a field is the key of the number of its signature.
	SignatureIDSuffix = "_signature_id"

	maxAnswers = 5 << 20 // bytes of JSON, of one signer

	isoDate = "2006-01-02"

	msgRequired = "This field is required"
	msgInvalid  = "Invalid value"
)

// signatureID is the number that the signing page gives to a signature, it is printed below it.
var signatureID = regexp.MustCompile(`^(SIG|STMP)-[0-9A-F]{8}$`)

// TooLarge reports whether the answers of one signer are over the limit.
func TooLarge(values map[string]any) bool {
	raw, err := json.Marshal(values)
	return err != nil || len(raw) > maxAnswers
}

// Validate checks what a signer sent. Own is what they sent, others are the accepted
// answers of the signers before them, now is the moment of signing.
//
// Clean has a value for every field of the role that the signer could see and use, an
// empty one if there is no answer, and the numbers of their signatures with the way each was
// put. Everything else in own is dropped. Of a file field only the shape of the answer is
// checked: the caller knows which files the signer has attached. Clean may be stored only
// if errs is empty; its keys are field ids or AllFields.
func Validate(f Form, roleID string, own, others map[string]any, now time.Time) (clean map[string]any, errs map[string]string) {
	clean, errs = map[string]any{}, map[string]string{}
	if TooLarge(own) {
		errs[AllFields] = "The answers are larger than 5 MB"
		return clean, errs
	}

	answers := f.answers(roleID, own, others, now)
	states := States(f, answers)
	budget := int64(maxAllPixels)
	for _, field := range f.Fields {
		state := states[field.ID]
		if field.RoleID != roleID || !state.Visible || state.Disabled {
			continue
		}
		value := answers[field.ID]
		if !field.ReadOnly { // the signer cannot correct a value of the author
			if message := field.checkAnswer(value, state.Required, &budget); message != "" {
				errs[field.ID] = message
				continue
			}
		}
		clean[field.ID] = value
		if !field.IsSignature() || !isAnswer(value) {
			continue
		}
		if number, _ := own[field.ID+SignatureIDSuffix].(string); signatureID.MatchString(number) {
			clean[field.ID+SignatureIDSuffix] = number
		}
		method, _ := own[field.ID+MethodSuffix].(string)
		if slices.Contains([]string{MethodDrawn, MethodTyped, MethodUpload}, method) {
			clean[field.ID+MethodSuffix] = method
		}
	}
	return clean, errs
}

// answers joins the answers that the rules see, in the form that is stored. The signer decides only
// about the fields of their role that are not read-only.
func (f Form) answers(roleID string, own, others map[string]any, now time.Time) map[string]any {
	answers := map[string]any{}
	maps.Copy(answers, others)
	for _, field := range f.Fields {
		if field.RoleID != roleID {
			continue
		}
		value := own[field.ID]
		if field.ReadOnly {
			value = field.Default
			if value == SigningDate {
				value = now.In(f.location()).Format(isoDate)
			}
		}
		if !isAnswer(value) {
			value = field.noAnswer()
		}
		answers[field.ID] = value
	}
	return answers
}

func (f Form) location() *time.Location {
	location, err := time.LoadLocation(f.Timezone)
	if err != nil {
		return time.UTC
	}
	return location
}

// noAnswer is what the signing page holds before an answer.
func (f Field) noAnswer() any {
	switch f.Type {
	case TypeCheckbox:
		return false
	case TypeMultiple:
		return []any{}
	}
	return ""
}

// isAnswer reports whether the value fills a required field.
func isAnswer(value any) bool {
	text, isText := value.(string)
	return value != nil && value != false && (!isText || trim(text) != "") && !isEmptyList(value)
}

// IsSignature reports whether the answer is a picture that stands for the signer.
func (f Field) IsSignature() bool {
	return f.Type == TypeSignature || f.Type == TypeInitials || f.Type == TypeStamp
}

// checkAnswer returns what is wrong with the answer, or "". The budget is the one of checkImage.
func (f Field) checkAnswer(value any, required bool, budget *int64) string {
	if !isAnswer(value) {
		if required {
			return msgRequired
		}
		return ""
	}

	switch f.Type {
	case TypeCheckbox:
		if value != true {
			return msgInvalid
		}
		return ""
	case TypeNumber:
		return f.checkNumber(value)
	case TypeMultiple:
		return f.checkChoices(value)
	case TypeFile:
		if _, ok := AttachmentOf(value); !ok {
			return msgInvalid
		}
		return ""
	}

	text, ok := value.(string)
	if !ok {
		return msgInvalid
	}
	switch f.Type {
	case TypeText:
		return f.checkText(text)
	case TypePhone:
		return f.checkPattern(text)
	case TypeCells:
		return f.checkCells(text)
	case TypeDate:
		// The format of the field is only for reading, a date input always gives this one.
		if _, err := time.Parse(isoDate, text); err != nil {
			return "Invalid date"
		}
	case TypeRadio, TypeSelect:
		if !f.hasOption(text) {
			return "This option does not exist"
		}
	case TypeSignature, TypeInitials, TypeStamp, TypeImage:
		return checkImage(text, budget)
	default:
		return msgInvalid
	}
	return ""
}

func (f Field) checkNumber(value any) string {
	number := math.NaN()
	switch value.(type) {
	case string, float64:
		number = numberOf(value)
	}
	switch {
	case math.IsNaN(number) || math.IsInf(number, 0):
		return "Please enter a valid number"
	case f.Check.Min != nil && number < *f.Check.Min:
		return fmt.Sprintf("Value must be at least %v", *f.Check.Min)
	case f.Check.Max != nil && number > *f.Check.Max:
		return fmt.Sprintf("Value must be at most %v", *f.Check.Max)
	}
	return ""
}

// lengthOf is text.length of the browser, which counts the cells and limits the input.
func lengthOf(text string) int { return len(utf16.Encode([]rune(text))) }

func (f Field) checkText(text string) string {
	length := float64(lengthOf(text))
	switch {
	case f.Check.Min != nil && length < *f.Check.Min:
		return fmt.Sprintf("Enter at least %v characters", *f.Check.Min)
	case f.Check.Max != nil && length > *f.Check.Max:
		return fmt.Sprintf("Enter at most %v characters", *f.Check.Max)
	}
	return f.checkPattern(text)
}

// checkCells lets the author leave cells of a read-only field empty.
func (f Field) checkCells(text string) string {
	length := lengthOf(text)
	if len(f.Places) == 0 || length > f.Places[0].Cells || length < f.Places[0].Cells && !f.ReadOnly {
		return "Fill all cells with exactly one character each"
	}
	return f.checkPattern(text)
}

func (f Field) checkPattern(text string) string {
	// Check refuses a pattern that Go cannot read. Here it refuses the answer.
	pattern, err := regexp.Compile(f.Check.Pattern)
	if err == nil && pattern.MatchString(text) {
		return ""
	}
	if f.Check.Message != "" {
		return f.Check.Message
	}
	return "Invalid format"
}

func (f Field) checkChoices(value any) string {
	choices, ok := value.([]any)
	if !ok {
		return msgInvalid
	}
	for _, choice := range choices {
		if label, ok := choice.(string); !ok || !f.hasOption(label) {
			return "This option does not exist"
		}
	}
	return ""
}

func (f Field) hasOption(label string) bool {
	return slices.ContainsFunc(f.Options, func(o Option) bool { return o.Label == label })
}
