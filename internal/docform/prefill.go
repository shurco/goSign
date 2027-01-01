package docform

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Prefill puts the values of the sender into the fields, so that the signing page starts with them; the
// signer can change them. A key is the id of a field, else the name or the external name of one or more fields. The form of the
// caller does not change. The problems are by the key, and with problems the form is not to be used.
//
// A signature, initials, a stamp, a picture and an attached file are never given in advance. The values
// in their fields together have the limit of the answers of one signer.
func (f Form) Prefill(values map[string]any) (Form, map[string]string) {
	problems := map[string]string{}
	if len(values) > MaxFields {
		problems[""] = fmt.Sprintf("There are more than %d values", MaxFields)
		return f, problems
	}

	f.Fields = slices.Clone(f.Fields)
	budget, room := int64(maxAllPixels), maxAnswers
	for _, key := range slices.Sorted(maps.Keys(values)) {
		matches := func(field Field) bool { return field.ID == key }
		if !slices.ContainsFunc(f.Fields, matches) {
			matches = func(field Field) bool { return field.Name == key || field.ExternalName == key }
		}
		value := values[key]
		raw, err := json.Marshal(value)
		if err != nil {
			problems[key] = msgInvalid
			continue
		}
		found := false
		for i := range f.Fields {
			field := &f.Fields[i]
			if key == "" || !matches(*field) {
				continue
			}
			found = true
			// One name can stand for hundreds of fields, and each of them keeps the value.
			if room -= len(raw); room < 0 {
				problems[""] = "The values are larger than 5 MB"
				return f, problems
			}
			if message := field.prefill(value, &budget); message != "" {
				problems[key] = message
				break
			}
		}
		if !found {
			problems[key] = "The form has no such field"
		}
	}
	return f, problems
}

// prefill makes the value the default of the field, or tells why it cannot be.
func (f *Field) prefill(value any, budget *int64) string {
	if f.IsSignature() || f.Type == TypeImage || f.Type == TypeFile {
		return "Such a field is filled only by its signer"
	}
	f.Default = value
	var kind problemList
	f.checkDefault(&kind) // also of what is no answer: false or an empty text
	switch {
	case len(kind) > 0:
		return msgInvalid
	case f.Type == TypeDate && value == SigningDate:
		return ""
	}
	return f.checkAnswer(value, false, budget)
}
