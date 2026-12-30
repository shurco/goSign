package netguard

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

// Fetch sends the request and returns the body of the answer, which must have the status 200 and at most limit
// bytes.
func Fetch(client *http.Client, request *http.Request, limit int64) ([]byte, error) {
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("the answer is too large")
	}
	return body, nil
}
