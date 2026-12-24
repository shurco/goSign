package testutil

import "github.com/gofiber/fiber/v3"

// WaitForHandler makes app.Test wait until the handler has finished. The default limit of
// one second is too short for bcrypt under -race on a busy machine, and a handler that is
// left running uses the globals the test has already put back. A handler that hangs is
// stopped by the time limit of `go test`.
var WaitForHandler = fiber.TestConfig{Timeout: 0}
