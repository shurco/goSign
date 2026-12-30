package trust

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const maxList = 30 << 20 // the largest one has 5 MB in 2026

func download(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	file, err := io.ReadAll(io.LimitReader(resp.Body, maxList+1))
	if err != nil {
		return nil, err
	}
	if len(file) > maxList {
		return nil, errors.New("the file is too large")
	}
	return file, nil
}
