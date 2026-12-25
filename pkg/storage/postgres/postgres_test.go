package postgres

import "testing"

func TestNew_InvalidURL(t *testing.T) {
	pool, err := New(t.Context(), Config{URL: "postgres://localhost:not-a-port/db"})
	if err == nil {
		pool.Close()
		t.Fatal("New() accepted an invalid URL")
	}
}
