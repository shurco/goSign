package handlers

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/storage/redis"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	// outsideTimeout is for the storage and the mail server, which may be far away.
	outsideTimeout = 5 * time.Second
	// maxSkew is how far the clocks of the server and the database may be apart.
	maxSkew = 5 * time.Second
)

// The values of the status of a check.
const (
	checkOK      = "ok"
	checkWarning = "warning" // Firmisto works, but not all of it, or not safely
	checkError   = "error"
)

// check is one line of the status. Code tells what is wrong; it never has a word of another server.
type check struct {
	Status string `json:"status"`
	Code   string `json:"code,omitempty"`
}

var passed = check{Status: checkOK}

type serverStatus struct {
	Database   check  `json:"database"`
	Redis      check  `json:"redis"`
	Storage    check  `json:"storage"`
	Worker     check  `json:"worker"`
	SMTP       check  `json:"smtp"`
	SigningKey check  `json:"signing_key"`
	Address    check  `json:"address"`
	Clock      check  `json:"clock"`
	AppURL     string `json:"app_url"`
}

// StatusHandler tells the administrator of the server what works: what /health tells everybody, and
// what only the administrator may know.
type StatusHandler struct {
	health *HealthHandler
	files  *files.Store
	keys   *sealing.Keys
	appURL string
}

// NewStatusHandler creates the handler of the status of the server.
func NewStatusHandler(health *HealthHandler, store *files.Store, keys *sealing.Keys, appURL string) *StatusHandler {
	return &StatusHandler{health: health, files: store, keys: keys, appURL: appURL}
}

// RegisterRoutes registers GET / of the status.
func (h *StatusHandler) RegisterRoutes(router fiber.Router) {
	router.Get("/", authz.Require(authz.ServerManage), h.Get)
}

// Get checks the parts of the server
// @Summary Get the status of the server
// @Description Checks the database, Redis, the file storage (by writing a small file), the worker, the mail server, the signing key of the current organization, FIRMISTO_APP_URL and the clocks. Each check is ok, warning or error with a code
// @Tags settings
// @Produce json
// @Success 200 {object} map[string]any
// @Failure 403 {object} map[string]any
// @Router /v1/server/status [get]
func (h *StatusHandler) Get(c fiber.Ctx) error {
	ctx := c.Context()
	database, clock := checkDatabase(ctx)
	return webutil.Response(c, fiber.StatusOK, "server_status", &serverStatus{
		Database:   database,
		Redis:      checkRedis(),
		Storage:    h.checkStorage(ctx),
		Worker:     h.checkWorker(ctx),
		SMTP:       checkSMTP(ctx),
		SigningKey: h.checkSigningKey(ctx, authz.From(c).OrgID),
		Address:    checkAddress(h.appURL),
		Clock:      clock,
		AppURL:     h.appURL,
	})
}

// failed logs why a check has failed, which the answer does not tell.
func failed(status, code string, err error) check {
	logging.Log.Warn().Err(err).Str("code", code).Msg("A check of the status failed")
	return check{Status: status, Code: code}
}

// checkDatabase also compares the clocks: the times of signatures and of events come from both.
func checkDatabase(ctx context.Context) (database, clock check) {
	ctx, cancel := context.WithTimeout(ctx, outsideTimeout)
	defer cancel()
	before := time.Now()
	now, err := queries.DB.DatabaseTime(ctx)
	after := time.Now()
	if err != nil {
		down := failed(checkError, "unreachable", err)
		return down, down
	}
	if now.Before(before.Add(-maxSkew)) || now.After(after.Add(maxSkew)) {
		return passed, check{Status: checkWarning, Code: "skewed"}
	}
	return passed, passed
}

func checkRedis() check {
	if err := redis.Conn.Ping(); err != nil {
		return failed(checkError, "unreachable", err)
	}
	return passed
}

func (h *StatusHandler) checkStorage(ctx context.Context) check {
	ctx, cancel := context.WithTimeout(ctx, outsideTimeout)
	defer cancel()
	warning, err := h.files.Check(ctx)
	switch {
	case err != nil:
		return failed(checkError, "unwritable", err)
	case warning != "":
		return failed(checkWarning, "delete_failed", errors.New(warning))
	}
	return passed
}

// checkWorker asks the worker, and looks whether the jobs of the queue get done.
func (h *StatusHandler) checkWorker(ctx context.Context) check {
	if h.health.workerStatus(ctx) != "ok" {
		return check{Status: checkError, Code: "unreachable"}
	}
	switch h.health.jobsStatus(ctx) {
	case "delayed":
		return check{Status: checkWarning, Code: "delayed"}
	case "unavailable":
		return check{Status: checkError, Code: "queue_unreadable"}
	}
	return passed
}

// checkSMTP connects and signs in to the mail server, and sends nothing.
func checkSMTP(ctx context.Context) check {
	ctx, cancel := context.WithTimeout(ctx, outsideTimeout)
	defer cancel()
	ready, err := mail.Ready(ctx)
	switch {
	case err != nil:
		return failed(checkError, "settings_unreadable", err)
	case !ready:
		return check{Status: checkWarning, Code: "not_configured"}
	}
	if err := mail.Reach(ctx); err != nil {
		return failed(checkError, "unreachable", err)
	}
	return passed
}

func (h *StatusHandler) checkSigningKey(ctx context.Context, orgID string) check {
	err := h.keys.CanSeal(ctx, orgID)
	switch {
	case errors.Is(err, sealing.ErrKeyExpired):
		return check{Status: checkError, Code: "expired"}
	case err != nil:
		return failed(checkError, "unreadable", err)
	}
	return passed
}

// checkAddress warns about plain http: the cookie of the session is then not Secure.
func checkAddress(appURL string) check {
	if !strings.HasPrefix(appURL, "https://") {
		return check{Status: checkWarning, Code: "insecure"}
	}
	return passed
}
