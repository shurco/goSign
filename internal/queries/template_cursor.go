package queries

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
	"uuid"
)

// templateCursor is the last row of a part of the list of templates: the value that the list is
// ordered by, and the id. A cursor of another order is not one of this list.
type templateCursor struct {
	SortBy string `json:"s"`
	Order  string `json:"o"`
	Value  string `json:"v"` // of the column of SortBy, as PostgreSQL writes it
	ID     string `json:"id"`
}

func (c templateCursor) text() string {
	raw, _ := json.Marshal(c) // a struct of strings
	return base64.RawURLEncoding.EncodeToString(raw)
}

// parseTemplateCursor reads the text of a cursor from a client for a list in this order.
func parseTemplateCursor(text, sortBy, order string) (templateCursor, error) {
	var c templateCursor
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || json.Unmarshal(raw, &c) != nil || c.SortBy != sortBy || c.Order != order {
		return c, ErrCursor
	}
	// PostgreSQL would fail the query on a value that it cannot read.
	valid := !strings.ContainsRune(c.Value, 0)
	if sortBy != "name" {
		at, err := time.Parse("2006-01-02 15:04:05.999999", c.Value)
		valid = err == nil && at.Year() > 0 // the year 0 is none for PostgreSQL
	}
	id, err := uuid.Parse(c.ID)
	if err != nil || !valid {
		return c, ErrCursor
	}
	c.ID = id.String() // Parse takes forms that PostgreSQL does not
	return c, nil
}
