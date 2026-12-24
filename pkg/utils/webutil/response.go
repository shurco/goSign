package webutil

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/pkg/logging"
)

// HTTPResponse represents response body of API
type HTTPResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Response takes in context object, an HTTP status code, a message string and some data.
func Response(c fiber.Ctx, code int, message string, data any) error {
	if len(message) > 0 {
		return c.Status(code).JSON(HTTPResponse{
			Success: code >= fiber.StatusOK && code < fiber.StatusMultipleChoices,
			Message: message,
			Data:    data,
		})
	}

	return c.Status(code).JSON(data)
}

// ErrorHandler renders an error returned by a handler as HTTPResponse.
// A *fiber.Error keeps its status and message; any other error is logged and hidden.
func ErrorHandler(c fiber.Ctx, err error) error {
	if fiberErr, ok := errors.AsType[*fiber.Error](err); ok {
		return Response(c, fiberErr.Code, fiberErr.Message, nil)
	}

	logging.Log.Err(err).Str("method", c.Method()).Str("path", c.Path()).Msg("unhandled request error")
	return Response(c, fiber.StatusInternalServerError, "Internal server error", nil)
}
