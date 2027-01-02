package authz

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// The whole table of rights, written out so that a change of the policy is seen here. key is a
// key with the role admin, see TestPolicy_KeyRoles for the others.
func TestPolicy_Matrix(t *testing.T) {
	matrix := map[Action]struct{ viewer, member, admin, owner, key bool }{
		TemplateRead:       {true, true, true, true, true},
		DocumentRead:       {true, true, true, true, true},
		OrgRead:            {true, true, true, true, true},
		MemberRead:         {true, true, true, true, true},
		TemplateWrite:      {false, true, true, true, true},
		DocumentWrite:      {false, true, true, true, true},
		WebhookManage:      {false, false, true, true, true},
		BrandManage:        {false, false, true, true, true},
		MailTemplateManage: {false, false, true, true, true},
		OrgUpdate:          {false, false, true, true, false},
		MemberManage:       {false, false, true, true, false},
		APIKeyManage:       {false, false, true, true, false},
		SigningKeyManage:   {false, false, true, true, false},
		OrgDelete:          {false, false, false, true, false},
		AdminManage:        {false, false, false, true, false},
		ProfileManage:      {true, true, true, true, false},
		ExportManage:       {false, false, true, true, true},
		BatchWrite:         {false, true, true, true, true},
		EmbedManage:        {false, false, true, true, false},
		OrgTransfer:        {false, false, false, true, false},
	}

	for action := range policy {
		if _, ok := matrix[action]; !ok {
			t.Errorf("%s is not in the table of the test", action)
		}
	}
	for action, want := range matrix {
		for _, c := range []struct {
			who  Principal
			want bool
		}{
			{Principal{Kind: KindUser, Role: RoleViewer}, want.viewer},
			{Principal{Kind: KindUser, Role: RoleMember}, want.member},
			{Principal{Kind: KindUser, Role: RoleAdmin}, want.admin},
			{Principal{Kind: KindUser, Role: RoleOwner}, want.owner},
			{Principal{Kind: KindAPIKey, Role: RoleAdmin}, want.key},
			{Principal{Kind: KindAPIKey}, false}, // a key without a role may do nothing
			// The rights in an organization come only from the role in it.
			{Principal{Kind: KindUser, ServerAdmin: true}, false},
			{Principal{}, false},
		} {
			if got := c.who.Can(action); got != c.want {
				t.Errorf("%+v can %s = %t, want %t", c.who, action, got, c.want)
			}
		}
	}
}

// A key does what a person with its role does, of the actions that are open to keys.
func TestPolicy_KeyRoles(t *testing.T) {
	for _, role := range []Role{RoleViewer, RoleMember, RoleAdmin} {
		for action, rule := range policy {
			want := rule.apiKey && (Principal{Kind: KindUser, Role: role}).Can(action)
			if got := (Principal{Kind: KindAPIKey, Role: role}).Can(action); got != want {
				t.Errorf("a %s key can %s = %t, want %t", role, action, got, want)
			}
		}
	}
}

func TestAPIKey_RoleNotAboveCreator(t *testing.T) {
	roles := []Role{RoleViewer, RoleMember, RoleAdmin}
	for creator, most := range map[Role]int{RoleViewer: 1, RoleMember: 2, RoleAdmin: 3, RoleOwner: 3} {
		for i, role := range roles {
			if got := (Principal{Kind: KindUser, Role: creator}).MayGiveKey(role); got != (i < most) {
				t.Errorf("%s gives a %s key = %t, want %t", creator, role, got, i < most)
			}
		}
	}
}

func TestPolicy_ServerManage(t *testing.T) {
	for _, c := range []struct {
		who  Principal
		want bool
	}{
		{Principal{Kind: KindUser, Role: RoleViewer, ServerAdmin: true}, true},
		{Principal{Kind: KindUser, Role: RoleOwner}, false},
		{Principal{Kind: KindAPIKey}, false},
		{Principal{}, false},
	} {
		if got := c.who.Can(ServerManage); got != c.want {
			t.Errorf("%+v can %s = %t, want %t", c.who, ServerManage, got, c.want)
		}
	}
}

// The list is what Can says, sorted, so that the interface needs no table of its own.
func TestPolicy_Permissions(t *testing.T) {
	viewer := []string{"document.read", "member.read", "org.read", "profile.manage", "template.read"}
	for _, c := range []struct {
		who  Principal
		want []string
	}{
		{Principal{Kind: KindUser, Role: RoleViewer}, viewer},
		{Principal{Kind: KindUser, Role: RoleViewer, ServerAdmin: true}, []string{"document.read", "member.read", "org.read", "profile.manage", "server.manage", "template.read"}},
		{Principal{Kind: KindAPIKey, Role: RoleViewer}, []string{"document.read", "member.read", "org.read", "template.read"}},
		{Principal{}, []string{}}, // an empty list, not null in the answer
	} {
		if got := c.who.Permissions(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %#v, want %#v", c.who, got, c.want)
		}
	}
}

func TestPolicy_UnknownAction(t *testing.T) {
	if (Principal{Kind: KindUser, Role: RoleOwner, ServerAdmin: true}).Can("no.such") {
		t.Error("an action outside the table is allowed")
	}
}

func TestRequire(t *testing.T) {
	owner := Principal{UserID: "u", OrgID: "o", Role: RoleOwner, Kind: KindUser}
	viewer := Principal{UserID: "u", OrgID: "o", Role: RoleViewer, Kind: KindUser}

	for _, c := range []struct {
		name string
		who  *Principal
		want int
	}{
		{"allowed", &owner, http.StatusOK},
		{"role is not enough", &viewer, http.StatusForbidden},
		{"nobody", nil, http.StatusUnauthorized},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got Principal
			app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
			app.Get("/", func(ctx fiber.Ctx) error {
				if c.who != nil {
					Set(ctx, *c.who)
				}
				return ctx.Next()
			}, Require(OrgDelete), func(ctx fiber.Ctx) error {
				got = From(ctx)
				return nil
			})

			resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != c.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, c.want)
			}
			if c.want == http.StatusOK && got != *c.who {
				t.Errorf("principal = %+v, want %+v", got, *c.who)
			}
		})
	}
}
