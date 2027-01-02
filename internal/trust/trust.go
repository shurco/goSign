// Package trust keeps the authorities that the verification of signatures trusts. They come from the
// lists of Adobe: one with the qualified authorities of the European Union, one of its own.
package trust

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/utils"
)

const (
	updateDays      = 1
	downloadTimeout = 2 * time.Minute
)

// addresses of the lists, by the name in the column "list".
var addresses = map[string]string{
	"eutl12": "https://trustlist.adobe.com/eutl12.acrobatsecuritysettings",
	"tl12":   "https://trustlist.adobe.com/tl12.acrobatsecuritysettings",
}

// Update downloads the lists, unless that was done today. A table without rows counts as never.
// With the download turned off it does nothing, and the lists that are there stay.
func Update(ctx context.Context) error {
	if !config.Data().TrustListDownload {
		return nil
	}
	return update(ctx, &queries.DB.TrustQueries, netguard.Client(netguard.Public, downloadTimeout), addresses)
}

func update(ctx context.Context, q *queries.TrustQueries, client *http.Client, addresses map[string]string) error {
	last, err := q.TimeUpdateAdobeTL(ctx)
	if err != nil {
		return err
	}
	if last != nil && utils.DaysBetween(*last, time.Now()) < updateDays {
		return nil
	}

	fmt.Printf("├─[🌍] Updating the list of trusted Adobe certificates\n")
	// All of them before the first change: with one new list the next try would come a day later.
	lists := map[string][]models.TrustCert{}
	for name, address := range addresses {
		file, err := download(ctx, client, address)
		if err != nil {
			return fmt.Errorf("trust list %s: %w", name, err)
		}
		if lists[name], err = parse(file); err != nil {
			return fmt.Errorf("trust list %s: %w", name, err)
		}
	}
	for name, certs := range lists {
		if err := q.ReplaceList(ctx, name, certs); err != nil {
			return fmt.Errorf("trust list %s: %w", name, err)
		}
	}
	return nil
}
