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
		err := q.AddOrganizationMember(t.Context(), &models.OrganizationMember{
			ID: uuid.NewString(), OrganizationID: org.ID, UserID: userID, Role: models.OrganizationRoleMember,
		})
		if err != nil {
			t.Fatalf("add member: %v", err)
		}
	}
	return org.ID
}

func newTemplate(t *testing.T, q *TemplateQueries, orgID, folderID string) string {
	t.Helper()

	id := uuid.NewString()
	err := q.CreateTemplate(t.Context(), &models.Template{
		ID: id, Slug: id, Name: "Contract", Source: "web", OrganizationID: orgID, FolderID: folderID,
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
		record, err := q.GetUserByID(t.Context(), user.ID)
		if err != nil {
			t.Fatalf("%s: get user: %v", step, err)
		}
		if record.AccountID != want {
			t.Errorf("%s: organization = %s, want %s", step, record.AccountID, want)
		}
	}

	assertHome("no last organization", user.AccountID)
	if _, err := pool.Exec(t.Context(), `UPDATE "user" SET last_organization_id = $2 WHERE id = $1`, user.ID, acme); err != nil {
		t.Fatalf("set last organization: %v", err)
	}
	assertHome("member of the last organization", acme)
	for _, archived := range []struct{ step, at, want string }{
		{"the last organization is archived", "now()", user.AccountID},
		{"the last organization is back", "NULL", acme},
	} {
		if _, err := pool.Exec(t.Context(), `UPDATE organization SET archived_at = `+archived.at+` WHERE id = $1`, acme); err != nil {
			t.Fatalf("%s: %v", archived.step, err)
		}
		assertHome(archived.step, archived.want)
	}
	if err := NewOrganizationQueries(pool).RemoveOrganizationMember(t.Context(), acme, user.ID); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	assertHome("removed from the last organization", user.AccountID)
}

func TestSearchTemplates_Organization(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := &TemplateQueries{Pool: pool}
	acme := newOrganization(t, pool, testutil.User1.ID)
	template := newTemplate(t, q, acme, "")
	newTemplate(t, q, testutil.User1.AccountID, "")

	search := func(favorites bool) []models.Template {
		t.Helper()
		result, err := q.SearchTemplates(t.Context(), TemplateSearchRequest{
			OrganizationID: acme, UserID: testutil.User1.ID, Favorites: favorites, Query: "contract",
		})
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		if result.Total != len(result.Templates) {
			t.Errorf("total = %d, templates = %d", result.Total, len(result.Templates))
		}
		return result.Templates
	}

	if got := search(false); len(got) != 1 || got[0].ID != template || got[0].IsFavorite {
		t.Errorf("templates = %+v, want only %s, not a favorite", got, template)
	}
	if got := search(true); len(got) != 0 {
		t.Errorf("favorites = %+v, want none", got)
	}
	if err := q.AddTemplateFavorite(t.Context(), template, testutil.User1.ID); err != nil {
		t.Fatalf("add favorite: %v", err)
	}
	if got := search(true); len(got) != 1 || !got[0].IsFavorite {
		t.Errorf("favorites = %+v, want %s", got, template)
	}
}

func TestTemplateFolders_Organization(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := &TemplateQueries{Pool: pool}
	user, stranger := testutil.User1, testutil.User2
	folder := &models.TemplateFolder{ID: uuid.NewString(), Name: "Contracts", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := q.CreateTemplateFolder(t.Context(), user.ID, folder); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if err := q.CreateTemplateFolder(t.Context(), uuid.NewString(), folder); err == nil {
		t.Error("folder created for an unknown user")
	}

	hasFolder := func(userID string) bool {
		t.Helper()
		folders, err := q.GetTemplateFolders(t.Context(), userID)
		if err != nil {
			t.Fatalf("get folders: %v", err)
		}
		for _, f := range folders {
			if f.ID == folder.ID {
				return f.Name == "Contracts"
			}
		}
		return false
	}

	if err := q.UpdateTemplateFolder(t.Context(), folder.ID, stranger.ID, "Stolen", nil); err != nil {
		t.Fatalf("update folder: %v", err)
	}
	if err := q.DeleteTemplateFolder(t.Context(), folder.ID, stranger.ID); err != nil {
		t.Fatalf("delete folder: %v", err)
	}
	if !hasFolder(user.ID) || hasFolder(stranger.ID) {
		t.Errorf("folder: owner sees it = %t, stranger = %t, want true, false", hasFolder(user.ID), hasFolder(stranger.ID))
	}

	template := newTemplate(t, q, user.AccountID, "")
	if err := q.MoveTemplateToFolder(t.Context(), template, folder.ID, user.ID); err != nil {
		t.Fatalf("move template: %v", err)
	}
	if got, err := q.Template(t.Context(), template); err != nil || got.FolderID != folder.ID {
		t.Errorf("template = %+v, %v, want it in the folder", got, err)
	}
}

func TestCreateSubmission_Organization(t *testing.T) {
	pool := testutil.NewTestDB(t)
	acme := newOrganization(t, pool, testutil.User1.ID)
	template := newTemplate(t, &TemplateQueries{Pool: pool}, acme, "")
	repo := NewSubmissionRepository(pool)

	for _, tt := range []struct {
		name, template, orgID, author string
		want                          bool
	}{
		{"own template", template, acme, testutil.User1.ID, true},
		{"no author", template, acme, "", true},
		{"foreign template", template, testutil.User2.AccountID, testutil.User2.ID, false},
		{"the author does not choose the organization", template, testutil.User2.AccountID, testutil.User1.ID, false},
		{"unknown template", uuid.NewString(), acme, testutil.User1.ID, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id := uuid.NewString()
			err := repo.CreateSubmission(t.Context(), &models.Submission{
				ID: id, TemplateID: tt.template, AccountID: tt.orgID, CreatedByID: tt.author, CreatedAt: time.Now(), UpdatedAt: time.Now(),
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
			got, err := repo.GetSubmission(t.Context(), id)
			if err != nil {
				t.Fatalf("get submission: %v", err)
			}
			if got.AccountID != tt.orgID || got.CreatedByID != tt.author {
				t.Errorf("organization = %s, author = %q, want %s, %q", got.AccountID, got.CreatedByID, tt.orgID, tt.author)
			}
		})
	}
}

func TestEmailTemplates_Organization(t *testing.T) {
	q := &EmailTemplateQueries{Pool: testutil.NewTestDB(t)}
	own := &models.EmailTemplate{OrganizationID: &testutil.User1.AccountID, Name: "invitation", Content: "own"}
	if err := q.CreateEmailTemplate(t.Context(), own); err != nil {
		t.Fatalf("create template: %v", err)
	}

	for _, tt := range []struct {
		orgID string
		own   bool
	}{{testutil.User1.AccountID, true}, {testutil.User2.AccountID, false}, {"", false}} {
		got, err := q.GetEmailTemplate(t.Context(), "invitation", "en", tt.orgID)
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
	org := testutil.User1.AccountID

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
	if other, err := q.GetBrand(t.Context(), testutil.User2.AccountID); err != nil || other != nil {
		t.Errorf("brand of another organization = %v, %v, want none", other, err)
	}
}
