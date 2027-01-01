package webutil

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/pkg/security/password"
)

var validate *validator.Validate

func init() {
	validate = validator.New()

	// The "max" tag counts characters, but bcrypt refuses passwords longer than 72 bytes.
	if err := validate.RegisterValidation("bcrypt", func(fl validator.FieldLevel) bool {
		return len(fl.Field().String()) <= 72
	}); err != nil {
		panic(err)
	}
	// A name of a person or an organization reaches signers, mail headers and the signature sheet.
	if err := validate.RegisterValidation("plain_name", func(fl validator.FieldLevel) bool {
		return !UnsafeName(fl.Field().String())
	}); err != nil {
		panic(err)
	}
}

// UnsafeName tells whether a name has a character that has no place in it: a control character, which
// can add a header to an email, or one that changes the direction of the text, which can disguise the
// name. The joiners that some scripts need are neither.
func UnsafeName(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
}

// BindJSON reads the JSON body of a request into v and checks its validate tags. An error is a 400.
// prepare runs between the two, for example to trim what a person has typed. A body that is
// read in another way has tags that nobody checks.
func BindJSON(c fiber.Ctx, v any, prepare ...func()) error {
	if err := c.Bind().JSON(v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	for _, f := range prepare {
		f()
	}
	if err := ValidateStruct(v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	return nil
}

// BindOptionalJSON is BindJSON for a request that may have no body.
func BindOptionalJSON(c fiber.Ctx, v any) error {
	if len(c.Body()) == 0 {
		return nil
	}
	return BindJSON(c, v)
}

// ValidateStruct validates a struct using go-playground/validator
func ValidateStruct(s any) error {
	if err := validate.Struct(s); err != nil {
		var errs []string
		for _, err := range err.(validator.ValidationErrors) {
			errs = append(errs, formatError(err))
		}
		errorMsg := strings.Join(errs, "; ")
		return errors.New(errorMsg)
	}
	return nil
}

// formatError formats validation error to readable message
func formatError(err validator.FieldError) string {
	field := err.Field()
	// In a list the name alone does not tell which row is wrong: "Signers[1].Email".
	if _, path, _ := strings.Cut(err.Namespace(), "."); strings.Contains(path, "[") {
		field = path
	}
	tag := err.Tag()
	param := err.Param()

	switch tag {
	case "required":
		return fmt.Sprintf("%s is required", field)
	case "email":
		return fmt.Sprintf("%s must be a valid email", field)
	case "min":
		return fmt.Sprintf("%s must be at least %s characters", field, param)
	case "max":
		return fmt.Sprintf("%s must be at most %s characters", field, param)
	case "bcrypt":
		return field + " is too long: at most 72 Latin or 36 Cyrillic characters (72 bytes)"
	case "len":
		return fmt.Sprintf("%s must be exactly %s characters", field, param)
	case "oneof":
		return fmt.Sprintf("%s must be one of: %s", field, param)
	default:
		return field + " is invalid"
	}
}

// CheckNewPassword refuses a password that everybody tries first. The length is a validate tag of
// the request.
func CheckNewPassword(p string) error {
	if password.IsCommon(p) {
		return NewError(fiber.StatusBadRequest, CodePasswordTooCommon, "This password is too common. Choose another one")
	}
	return nil
}
