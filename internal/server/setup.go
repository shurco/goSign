package server

import (
	"context"

	"github.com/shurco/firmisto/internal/config"
	public "github.com/shurco/firmisto/internal/handlers/public"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/logging"
)

// logSetupLink writes the link that creates the administrator into the log, while the server has no user.
func logSetupLink(ctx context.Context, cfg *config.Config) error {
	hasUsers, err := queries.DB.HasUsers(ctx)
	if err != nil || hasUsers {
		return err
	}
	token, err := public.SetupToken(ctx)
	if err != nil {
		return err
	}
	// The token is after "#", which a browser does not send: no proxy can log it.
	logging.Log.Warn().Str("link", cfg.AppLink("/setup#token="+token)).
		Msg("The server has no users yet. Open the link to create the administrator")
	return nil
}
