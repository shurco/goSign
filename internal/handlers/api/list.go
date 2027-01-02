package api

import (
	"encoding/base64"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// Every list answers with webutil.List and takes limit and cursor. The long ones (documents,
// templates, events) are cut in the database, the short ones by pageOf.

var errCursor = fiber.NewError(fiber.StatusBadRequest, "The cursor is not valid")

// cursorParam reads where a part of a list begins.
func cursorParam(c fiber.Ctx) (queries.Cursor, error) {
	cursor, err := queries.ParseCursor(c.Query("cursor"))
	if err != nil {
		return cursor, errCursor
	}
	return cursor, nil
}

// limitParam reads how long a part of a list may be, 100 at most.
func limitParam(c fiber.Ctx, usual int) int {
	limit := fiber.Query[int](c, "limit")
	if limit < 1 {
		return usual
	}
	return min(limit, 100)
}

// pageOf cuts a part out of a list that is read whole. key puts the rows in order and tells them
// apart. The cursor is the key of the last row of the part before, so rows that are added or
// deleted do not move the parts.
//
// ponytail: the whole list is read for every part, which is fine for what one document or the
// settings of one organization have. Cut in the query when a list can have thousands of rows.
func pageOf[T any](c fiber.Ctx, items []T, key func(T) string) (webutil.List[T], error) {
	after, err := base64.RawURLEncoding.DecodeString(c.Query("cursor"))
	if err != nil {
		return webutil.List[T]{}, errCursor
	}
	slices.SortStableFunc(items, func(a, b T) int { return strings.Compare(key(a), key(b)) })
	if len(after) > 0 {
		start := slices.IndexFunc(items, func(item T) bool { return key(item) > string(after) })
		if start < 0 {
			start = len(items)
		}
		items = items[start:]
	}
	limit, next := limitParam(c, 100), ""
	if len(items) > limit {
		items = items[:limit]
		next = base64.RawURLEncoding.EncodeToString([]byte(key(items[limit-1])))
	}
	return webutil.NewList(items, next), nil
}

// newestFirst is the key of a list in the order of (created_at, id), the newest first.
func newestFirst(created time.Time, id string) string {
	return fmt.Sprintf("%019d %s", math.MaxInt64-created.UnixMicro(), id)
}

// ordinal is the key of a list in the order of a number that is not negative.
func ordinal(n int, id string) string { return fmt.Sprintf("%010d %s", n, id) }
