package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

func TestEmailTemplateHandler(t *testing.T) {
	pool := testutil.NewTestDB(t)
	emailQ := &queries.EmailTemplateQueries{Pool: pool}
	h := NewEmailTemplateHandler(emailQ)

	routes := func(app *fiber.App) {
		app.Get("/settings/email/templates", h.GetAllEmailTemplates)
		app.Get("/settings/email/templates/:name", h.GetEmailTemplate)
		app.Post("/settings/email/templates", h.CreateEmailTemplate)
		app.Delete("/settings/email/templates/:id", h.DeleteEmailTemplate)
	}

	tplName := fmt.Sprintf("test-template-%d", time.Now().UnixNano())

	t.Run("GetAllEmailTemplates no auth returns 401", func(t *testing.T) {
		app := fiber.New()
		app.Use(middleware.Protected())
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/settings/email/templates", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
		}
	})

	t.Run("GetAllEmailTemplates valid returns 200", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/settings/email/templates", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("CreateEmailTemplate missing fields returns 400", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodPost, "/settings/email/templates", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
	})

	t.Run("CreateEmailTemplate valid returns 201", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		body := map[string]any{
			"name":    tplName,
			"content": "<p>hello</p>",
		}
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}

		req := httptest.NewRequest(http.MethodPost, "/settings/email/templates", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusCreated)
		}
	})

	t.Run("GetEmailTemplate not found returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodGet, "/settings/email/templates/"+tplName+"-missing", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})

	t.Run("DeleteEmailTemplate not found returns 404", func(t *testing.T) {
		app := fiber.New()
		app.Use(testutil.AuthMiddleware(testutil.User1))
		routes(app)

		req := httptest.NewRequest(http.MethodDelete, "/settings/email/templates/11111111-1111-1111-1111-111111111111", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
		}
	})
}

// foreignAccountTemplate creates a template owned by User1 and an app authenticated as User2.
func foreignAccountTemplate(t *testing.T) (*fiber.App, *EmailTemplateHandler, *queries.EmailTemplateQueries, *models.EmailTemplate) {
	t.Helper()

	pool := testutil.NewTestDB(t)
	emailQ := &queries.EmailTemplateQueries{Pool: pool}
	h := NewEmailTemplateHandler(emailQ)

	tpl := &models.EmailTemplate{Name: "foreign-organization", Subject: "original", Content: "<p>original</p>"}
	if err := emailQ.CreateEmailTemplate(t.Context(), testutil.User1.OrganizationID, tpl); err != nil {
		t.Fatalf("create template: %v", err)
	}

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Use(testutil.AuthMiddleware(testutil.User2))
	return app, h, emailQ, tpl
}

func TestUpdateEmailTemplate_ForeignAccount(t *testing.T) {
	app, h, emailQ, tpl := foreignAccountTemplate(t)
	app.Put("/settings/email/templates/:id", h.UpdateEmailTemplate)

	req := httptest.NewRequest(http.MethodPut, "/settings/email/templates/"+tpl.ID,
		strings.NewReader(`{"subject":"hijacked","content":"<p>hijacked</p>"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}

	stored, err := emailQ.GetEmailTemplateByID(t.Context(), testutil.User1.OrganizationID, tpl.ID)
	if err != nil {
		t.Fatalf("get template: %v", err)
	}
	if stored.Subject != "original" {
		t.Errorf("subject = %q, want %q", stored.Subject, "original")
	}
}

func TestDeleteEmailTemplate_ForeignAccount(t *testing.T) {
	app, h, emailQ, tpl := foreignAccountTemplate(t)
	app.Delete("/settings/email/templates/:id", h.DeleteEmailTemplate)

	resp, err := app.Test(httptest.NewRequest(http.MethodDelete, "/settings/email/templates/"+tpl.ID, nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
	if _, err := emailQ.GetEmailTemplateByID(t.Context(), testutil.User1.OrganizationID, tpl.ID); err != nil {
		t.Errorf("template was deleted: %v", err)
	}
}

// The cause of a failure stays in the log.
func TestEmailTemplates_DatabaseFailure(t *testing.T) {
	pool := testutil.NewTestDB(t)
	pool.Close()
	app := settingsApp(testutil.User1)
	NewEmailTemplateHandler(&queries.EmailTemplateQueries{Pool: pool}).RegisterRoutes(app.Group("/settings/email/templates"))

	for _, path := range []string{"/settings/email/templates", "/settings/email/templates/invitation"} {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatalf("app.Test: %v", err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if resp.StatusCode != http.StatusInternalServerError || strings.Contains(string(body), "pool") {
			t.Errorf("GET %s: %d %s, want 500 without the cause", path, resp.StatusCode, body)
		}
	}
}
