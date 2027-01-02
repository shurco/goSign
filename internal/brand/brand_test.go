package brand

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

func TestTextColor_Contrast(t *testing.T) {
	contrast := func(a, b string) float64 {
		light, dark := max(luminance(a), luminance(b)), min(luminance(a), luminance(b))
		return (light + 0.05) / (dark + 0.05)
	}
	for color, want := range map[string]string{"#000000": "#ffffff", "#ffffff": "#000000", "#d42c0c": "#ffffff", "#ffc93d": "#000000"} {
		if got := textColor(color); got != want {
			t.Errorf("textColor(%s) = %s, want %s", color, got, want)
		}
	}
	// Steps of 5 in each channel go through every shade, also the greys around #777777.
	for r := 0; r < 256; r += 5 {
		for g := 0; g < 256; g += 5 {
			for b := 0; b < 256; b += 5 {
				color := fmt.Sprintf("#%02x%02x%02x", r, g, b)
				if got := contrast(textColor(color), color); got < 4.5 {
					t.Fatalf("%s on %s has a contrast of %.2f", textColor(color), color, got)
				}
			}
		}
	}
}

func TestFor(t *testing.T) {
	pool := testutil.NewTestDB(t)
	queries.New(pool)
	org := testutil.User1.OrganizationID
	var name string
	if err := pool.QueryRow(t.Context(), `SELECT name FROM organization WHERE id = $1`, org).Scan(&name); err != nil {
		t.Fatal(err)
	}

	if got, err := For(t.Context(), org); err != nil || got != (Brand{Name: name}) {
		t.Errorf("without a brand: %+v, %v, want only the name of the organization", got, err)
	}
	settings := models.BrandSettings{Name: "Acme", Color: "#ffc93d", SenderName: "Ann", ReplyTo: "ann@example.com", EmailFooter: "Bye"}
	if err := queries.DB.SaveBrand(t.Context(), org, settings); err != nil {
		t.Fatal(err)
	}
	want := Brand{Name: "Acme", Color: "#ffc93d", TextColor: "#000000", SenderName: "Ann", ReplyTo: "ann@example.com", Footer: "Bye"}
	if got, err := For(t.Context(), org); err != nil || got != want {
		t.Errorf("For() = %+v, %v, want %+v", got, err, want)
	}
	if _, err := For(t.Context(), "00000000-0000-0000-0000-000000000000"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("brand of nobody: %v, want no rows", err)
	}
}
