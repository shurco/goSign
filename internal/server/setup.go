package server

import (
	"context"

	"github.com/shurco/gosign/internal/config"
	public "github.com/shurco/gosign/internal/handlers/public"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/pkg/logging"
)

// logSetupLink writes the link that creates the administrator into the log, while the server has no user.
func logSetupLink(ctx context.Context, cfg *config.Config) error {
	hasUsers, err := queries.DB.HasUsers(ctx)
	if err != nil || hasUsers {
		return err
	}
	logging.Log.Warn().Str("link", cfg.AppLink("/setup?token="+public.SetupToken())).
		Msg("The server has no users yet. Open the link to create the administrator")
	return nil
}
