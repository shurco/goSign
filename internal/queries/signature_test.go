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

// noOrganization are the methods that need no organization, by the reason.
var noOrganization = map[string][]string{
	"settings of the whole server": {
		"SettingQueries.GetGlobalSetting", "SettingQueries.GetGlobalSettingFrom", "SettingQueries.GetAllGlobalSettings", "SettingQueries.PatchGlobalSetting",
		"SettingQueries.PatchGlobalSettingIf", "SettingQueries.DeleteGeolocationLicenseKey", "SettingQueries.Registration",
		"SystemQueries.DatabaseTime",
	},
	"trust lists of the whole server": {
		"TrustQueries.Roots", "TrustQueries.ReplaceList", "TrustQueries.TimeUpdateAdobeTL",
	},
	"jobs belong to the server and run for all organizations": {
		"JobQueries.AddJob", "JobQueries.ClaimJob", "JobQueries.FinishJob", "JobQueries.RetryJob", "JobQueries.KillJob",
		"JobQueries.ReturnJob", "JobQueries.KillLostJobs", "JobQueries.DeleteFinishedJobs", "JobQueries.OverdueKindsExcept", "JobQueries.OldestOverdue",
		"JobQueries.ListJobs", "JobQueries.ReviveJob", "JobQueries.RenewJob",
	},
	"a user belongs to no organization": {
		"UserQueries.HasUsers", "UserQueries.DatabaseMark", "UserQueries.CreateFirstAdmin", "UserQueries.GetUserByEmail", "UserQueries.GetUserByID",
		"UserQueries.PromoteToAdmin", "UserQueries.UpdateProfile", "UserQueries.HasSignedInFrom",
		"UserQueries.UserByIdentity", "UserQueries.IdentityEmail", "UserQueries.LinkIdentity", "UserQueries.CreateIdentityUser",
		"UserQueries.UnlinkIdentities",
		"UserQueries.MarkEmailAsVerified", "UserQueries.CreateEmailVerificationToken",
		"UserQueries.ValidateEmailVerificationToken", "UserQueries.MarkEmailVerificationTokenAsUsed",
		"UserQueries.UpdatePassword", "UserQueries.ResetPassword", "UserQueries.CreatePasswordResetToken",
		"UserQueries.ValidatePasswordResetToken", "UserQueries.MarkPasswordResetTokenAsUsed",
		"UserQueries.RequestEmailChange", "UserQueries.RenewEmailChangeToken", "UserQueries.UndoEmailChangeToken", "UserQueries.ChangeEmail",
		"UserQueries.GetOTPSecret", "UserQueries.Enable2FA", "UserQueries.Disable2FA", "UserQueries.UseOTPStep",
		"UserQueries.ReplaceRecoveryCodes", "UserQueries.UseRecoveryCode", "UserQueries.ResetTwoFactor",
	},
	"a session belongs to a user, who belongs to no organization": {
		"SessionQueries.CreateSession", "SessionQueries.RotateSession", "SessionQueries.SessionOfUsedToken",
		"SessionQueries.RevokeSession", "SessionQueries.ListSessions", "SessionQueries.DeleteEndedSessions",
	},
	"makes the organization":                     {"OrganizationQueries.CreateOrganization"},
	"the hash of the key gives the organization": {"APIKeyRepository.GetByKeyHash"},
	"the signature of the address is the proof":  {"FileQueries.PublicPicture", "ExportQueries.Owner"},
	"a purge runs for all organizations": {
		"BatchQueries.Erase", "BatchQueries.FailLost", "ExportQueries.Expired", "ExportQueries.FailStale", "IdempotencyQueries.Purge",
		"WebhookQueries.DeleteDeliveriesBefore", "WebhookQueries.ForgetOldSecrets",
	},
	"a certificate of any organization of this server": {"SigningKeyQueries.HasGenerated"},
	"the id of the document is on its paper":           {"DocumentQueries.FinishedFile"},
	"who has the finished file reads more in it":       {"DocumentQueries.BySHA256"},
	"the token of the invitation gives the organization": {
		"OrganizationQueries.GetOrganizationInvitation", "OrganizationQueries.AcceptOrganizationInvitation",
		"OrganizationQueries.CheckOrganizationInvitation", "UserQueries.CreateInvitedUser",
	},
	"who the provider of sign-in names is invited to some organization": {"OrganizationQueries.HasOpenInvitation"},
	"the job of an invitation has only its id": {
		"OrganizationQueries.RenewInvitationToken", "OrganizationQueries.UndoInvitationToken",
	},
}

// Every method that reads or changes the data of an organization takes orgID right after ctx.
func TestQueries_OrgIDSecond(t *testing.T) {
	methods := exportedMethods(t)

	listed := map[string]bool{}
	for _, names := range noOrganization {
		for _, name := range names {
			listed[name] = true
		}
	}

	for name, params := range methods {
		ok := len(params) > 1 && params[0] == "ctx context.Context" && params[1] == "orgID string"
		switch {
		case !ok && !listed[name]:
			t.Errorf("%s(%s): want ctx context.Context, orgID string first", name, strings.Join(params, ", "))
		case ok && listed[name]:
			t.Errorf("%s takes orgID, remove it from the list", name)
		}
	}
	for name := range listed {
		if _, ok := methods[name]; !ok {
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
