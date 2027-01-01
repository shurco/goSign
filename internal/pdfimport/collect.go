package pdfimport

import (
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/pdf/detect"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/form"
	"github.com/shurco/firmisto/pkg/pdf/text"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	// warningCovered means that a tag is hidden under a white rectangle and can still be read from the file.
	warningCovered = "tags_covered"

	maxProblems = 100 // of one request, that it tells

	// The most places and choices that the fields of one request have together. The limits of one field alone
	// would let a small file make a template of tens of MB.
	maxPlaces, maxChoices = 10_000, 10_000

	// The least size in points of a signature that a tag asks for without one.
	signatureWidth, signatureHeight = 120, 40
)

// fileField is a field of a file on the pages of all files, before they are stored.
type fileField struct {
	form.Field
	tag            bool
	signer, format string // of a tag
}

// collector gathers the fields and the problems of the files of one request.
type collector struct {
	options  Options
	room     int            // how many more fields the template takes
	roles    []docform.Role // of the template, and those that the tags add
	fields   []fileField
	named    map[tagName]int // the index in fields of a field of a tag with a name
	problems []Problem
	pages    int // of the files that have been read

	places, choices int // of all fields
}

// tagName tells the tags that are one field: those with one name, type and signer.
type tagName struct {
	kind, name string
	signer     int
}

func newCollector(options Options, room int, roles []docform.Role) *collector {
	if options.OnlySigners != nil {
		roles = nil
		for _, id := range options.OnlySigners {
			roles = append(roles, docform.Role{ID: id, Name: id})
		}
	}
	return &collector{options: options, room: room, roles: roles, named: map[tagName]int{}}
}

func (c *collector) left() int { return c.room - len(c.fields) }

// takes tells if the request has room for so many more places and choices.
func (c *collector) takes(places, choices int) bool {
	return c.places+places <= maxPlaces && c.choices+choices <= maxChoices
}

// addForm takes the fields of the PDF form of the file that is read.
func (c *collector) addForm(fields []form.Field) {
	for _, f := range fields {
		// Forms seldom mark it required, and a signature that can be skipped is not what the field is for.
		f.Required = f.Required || f.Type == docform.TypeSignature
		f.Places = slices.Clone(f.Places) // the places of the caller name the widgets of the file
		for i := range f.Places {
			f.Places[i].Page += c.pages
		}
		c.places, c.choices = c.places+len(f.Places), c.choices+len(f.Options)
		c.fields = append(c.fields, fileField{Field: f})
	}
}

// finder reads the tags of the pages of the file that is read, whose sizes are given.
func (c *collector) finder(sizes []engine.Size) func(int, []engine.Char, bool) []engine.Span {
	return func(page int, chars []engine.Char, skipped bool) (spans []engine.Span) {
		if skipped {
			c.report(detect.Problem{Code: detect.ProblemTooMuchText, Page: page})
			return nil
		}
		tags, problems := detect.Tags(text.Lines(page, chars))
		for _, p := range problems {
			c.report(p)
		}
		for _, tag := range tags {
			if code := c.addTag(tag, sizes[page]); code != "" {
				c.report(detect.Problem{Code: code, Page: page, Area: tag.Area, Text: tag.Text})
				continue
			}
			spans = append(spans, engine.Span{From: tag.From, To: tag.To, Area: tag.Area})
		}
		return spans
	}
}

func (c *collector) report(p detect.Problem) {
	if len(c.problems) >= maxProblems {
		return
	}
	c.problems = append(c.problems, Problem{
		Code: p.Code, Page: c.pages + p.Page + 1, Text: p.Text, X: p.Area.X, Y: p.Area.Y, W: p.Area.W, H: p.Area.H,
	})
}

