package sealing

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/utils"
)

// TSASetting is the global setting of the time service.
const TSASetting = "tsa"

// LoadTSA returns the time service of the server, nil if none is set. An error, for example of a
// password that cannot be read, must stop the sealing: without the service the level would be lower.
func LoadTSA(ctx context.Context, settings *queries.SettingQueries) (*sign.TSA, error) {
	saved, err := settings.GetGlobalSetting(ctx, TSASetting)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sealing: read the time service: %w", err)
	}
	address := utils.GetStringFromMap(saved, "url", "")
	if address == "" {
		return nil, nil
	}
	return &sign.TSA{
		URL: address, User: utils.GetStringFromMap(saved, "username", ""), Password: utils.GetStringFromMap(saved, "tsa_password", ""),
	}, nil
}
