package authz

import (
	"maps"
	"slices"
)

// Action is something a principal wants to do in its organization or on the server.
type Action string

const (
	TemplateRead       Action = "template.read"
	TemplateWrite      Action = "template.write"
	DocumentRead       Action = "document.read"
	DocumentWrite      Action = "document.write"
	OrgRead            Action = "org.read"
	OrgUpdate          Action = "org.update"
	OrgDelete          Action = "org.delete"
	OrgTransfer        Action = "org.transfer" // give the ownership of the organization to another member
	MemberRead         Action = "member.read"
	MemberManage       Action = "member.manage"
	AdminManage        Action = "admin.manage" // give or take the role of an administrator or an owner
	APIKeyManage       Action = "api_key.manage"
	WebhookManage      Action = "webhook.manage"
	BrandManage        Action = "brand.manage"
	MailTemplateManage Action = "mail_template.manage"
	SigningKeyManage   Action = "signing_key.manage"
	BatchWrite         Action = "batch.write"  // send one template to the people of a CSV file
	EmbedManage        Action = "embed.manage" // the sites that may frame the signing pages
	ExportManage       Action = "export.manage"
	ProfileManage      Action = "profile.manage" // what belongs to the person: profile, favorites, own organizations
	ServerManage       Action = "server.manage"  // not in the policy: only Principal.ServerAdmin counts
)

type rule struct {
	roles  []Role
	apiKey bool
}

var (
	everyone = []Role{RoleViewer, RoleMember, RoleAdmin, RoleOwner}
	writers  = []Role{RoleMember, RoleAdmin, RoleOwner}
	admins   = []Role{RoleAdmin, RoleOwner}
	owners   = []Role{RoleOwner}
)

// policy is the only table of rights in an organization. An action that is not here is forbidden.
var policy = map[Action]rule{
	TemplateRead: {everyone, true},
	DocumentRead: {everyone, true},
	OrgRead:      {everyone, true},
	MemberRead:   {everyone, true},

	TemplateWrite: {writers, true},
	DocumentWrite: {writers, true},
	BatchWrite:    {writers, true},

	WebhookManage:      {admins, true},
	BrandManage:        {admins, true},
	MailTemplateManage: {admins, true},
	ExportManage:       {admins, true}, // the whole archive, with every answer

	OrgUpdate:        {admins, false},
	MemberManage:     {admins, false},
	APIKeyManage:     {admins, false},
	SigningKeyManage: {admins, false},
	EmbedManage:      {admins, false}, // a leaked key must not let any site show the signing pages

	OrgDelete:   {owners, false},
	OrgTransfer: {owners, false},
	AdminManage: {owners, false},

	ProfileManage: {everyone, false},
}

// Can reports whether the principal may do the action. An API key may do what its role allows,
// of the actions that are open to keys at all.
func (p Principal) Can(action Action) bool {
	if action == ServerManage {
		return p.ServerAdmin
	}
	if p.Kind == KindAPIKey && !policy[action].apiKey {
		return false
	}
	return slices.Contains(policy[action].roles, p.Role)
}

// Permissions lists every action the principal may do, sorted. The interface offers only these.
func (p Principal) Permissions() []string {
	allowed := []string{} // not null in an answer
	for _, action := range append(slices.Collect(maps.Keys(policy)), ServerManage) {
		if p.Can(action) {
			allowed = append(allowed, string(action))
		}
	}
	slices.Sort(allowed)
	return allowed
}

// MayGiveKey reports whether the principal may make an API key with the role: a key must not do
// more than whoever makes it.
func (p Principal) MayGiveKey(role Role) bool {
	key := Principal{Kind: KindAPIKey, Role: role}
	for action := range policy {
		if key.Can(action) && !p.Can(action) {
			return false
		}
	}
	return true
}
