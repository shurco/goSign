package webutil

import (
	"errors"
	"regexp"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/pkg/logging"
)

// HTTPResponse represents response body of API
type HTTPResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"` // of an error answer, see codes.go
	Data    any    `json:"data,omitempty"`
}

// Response takes in context object, an HTTP status code, a message string and some data.
// An error answer with a message also gets the code that follows from its status.
func Response(c fiber.Ctx, status int, message string, data any) error {
	if len(message) > 0 {
		response := HTTPResponse{
			Success: status >= fiber.StatusOK && status < fiber.StatusMultipleChoices,
			Message: message,
			Data:    data,
		}
		if status >= fiber.StatusBadRequest {
			response.Code = statusCode(status)
		}
		return c.Status(status).JSON(response)
	}

	return c.Status(status).JSON(data)
}

// codedError is a *fiber.Error with its own code and, if the client needs them, details.
type codedError struct {
	fiberErr *fiber.Error
	code     string
	data     any
}

func (e *codedError) Error() string { return e.fiberErr.Message }

// Unwrap keeps the status readable for code that knows only *fiber.Error.
func (e *codedError) Unwrap() error { return e.fiberErr }

// NewError is an error that ErrorHandler answers with the given status, code and message.
func NewError(status int, code, message string) error {
	return NewErrorData(status, code, message, nil)
}

// NewErrorData is NewError with the data of the answer.
func NewErrorData(status int, code, message string, data any) error {
	return &codedError{fiberErr: fiber.NewError(status, message), code: code, data: data}
}

// ErrorHandler renders an error returned by a handler as HTTPResponse.
// A *fiber.Error keeps its status and message; any other error is logged and hidden.
func ErrorHandler(c fiber.Ctx, err error) error {
	if coded, ok := errors.AsType[*codedError](err); ok {
		return c.Status(coded.fiberErr.Code).JSON(HTTPResponse{Message: coded.fiberErr.Message, Code: coded.code, Data: coded.data})
	}
	if fiberErr, ok := errors.AsType[*fiber.Error](err); ok {
		return Response(c, fiberErr.Code, fiberErr.Message, nil)
	}

	logging.Log.Err(err).Str("method", c.Method()).Str("path", LogPath(c)).Msg("unhandled request error")
	return Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
}

// secretPath finds the paths where the next part lets people in. The page of the signer is here
// too, if a proxy sends it to the API. docker/nginx-spa.conf and docker/nginx/default.conf.template
// have the same list.
var secretPath = regexp.MustCompile(`(?i)^(/+v1/+(?:public/+)?sign/+|/+s/+|/+embed/+)[^/]+`)

// LogPath is the path of the request without the token of a signing link, which opens the document.
func LogPath(c fiber.Ctx) string {
	return secretPath.ReplaceAllString(c.Path(), "${1}***")
}
