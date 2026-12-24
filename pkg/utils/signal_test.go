package utils

import (
	"os"
	"syscall"
	"testing"
	"time"
)

func TestShutdownContext_SIGTERM(t *testing.T) {
	ctx, stop := ShutdownContext(t.Context())
	defer stop()

	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := self.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("context is still open one second after SIGTERM")
	}
}
