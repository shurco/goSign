package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// memWebhookStore is an in-memory WebhookStore for handler tests.
type memWebhookStore struct {
	items  map[string]models.Webhook
	nextID int
}

func newMemWebhookStore() *memWebhookStore {
	return &memWebhookStore{items: make(map[string]models.Webhook)}
}

func (s *memWebhookStore) ListWebhooks(_ context.Context, orgID string) ([]models.Webhook, error) {
	var out []models.Webhook
	for _, w := range s.items {
		if w.OrganizationID == orgID {
			out = append(out, w)
		}
	}
	return out, nil
}

func (s *memWebhookStore) GetWebhook(_ context.Context, orgID, id string) (*models.Webhook, error) {
	w, ok := s.items[id]
	if !ok || w.OrganizationID != orgID {
		return nil, pgx.ErrNoRows
	}
	return &w, nil
}

func (s *memWebhookStore) CreateWebhook(_ context.Context, orgID string, webhook *models.Webhook) error {
	s.nextID++
	webhook.OrganizationID = orgID
	webhook.ID = fmt.Sprintf("wh-%d", s.nextID)
	s.items[webhook.ID] = *webhook
	return nil
}

func (s *memWebhookStore) UpdateWebhook(_ context.Context, orgID string, webhook *models.Webhook) error {
	if w, ok := s.items[webhook.ID]; !ok || w.OrganizationID != orgID {
		return pgx.ErrNoRows
	}
	webhook.OrganizationID = orgID
	s.items[webhook.ID] = *webhook
	return nil
}

func (s *memWebhookStore) DeleteWebhook(_ context.Context, orgID, id string) error {
	w, ok := s.items[id]
	if !ok || w.OrganizationID != orgID {
		return pgx.ErrNoRows
	}
	delete(s.items, id)
	return nil
}

func TestWebhookHandler_CRUD(t *testing.T) {
	testutil.UseDNS(t, nil)
	store := newMemWebhookStore()
	h := NewWebhookHandler(store, netguard.Public)

	tests := []struct {
		name       string
		method     string
		path       string
		body       []byte
		wantStatus int
		check      func(t *testing.T, body map[string]any)
	}{
		{
			name:       "List empty returns 200",
			method:     http.MethodGet,
			path:       "/settings/webhooks/",
			wantStatus: http.StatusOK,
			check: func(t *testing.T, body map[string]any) {
				data := body["data"].(map[string]any)
				rawItems := data["items"]
				if rawItems == nil {
					return
				}
				items := rawItems.([]any)
				if len(items) != 0 {
					t.Fatalf("items length = %d, want 0", len(items))
				}
			},
		},
		{
			name:       "Create returns 201",
			method:     http.MethodPost,
			path:       "/settings/webhooks/",
			body:       []byte(`{"url":"https://x","events":["document.created"],"secret":"s"}`),
			wantStatus: http.StatusCreated,
			check: func(t *testing.T, body map[string]any) {
				data := body["data"].(map[string]any)
				if data["organization_id"] != testutil.User1.OrganizationID {
					t.Fatalf("organization_id = %v, want %s", data["organization_id"], testutil.User1.OrganizationID)
				}
				if data["enabled"] != true {
					t.Fatalf("enabled = %v, want true by default", data["enabled"])
				}
			},
		},
		{
			name:       "Create without events returns 400",
			method:     http.MethodPost,
			path:       "/settings/webhooks/",
			body:       []byte(`{"url":"https://x"}`),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "Create for an event of an old version returns 400",
			method:     http.MethodPost,
			path:       "/settings/webhooks/",
			body:       []byte(`{"url":"https://x","events":["document.created","submission.completed"]}`),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "Create with a secret that cannot sign returns 400",
			method:     http.MethodPost,
			path:       "/settings/webhooks/",
			body:       []byte(`{"url":"https://x","events":["*"],"secret":"whsec_short"}`),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "Get not found returns 404",
			method:     http.MethodGet,
			path:       "/settings/webhooks/bad-id",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "Delete not found returns 404",
			method:     http.MethodDelete,
			path:       "/settings/webhooks/bad-id",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Use(testutil.AuthMiddleware(testutil.User1))

			h.RegisterRoutes(app.Group("/settings/webhooks"))

			var req *http.Request
			switch tt.method {
			case http.MethodGet, http.MethodDelete:
				req = httptest.NewRequest(tt.method, tt.path, nil)
			case http.MethodPost:
				req = httptest.NewRequest(http.MethodPost, tt.path, bytes.NewReader(tt.body))
				req.Header.Set("Content-Type", "application/json")
			default:
				t.Fatalf("unsupported method in test table: %s", tt.method)
			}

			resp, err := app.Test(req, testutil.WaitForHandler)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}

			if tt.check == nil {
				return
			}

			var body map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			tt.check(t, body)
		})
	}
}