// addTag makes a field of the tag, or one more place of the field of its name. The code tells why it cannot.
func (c *collector) addTag(tag detect.Tag, size engine.Size) (code string) {
	if tag.Area.W <= 0 || tag.Area.H <= 0 {
		return detect.ProblemOutsidePage
	}
	roles, signer := c.roles, 0
	if tag.Signer != "" {
		roles, signer = signerOf(c.roles, tag.Signer)
	}
	switch {
	case c.options.OnlySigners != nil && (signer < 0 || signer >= len(c.roles)):
		return detect.ProblemUnknownSigner
	case signer < 0:
		return detect.ProblemTooManySigners
	}

	if !c.takes(1, len(tag.Options)) {
		return detect.ProblemTooManyFields
	}
	place := form.Place{Annot: engine.Annot{Page: c.pages + tag.Page}, Rect: placeOf(tag, size), Option: -1}
	key := tagName{tag.Type, strings.ToLower(tag.Name), signer}
	if n, found := c.named[key]; found && len(c.fields[n].Places) < docform.MaxPages {
		had := len(c.fields[n].Options)
		c.fields[n].add(tag, place)
		c.places, c.choices = c.places+1, c.choices+len(c.fields[n].Options)-had
		return ""
	}
	if c.left() <= 0 {
		return detect.ProblemTooManyFields
	}
	f := fileField{
		Field:  form.Field{Name: tag.Name, Type: tag.Type, Required: !tag.Optional},
		tag:    true,
		signer: tag.Signer, format: tag.Format,
	}
	switch tag.Type {
	case docform.TypeCheckbox:
		f.Value = false
	case docform.TypeDate:
		f.Value = docform.SigningDate // as a date field that the editor makes
	}
	f.add(tag, place)
	c.places, c.choices = c.places+1, c.choices+len(f.Options)
	c.roles = roles
	if tag.Name != "" {
		c.named[key] = len(c.fields)
	}
	c.fields = append(c.fields, f)
	return ""
}

// add gives the field the place of the tag. A radio tag is one choice of its group; the choices of a list
// are those of its first tag.
func (f *fileField) add(tag detect.Tag, place form.Place) {
	switch {
	case tag.Type == docform.TypeRadio:
		if place.Option = slices.Index(f.Options, tag.Options[0]); place.Option < 0 {
			place.Option = len(f.Options)
			f.Options = append(f.Options, tag.Options[0])
		}
	case len(f.Places) == 0:
		f.Options = tag.Options
	}
	f.Places = append(f.Places, place)
}

// placeOf is where the field of a tag stands: as wide as the tag and as high as its line, on the line, unless
// the tag or the type asks for another size. A field that is higher than the line grows upwards, as one signs
// on a line.
func placeOf(tag detect.Tag, size engine.Size) engine.Box {
	line := tag.Area.H * size.H
	w, h := tag.Width, tag.Height
	if w == 0 {
		switch w = tag.Area.W * size.W; tag.Type {
		case docform.TypeSignature:
			w = max(w, signatureWidth)
		case docform.TypeCheckbox, docform.TypeRadio:
			w = line
		}
	}
	if h == 0 {
		if h = line; tag.Type == docform.TypeSignature {
			h = max(h, signatureHeight)
		}
	}
	w, h = min(w, size.W), min(h, size.H)
	x := min(tag.Area.X*size.W, size.W-w)
	y := min(max((tag.Area.Y+tag.Area.H)*size.H-h, 0), size.H-h)
	return engine.Box{X: x / size.W, Y: y / size.H, W: w / size.W, H: h / size.H}
}

// imported are the fields on the stored pages, whose order is that of the pages of the files. It gives the
// problems the ids of their pages.
func (c *collector) imported(pages []docform.Page) Imported {
	for i := range c.problems {
		c.problems[i].PageID = pages[c.problems[i].Page-1].ID
	}
	im := Imported{Fields: templateFields(c.fields, pages), Signers: map[string]string{}}
	for n, f := range c.fields {
		if f.signer != "" {
			im.Signers[im.Fields[n].ID] = f.signer
		}
	}
	return im
}

func (c *collector) summary() Summary {
	s := Summary{Problems: c.problems}
	for _, f := range c.fields {
		if f.tag {
			s.TagFields++
		} else {
			s.FormFields++
		}
	}
	return s
}

// refusal is the answer of a strict import to files with a wrong tag, nil without one.
func (c *collector) refusal() error {
	if !c.options.Strict || len(c.problems) == 0 {
		return nil
	}
	return webutil.NewErrorData(fiber.StatusUnprocessableEntity, webutil.CodeTagsInvalid,
		"The text of the file has tags that cannot become fields", map[string]any{"problems": c.problems})
}
