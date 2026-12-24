package utils

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// ShutdownTimeout is how long running requests get to finish. It stays under
// the 10 seconds Docker waits before SIGKILL.
const ShutdownTimeout = 8 * time.Second

// ShutdownContext returns a context that is cancelled on Ctrl+C or SIGTERM,
// the signal `docker stop` sends.
func ShutdownContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
}
