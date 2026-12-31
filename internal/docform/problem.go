package docform

import (
	"cmp"
	"fmt"
)

const (
	// maxProblems is where the collection stops: one request can have millions of wrong things.
	maxProblems = 100
	// maxQuoted is how many characters of a text of the form a message takes over.
	maxQuoted = 100
)

// Problem is one reason why the form cannot be sent. It has the id of a field or of a role.
type Problem struct {
	Code    string `json:"code"`
	FieldID string `json:"field_id,omitempty"`
	RoleID  string `json:"role_id,omitempty"`
	Message string `json:"message"`
}

// problemList is a list of problems that stops growing at maxProblems.
type problemList []Problem

func (l *problemList) add(problem Problem) {
	if len(*l) < maxProblems {
		*l = append(*l, problem)
	}
}

// short cuts the texts among the arguments of a message: a request chooses what stands in them.
func short(args []any) []any {
	for i, arg := range args {
		switch value := arg.(type) {
		case string:
			args[i] = cut(value)
		case error:
			args[i] = cut(value.Error())
		}
	}
	return args
}

func cut(text string) string {
	characters := 0
	for i := range text {
		if characters == maxQuoted {
			return text[:i] + "…"
		}
		characters++
	}
	return text
}

func (f Field) title() string { return cmp.Or(f.Name, f.ID) }

func (f Field) problem(code, format string, args ...any) Problem {
	message := fmt.Sprintf("Field %q ", cut(f.title())) + fmt.Sprintf(format, short(args)...)
	return Problem{Code: code, FieldID: f.ID, Message: message}
}
