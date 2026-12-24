package queries

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// pending are the methods that still take no organization, by the task of plan 1A that converts them.
var pending = map[int][]string{
	6: {
		"SubmissionRepository.CreateEvent", "SubmissionRepository.CreateSubmission", "SubmissionRepository.GetSubmission",
		"SubmissionRepository.UpdateSubmissionState", "SubmissionRepository.CreateSubmitter", "SubmissionRepository.GetSubmitters",
		"SubmissionRepository.GetSubmittersByOrder", "SubmissionRepository.GetSubmitter", "SubmissionRepository.UpdateSubmitterStatus",
		"SubmitterResourceRepository.List", "SubmitterResourceRepository.Get", "SubmitterResourceRepository.Update",
	},
	7: {
		"APIKeyRepository.UpdateLastUsed", "APIKeyRepository.Create", "APIKeyRepository.SetEnabled", "APIKeyRepository.Delete",
		"APIKeyRepository.ListByAccount",
		"EmailTemplateQueries.GetEmailTemplate", "EmailTemplateQueries.GetAllEmailTemplates", "EmailTemplateQueries.CreateEmailTemplate",
		"EmailTemplateQueries.UpdateEmailTemplate", "EmailTemplateQueries.DeleteEmailTemplate", "EmailTemplateQueries.GetEmailTemplateByID",
		"WebhookQueries.ListWebhooks", "WebhookQueries.GetWebhook", "WebhookQueries.CreateWebhook", "WebhookQueries.UpdateWebhook",
		"WebhookQueries.DeleteWebhook", "WebhookQueries.EnabledWebhooksForEvent", "WebhookQueries.MarkTriggered", "WebhookQueries.MarkFailed",
	},
	8: {
		"OrganizationQueries.GetOrganization", "OrganizationQueries.UpdateOrganization", "OrganizationQueries.DeleteOrganization",
		"OrganizationQueries.AddOrganizationMember",
	},
	9: {"OrganizationQueries.CreateOrganizationInvitation"},
}

// noOrganization are the methods that need no organization, with the reason. A name without a
// method stands for all methods of the type.
var noOrganization = map[string]string{
	"SettingQueries": "settings of the whole server",
	"TrustQueries":   "trust lists of the whole server",
	"UserQueries":    "a user belongs to no organization",

	"APIKeyRepository.GetByKeyHash":                    "the hash of the key gives the organization",
	"SubmissionRepository.GetSubmitterBySlug":          "a signer has only the slug of the link",
	"OrganizationQueries.GetOrganizationInvitation":    "the token of the invitation gives the organization",
	"OrganizationQueries.AcceptOrganizationInvitation": "the token of the invitation gives the organization",
	"OrganizationQueries.CreateOrganization":           "makes the organization",
	"OrganizationQueries.GetUserOrganizations":         "lists the organizations of a user",
	"OrganizationQueries.PersonalOrganization":         "finds the organization of a user",
	"TemplateQueries.CreateStorageBlob":                "a blob belongs to a template only after CreateStorageAttachment",
}

// Every method that reads or changes the data of an organization takes orgID right after ctx.
func TestQueries_OrgIDSecond(t *testing.T) {
	methods := exportedMethods(t)

	listed := map[string]bool{}
	for name := range noOrganization {
		listed[name] = true
	}
	for _, names := range pending {
		for _, name := range names {
			listed[name] = true
		}
	}

	used := map[string]bool{}
	for name, params := range methods {
		receiver, _, _ := strings.Cut(name, ".")
		entry := name
		if listed[receiver] {
			entry = receiver
		}
		used[entry] = true

		ok := len(params) > 1 && params[0] == "ctx context.Context" && params[1] == "orgID string"
		switch {
		case !ok && !listed[entry]:
			t.Errorf("%s(%s): want ctx context.Context, orgID string first", name, strings.Join(params, ", "))
		case ok && entry == name && listed[entry]:
			t.Errorf("%s takes orgID, remove it from the list", name)
		}
	}
	for name := range listed {
		if !used[name] {
			t.Errorf("%s is in a list, but not in the code", name)
		}
	}
}

// exportedMethods returns the parameters ("name type") of every exported method of the package.
func exportedMethods(t *testing.T) map[string][]string {
	t.Helper()

	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("list the package: %v", err)
	}
	methods := map[string][]string{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() {
				continue
			}
			params := []string{}
			for _, field := range fn.Type.Params.List {
				for _, name := range field.Names {
					params = append(params, name.Name+" "+types.ExprString(field.Type))
				}
			}
			receiver := strings.TrimPrefix(types.ExprString(fn.Recv.List[0].Type), "*")
			methods[receiver+"."+fn.Name.Name] = params
		}
	}
	return methods
}
