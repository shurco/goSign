// Package brand is how an organization shows itself to the people who sign its documents.
package brand

import (
	"cmp"
	"context"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/shurco/gosign/internal/queries"
)

// Brand is the brand that applies to an organization.
type Brand struct {
	Name       string // of the brand, or of the organization
	LogoFileID string // a file of the kind "brand" of the organization, "" without a logo
	Color      string // #rrggbb, "" for the colours of goSign
	TextColor  string // #ffffff or #000000, on Color; "" without Color
	SenderName string // "" if not set
	ReplyTo    string // "" if not set
	Footer     string // of the emails, "" if not set
}

// For returns the brand of the organization, pgx.ErrNoRows if there is no such organization. The
// bytes of the logo are read with files.Store.Open(ctx, orgID, LogoFileID).
func For(ctx context.Context, orgID string) (Brand, error) {
	stored, err := queries.DB.GetBrand(ctx, orgID)
	if err != nil {
		return Brand{}, err
	}
	b := Brand{
		Name:       cmp.Or(stored.Name, stored.OrganizationName),
		LogoFileID: stored.LogoFileID,
		Color:      stored.Color,
		SenderName: stored.SenderName,
		ReplyTo:    stored.ReplyTo,
		Footer:     stored.EmailFooter,
	}
	if b.Color != "" {
		b.TextColor = textColor(b.Color)
	}
	return b, nil
}

// UnsafeName tells whether a name has a character that has no place in it: a control character, which
// can add a header to an email, or one that changes the direction of the text, which can disguise the
// name. The joiners that some scripts need are neither.
func UnsafeName(name string) bool {
	return strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
}

// textColor is white or black, whichever has the higher contrast on the colour (WCAG). One of them
// always has at least 4.5. color is #rrggbb. web/private/src/lib/ui/contrast.ts has the same rule.
func textColor(color string) string {
	l := luminance(color)
	if 1.05/(l+0.05) > (l+0.05)/0.05 {
		return "#ffffff"
	}
	return "#000000"
}

// luminance is the relative luminance of #rrggbb by WCAG.
func luminance(color string) float64 {
	value, _ := strconv.ParseUint(color[1:], 16, 32) // the column and the API take nothing else
	channel := func(shift int) float64 {
		c := float64(value>>shift&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0)
}