func TestWebhookHandler_OrganizationIsolation(t *testing.T) {
	store := newMemWebhookStore()
	h := NewWebhookHandler(store, netguard.Public)

	// Webhook belongs to User1's organization.
	owned := &models.Webhook{
		URL:     "https://x",
		Events:  []string{"document.created"},
		Enabled: true,
	}
	if err := store.CreateWebhook(t.Context(), testutil.User1.OrganizationID, owned); err != nil {
		t.Fatalf("seed webhook: %v", err)
	}

	app := fiber.New()
	app.Use(testutil.AuthMiddleware(testutil.User2))
	h.RegisterRoutes(app.Group("/settings/webhooks"))

	// User2 must not see or delete User1's webhook.
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/settings/webhooks/"+owned.ID, nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get foreign webhook status = %d, want 404", resp.StatusCode)
	}

	resp, err = app.Test(httptest.NewRequest(http.MethodDelete, "/settings/webhooks/"+owned.ID, nil), testutil.WaitForHandler)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete foreign webhook status = %d, want 404", resp.StatusCode)
	}
}

func TestWebhookHandler_ForbiddenURL(t *testing.T) {
	testutil.UseDNS(t, map[string][]string{"internal.example": {"10.0.0.5"}})
	const saved = "https://hook.example"

	for _, address := range []string{"http://127.0.0.1:8088", "https://internal.example/hook", "https://user:pass@hook.example", "ftp://hook.example"} {
		t.Run(address, func(t *testing.T) {
			store := newMemWebhookStore()
			webhook := &models.Webhook{URL: saved, Events: []string{"*"}}
			if err := store.CreateWebhook(t.Context(), testutil.User1.OrganizationID, webhook); err != nil {
				t.Fatalf("seed webhook: %v", err)
			}
			app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
			app.Use(testutil.AuthMiddleware(testutil.User1))
			NewWebhookHandler(store, netguard.Public).RegisterRoutes(app.Group("/settings/webhooks"))

			for method, path := range map[string]string{http.MethodPost: "/settings/webhooks/", http.MethodPut: "/settings/webhooks/" + webhook.ID} {
				req := httptest.NewRequest(method, path, strings.NewReader(fmt.Sprintf(`{"url":%q,"events":["*"]}`, address)))
				req.Header.Set("Content-Type", "application/json")
				resp, err := app.Test(req, testutil.WaitForHandler)
				if err != nil {
					t.Fatalf("app.Test: %v", err)
				}
				var body webutil.HTTPResponse
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if resp.StatusCode != http.StatusBadRequest || body.Code != "webhook_url_forbidden" || strings.Contains(body.Message, "10.0.0.5") {
					t.Errorf("%s: %d %+v, want 400 webhook_url_forbidden without the address of the host", method, resp.StatusCode, body)
				}
			}
			if len(store.items) != 1 || store.items[webhook.ID].URL != saved {
				t.Errorf("webhooks = %+v, want only the saved one", store.items)
			}
		})
	}
}
