package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/testutil"
)

// newOrganization creates an organization of the first user with the others as members.
func newOrganization(t *testing.T, pool *pgxpool.Pool, owner string, members ...string) string {
	t.Helper()

	q := NewOrganizationQueries(pool)
	org := &models.Organization{ID: uuid.NewString(), Name: "Acme"}
	if err := q.CreateOrganization(t.Context(), org, owner); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	for _, userID := range members {
		if _, err := pool.Exec(t.Context(), `INSERT INTO organization_member (organization_id, user_id, role) VALUES ($1, $2, 'member')`, org.ID, userID); err != nil {
			t.Fatalf("add member: %v", err)
		}
	}
	return org.ID
}

func newTemplate(t *testing.T, q *TemplateQueries, orgID, folderID string) string {
	t.Helper()

	id := uuid.NewString()
	err := q.CreateTemplate(t.Context(), orgID, &models.Template{
		ID: id, Slug: id, Name: "Contract", Source: "web", FolderID: folderID,
		Settings: &models.TemplateSettings{}, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	return id
}

func TestCreateOrganization_UnknownOwner(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := NewOrganizationQueries(pool)
	org := &models.Organization{ID: uuid.NewString(), Name: "Acme"}

	if err := q.CreateOrganization(t.Context(), org, uuid.NewString()); err == nil {
		t.Error("organization created without an owner")
	}
	if got, err := q.GetOrganization(t.Context(), org.ID); err != nil || got != nil {
		t.Errorf("organization = %v, %v, want none", got, err)
	}
}

// A shared account opens after signing in, until it is archived or the user is removed from it.
func TestUserHomeOrganization(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := NewUserQueries(pool)
	user := testutil.User2
	acme := newOrganization(t, pool, testutil.User1.ID, user.ID)

	assertHome := func(step, want string) {
		t.Helper()
		got, _, err := q.ResolveSession(t.Context(), user.ID, "")
		if err != nil {
			t.Fatalf("%s: resolve session: %v", step, err)
		}
		if got != want {
			t.Errorf("%s: organization = %s, want %s", step, got, want)
		}
	}

	assertHome("no last organization", user.OrganizationID)
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET last_organization_id = $2 WHERE id = $1`, user.ID, acme); err != nil {
		t.Fatalf("set last organization: %v", err)
	}
	assertHome("member of the last organization", acme)
	for _, archived := range []struct{ step, at, want string }{
		{"the last organization is archived", "now()", user.OrganizationID},
		{"the last organization is back", "NULL", acme},
	} {
		if _, err := pool.Exec(t.Context(), `UPDATE organization SET archived_at = `+archived.at+` WHERE id = $1`, acme); err != nil {
			t.Fatalf("%s: %v", archived.step, err)
		}
		assertHome(archived.step, archived.want)
	}
	if _, err := pool.Exec(t.Context(), `DELETE FROM organization_member WHERE organization_id = $1 AND user_id = $2`, acme, user.ID); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	assertHome("removed from the last organization", user.OrganizationID)
}

func TestSearchTemplates_Organization(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := &TemplateQueries{Pool: pool}
	acme := newOrganization(t, pool, testutil.User1.ID)
	template := newTemplate(t, q, acme, "")
	newTemplate(t, q, testutil.User1.OrganizationID, "")

	search := func(favorites bool) []models.Template {
		t.Helper()
		result, err := q.SearchTemplates(t.Context(), acme, TemplateSearchRequest{
			UserID: testutil.User1.ID, Favorites: favorites, Query: "contract",
		})
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		if result.Total != len(result.Items) {
			t.Errorf("total = %d, templates = %d", result.Total, len(result.Items))
		}
		return result.Items
	}

	if got := search(false); len(got) != 1 || got[0].ID != template || got[0].IsFavorite {
		t.Errorf("templates = %+v, want only %s, not a favorite", got, template)
	}
	if got := search(true); len(got) != 0 {
		t.Errorf("favorites = %+v, want none", got)
	}
	if err := q.AddTemplateFavorite(t.Context(), acme, template, testutil.User1.ID); err != nil {
		t.Fatalf("add favorite: %v", err)
	}
	if got := search(true); len(got) != 1 || !got[0].IsFavorite {
		t.Errorf("favorites = %+v, want %s", got, template)
	}
}

// Every query about templates refuses the id of another organization and an empty organization.
func TestTemplateQueries_ForeignOrg(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := &TemplateQueries{Pool: pool}
	owner, user := testutil.User1.OrganizationID, testutil.User1.ID
	folder := &models.TemplateFolder{ID: uuid.NewString(), Name: "Contracts", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := q.CreateTemplateFolder(t.Context(), owner, folder); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	template, document, blob := newTemplate(t, q, owner, ""), uuid.NewString(), uuid.NewString()
	err := NewSubmissionRepository(pool).CreateSubmission(t.Context(), owner, &models.Submission{
		ID: document, TemplateID: template, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	if err := q.CreateStorageBlob(t.Context(), blob, "0.jpg", "image/jpeg", 1, nil); err != nil {
		t.Fatalf("create blob: %v", err)
	}

	calls := map[string]func(orgID string) error{
		"Template":              func(orgID string) error { _, err := q.Template(t.Context(), orgID, template); return err },
		"TemplateForSubmission": func(orgID string) error { _, err := q.TemplateForSubmission(t.Context(), orgID, document); return err },
		"UpdateTemplatePatch": func(orgID string) error {
			return q.UpdateTemplatePatch(t.Context(), orgID, template, TemplateUpdatePatch{Name: new("Renamed")})
		},
		"UpdateTemplateSchema": func(orgID string) error {
			return q.UpdateTemplateSchema(t.Context(), orgID, template, []models.Schema{{AttachmentID: uuid.NewString()}})
		},
		"CreateStorageAttachment": func(orgID string) error {
			return q.CreateStorageAttachment(t.Context(), orgID, uuid.NewString(), blob, template)
		},
		"AddTemplateFavorite":    func(orgID string) error { return q.AddTemplateFavorite(t.Context(), orgID, template, user) },
		"RemoveTemplateFavorite": func(orgID string) error { return q.RemoveTemplateFavorite(t.Context(), orgID, template, user) },
		"MoveTemplateToFolder":   func(orgID string) error { return q.MoveTemplateToFolder(t.Context(), orgID, template, folder.ID) },
		"UpdateTemplateFolder":   func(orgID string) error { return q.UpdateTemplateFolder(t.Context(), orgID, folder.ID, "Renamed") },
		"DeleteTemplateFolder":   func(orgID string) error { return q.DeleteTemplateFolder(t.Context(), orgID, folder.ID) },
	}
	for name, call := range calls {
		if err := call(testutil.User2.OrganizationID); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("%s of another organization: %v, want pgx.ErrNoRows", name, err)
		}
		if err := call(""); err == nil {
			t.Errorf("%s without an organization: no error", name)
		}
	}

	delete(calls, "DeleteTemplateFolder")
	for name, call := range calls {
		if err := call(owner); err != nil {
			t.Errorf("%s of the own organization: %v", name, err)
		}
	}
	if err := q.DeleteTemplateFolder(t.Context(), owner, folder.ID); err != nil {
		t.Errorf("DeleteTemplateFolder of the own organization: %v", err)
	}
}

func TestTemplateQueries_EmptyOrganization(t *testing.T) {
	q := &TemplateQueries{Pool: testutil.NewTestDB(t)}

	if result, err := q.SearchTemplates(t.Context(), "", TemplateSearchRequest{}); err == nil {
		t.Errorf("search: %+v, want an error", result)
	}
	if result, err := q.SearchTemplates(t.Context(), testutil.AdminUser.OrganizationID, TemplateSearchRequest{Favorites: true}); err == nil {
		t.Errorf("favorites of nobody: %+v, want an error", result)
	}
	if folders, err := q.GetTemplateFolders(t.Context(), ""); err == nil {
		t.Errorf("folders: %+v, want an error", folders)
	}
	folder := &models.TemplateFolder{ID: uuid.NewString(), Name: "Lost"}
	if err := q.CreateTemplateFolder(t.Context(), "", folder); err == nil {
		t.Error("a folder was created without an organization")
	}
}

func TestCreateSubmission_Organization(t *testing.T) {
	pool := testutil.NewTestDB(t)
	acme := newOrganization(t, pool, testutil.User1.ID)
	template := newTemplate(t, &TemplateQueries{Pool: pool}, acme, "")
	archived := newTemplate(t, &TemplateQueries{Pool: pool}, acme, "")
	if _, err := pool.Exec(t.Context(), `UPDATE template SET archived_at = now() WHERE id = $1`, archived); err != nil {
		t.Fatalf("archive template: %v", err)
	}
	repo := NewSubmissionRepository(pool)

	for _, tt := range []struct {
		name, template, orgID, author string
		want                          bool
	}{
		{"own template", template, acme, testutil.User1.ID, true},
		{"no author", template, acme, "", true},
		{"foreign template", template, testutil.User2.OrganizationID, testutil.User2.ID, false},
		{"the author does not choose the organization", template, testutil.User2.OrganizationID, testutil.User1.ID, false},
		{"unknown template", uuid.NewString(), acme, testutil.User1.ID, false},
		{"archived template", archived, acme, testutil.User1.ID, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id := uuid.NewString()
			err := repo.CreateSubmission(t.Context(), tt.orgID, &models.Submission{
				ID: id, TemplateID: tt.template, CreatedByID: tt.author, CreatedAt: time.Now(), UpdatedAt: time.Now(),
			})
			if !tt.want {
				if !errors.Is(err, pgx.ErrNoRows) {
					t.Errorf("create submission: %v, want pgx.ErrNoRows", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("create submission: %v", err)
			}
			got, err := repo.GetSubmission(t.Context(), tt.orgID, id)
			if err != nil {
				t.Fatalf("get submission: %v", err)
			}
			if got.OrganizationID != tt.orgID || got.CreatedByID != tt.author {
				t.Errorf("organization = %s, author = %q, want %s, %q", got.OrganizationID, got.CreatedByID, tt.orgID, tt.author)
			}
		})
	}
}

func TestEmailTemplates_Organization(t *testing.T) {
	q := &EmailTemplateQueries{Pool: testutil.NewTestDB(t)}
	own := &models.EmailTemplate{Name: "invitation", Content: "own"}
	if err := q.CreateEmailTemplate(t.Context(), testutil.User1.OrganizationID, own); err != nil {
		t.Fatalf("create template: %v", err)
	}

	for _, tt := range []struct {
		orgID string
		own   bool
	}{{testutil.User1.OrganizationID, true}, {testutil.User2.OrganizationID, false}, {"", false}} {
		got, err := q.GetEmailTemplate(t.Context(), tt.orgID, "invitation", "en")
		if err != nil {
			t.Fatalf("get template: %v", err)
		}
		if (got.ID == own.ID) != tt.own {
			t.Errorf("organization %q: got template %s, own = %t", tt.orgID, got.ID, tt.own)
		}

		locale := "en"
		all, err := q.GetAllEmailTemplates(t.Context(), tt.orgID, &locale)
		if err != nil {
			t.Fatalf("get all templates: %v", err)
		}
		want := 4 // the system ones
		if tt.own {
			want++
		}
		if len(all) != want {
			t.Errorf("organization %q: %d templates, want %d", tt.orgID, len(all), want)
		}
	}
}

func TestBrand(t *testing.T) {
	q := NewBrandQueries(testutil.NewTestDB(t))
	org := testutil.User1.OrganizationID

	if brand, err := q.GetBrand(t.Context(), org); err != nil || brand != nil {
		t.Errorf("brand before the first save = %v, %v, want none", brand, err)
	}
	patches := []map[string]any{{"company_name": "Acme", "logo_url": "a"}, {"logo_url": "b"}, nil}
	for _, patch := range patches {
		if _, err := q.PatchBrand(t.Context(), org, patch); err != nil {
			t.Fatalf("patch %v: %v", patch, err)
		}
	}
	brand, err := q.GetBrand(t.Context(), org)
	if err != nil {
		t.Fatalf("get brand: %v", err)
	}
	if len(brand) != 2 || brand["company_name"] != "Acme" || brand["logo_url"] != "b" {
		t.Errorf("brand = %v", brand)
	}
	if other, err := q.GetBrand(t.Context(), testutil.User2.OrganizationID); err != nil || other != nil {
		t.Errorf("brand of another organization = %v, %v, want none", other, err)
	}
}
