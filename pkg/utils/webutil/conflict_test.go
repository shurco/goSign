package webutil

import (
	"errors"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestConflict(t *testing.T) {
	gone := NewError(fiber.StatusGone, CodeVoided, "Withdrawn")

	got, ok := errors.AsType[*codedError](Conflict(gone, "data"))

	if !ok || got.fiberErr.Code != fiber.StatusConflict || got.code != CodeVoided || got.Error() != "Withdrawn" || got.data != "data" {
		t.Errorf("Conflict = %+v", got)
	}
	plain := errors.New("plain")
	if Conflict(plain, nil) != plain {
		t.Error("an error without a code changed")
	}
}
