package testutil

import (
	"bytes"
	"testing"

	"github.com/rs/zerolog"

	"github.com/shurco/firmisto/pkg/logging"
)

// CaptureLog returns what the rest of the test writes to the log.
func CaptureLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var log bytes.Buffer
	logger, previous := zerolog.New(&log), logging.Log
	logging.Log = &logging.Logger{Logger: &logger}
	t.Cleanup(func() { logging.Log = previous })
	return &log
}
