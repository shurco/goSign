package overlay

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/font"
)

const defaultDateFormat = "DD/MM/YYYY"

func isPicture(field docform.Field) bool {
	return field.IsSignature() || field.Type == docform.TypeImage
}

// isMark reports whether the place gets a mark and not a text.
func isMark(field docform.Field, place docform.Place) bool {
	switch field.Type {
	case docform.TypeCheckbox:
		return true
	case docform.TypeRadio, docform.TypeSelect, docform.TypeMultiple:
		return place.OptionID != ""
	}
	return false
}

func isMarked(field docform.Field, place docform.Place, value any) bool {
	if field.Type == docform.TypeCheckbox {
		return value == true
	}
	i := slices.IndexFunc(field.Options, func(o docform.Option) bool { return o.ID == place.OptionID })
	if i < 0 {
		return false
	}
	if choices, many := value.([]any); many {
		return slices.Contains(choices, any(field.Options[i].Label))
	}
	return value == field.Options[i].Label
}

// textIn is the text that the field prints in the place. It is empty if there is no answer, or a picture or a mark.
func textIn(field docform.Field, place docform.Place, value any) string {
	if isPicture(field) || isMark(field, place) {
		return ""
	}
	text := plainText(value)
	switch field.Type {
	case docform.TypeCells:
		return font.Clean(text) // each space has its cell
	case docform.TypeDate:
		text = formatDate(text, field.Look.Format)
	case docform.TypeNumber:
		text = formatNumber(text, field.Look.Format)
	}
	return strings.TrimSpace(font.Clean(text))
}

func plainText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		var parts []string
		for _, item := range v {
			if part := strings.TrimSpace(fmt.Sprint(item)); part != "" {
				parts = append(parts, part)
			}
		}
		return strings.Join(parts, ", ")
	case map[string]any: // the answer to a file field
		if file, ok := docform.AttachmentOf(v); ok {
			return file.Name + "\nSHA-256: " + file.SHA256
		}
	}
	return fmt.Sprint(value)
}

// dateParts are the parts of a date pattern as layouts of time.Format.
var dateParts = map[string]string{
	"YYYY": "2006", "YY": "06", "MMMM": "January", "MMM": "Jan", "MM": "01", "M": "1", "DD": "02", "D": "2",
}

var datePart = regexp.MustCompile(`Y+|M+|D+|[A-Za-z]`)

// formatDate writes an ISO date by the pattern of the editor, for example MMMM D, YYYY. It returns the value as it is
// if the value is no date or the pattern has other letters than its parts.
func formatDate(value, pattern string) string {
	value = strings.TrimSpace(value)
	if pattern == "" {
		pattern = defaultDateFormat
	}
	date, err := time.Parse(time.DateOnly, value[:min(len(value), len(time.DateOnly))])
	if err != nil {
		return value
	}
	parts := datePart.FindAllString(pattern, -1)
	if len(parts) == 0 || slices.ContainsFunc(parts, func(part string) bool { return dateParts[part] == "" }) {
		return value
	}
	return datePart.ReplaceAllStringFunc(pattern, func(part string) string { return date.Format(dateParts[part]) })
}

// formatNumber writes a number in the format of the editor. It returns the value as it is if it is no number or the
// format is unknown.
func formatNumber(value, format string) string {
	value = strings.TrimSpace(value)
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return value
	}
	switch format {
	case "comma":
		return group(number, ",", ".", -1)
	case "dot":
		return group(number, ".", ",", -1)
	case "space":
		return group(number, " ", ",", -1)
	case "usd":
		return "$" + group(number, ",", ".", 2)
	case "eur":
		return "€" + group(number, ".", ",", 2)
	case "gbp":
		return "£" + group(number, ",", ".", 2)
	case "percent":
		return group(number, "", ".", -1) + "%"
	}
	return value
}

// group writes the number with separators. With decimals -1 it keeps as many as the number has.
func group(number float64, thousands, point string, decimals int) string {
	whole, fraction, _ := strings.Cut(strconv.FormatFloat(math.Abs(number), 'f', decimals, 64), ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + thousands + whole[i:]
	}
	if fraction != "" {
		whole += point + fraction
	}
	if number < 0 {
		return "-" + whole
	}
	return whole
}

// styleOf is the style of the font for the one of the editor.
func styleOf(style string) string {
	switch style {
	case "bold":
		return font.Bold
	case "italic":
		return font.Italic
	case "bold_italic":
		return font.BoldItalic
	}
	return font.Regular
}

var hexColor = regexp.MustCompile(`^#?[0-9A-Fa-f]{6}$`)

// colorOf reads #RRGGBB. Everything else is black.
func colorOf(text string) (r, g, b uint8) {
	text = strings.TrimSpace(text)
	if !hexColor.MatchString(text) {
		return 0, 0, 0
	}
	v, _ := strconv.ParseUint(strings.TrimPrefix(text, "#"), 16, 24)
	return uint8(v >> 16), uint8(v >> 8), uint8(v) //nolint:gosec // one byte each
}
