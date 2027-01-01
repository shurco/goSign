package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestLimitParam(t *testing.T) {
	for query, want := range map[string]int{"": 20, "limit=0": 20, "limit=-1": 20, "limit=x": 20, "limit=5": 5, "limit=200": 100} {
		app := fiber.New()
		app.Get("/", func(c fiber.Ctx) error { return c.SendString(strconv.Itoa(limitParam(c, 20))) })
		if got := fetch(t, app, "/?"+query); got != strconv.Itoa(want) {
			t.Errorf("%q: limit = %s, want %d", query, got, want)
		}
	}
}

// A row that is added or deleted between two parts does not move the next one.
func TestPageOf(t *testing.T) {
	var rows []int
	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", func(c fiber.Ctx) error {
		list, err := pageOf(c, append([]int(nil), rows...), func(n int) string { return ordinal(n, "") })
		if err != nil {
			return err
		}
		return c.JSON(list)
	})
	part := func(query string) (items []int, next string) {
		t.Helper()
		var list webutil.List[int]
		body := fetch(t, app, "/?"+query)
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatalf("%s: %q", query, body)
		}
		return list.Items, list.NextCursor
	}

	rows = []int{40, 10, 30, 20}
	items, next := part("limit=2")
	if !slices.Equal(items, []int{10, 20}) || next == "" {
		t.Fatalf("first part = %v %q", items, next)
	}
	rows = []int{5, 40, 30} // 20, the last of the part, is gone and 5 is new
	if items, next = part("limit=2&cursor=" + next); !slices.Equal(items, []int{30, 40}) || next != "" {
		t.Errorf("second part = %v %q, want 30,40 and the end", items, next)
	}
	if got := fetch(t, app, "/?cursor=%21"); got != `{"success":false,"message":"The cursor is not valid","code":"validation_failed"}` {
		t.Errorf("bad cursor: %s", got)
	}
}

func fetch(t *testing.T, app *fiber.App, target string) string {
	t.Helper()

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, target, nil))
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(body)
}
