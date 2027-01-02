package trust

import (
	"context"
	"net/http"

	"github.com/shurco/firmisto/pkg/netguard"
)

const maxList = 30 << 20 // the largest one has 5 MB in 2026

func download(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	return netguard.Fetch(client, request, maxList)
}
