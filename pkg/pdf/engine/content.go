package engine

import (
	"bufio"
	"errors"
	"io"
	"slices"

	"github.com/klippa-app/go-pdfium/requests"
)

// Nothing of a file starts by itself or brings another file along. ISO 32000-1, 7.11, 8.10.4 and 12.6; 32000-2, 14.13.
var (
	activeKeys  = []string{"OpenAction", "JavaScript", "EmbeddedFiles"}
	activeTypes = []string{
		"JavaScript", "Launch", "GoToR", "GoToE", "URI", "SubmitForm", "ImportData", // values of /S
		"Filespec", "F", "EmbeddedFile", // values of /Type
	}

	// nameableKeys are active too, but short enough to be the name of a font or a picture. The author of a file
	// chooses the keys in the dictionaries under nameLists.
	nameableKeys = []string{"AA", "AF", "EF", "JS", "Ref"}
	nameLists    = []string{"Font", "XObject", "ExtGState", "ColorSpace", "Pattern", "Shading", "Properties", "CharProcs"}

	// hiddenNames decide that a layer is off.
	hiddenNames = []string{"OFF", "OCMD", "AllOff", "AnyOff"}

	keptKeys = []string{"Length", "F", "Root", "OCProperties", "OCGs", "D", "OFF", "BaseState", "Type", "P", "VE"}
)

// maxLayers is how many objects the search for hidden layers remembers.
const maxLayers = 10_000

// maxObjectNumber is more than a file of MaxBytes can have: PDFium numbers the objects of a new file from 1.
const maxObjectNumber = 1 << 23

// content is what the dictionaries of a file tell about it.
type content struct {
	active    bool
	suspects  []int  // objects that are active, unless they are only used as a name list
	elsewhere []bool // by number: objects that something else than a name list refers to

	hidden bool
	root   value
	layers map[int]value // the objects between the catalog and the state of the layers
}

// readContent reads a file that PDFium saved.
func readContent(file io.Reader) (*content, error) {
	c := &content{layers: map[int]value{}}
	return c, objectReader{in: bufio.NewReader(file), entry: c.entry, object: c.object}.read()
}

func (c *content) entry(d *value, key string, v value) {
	list := slices.Contains(nameLists, key)
	switch v.kind {
	case reference:
		if !list {
			c.usedElsewhere(v.number)
		}
	case other, number:
		d.plain = true
	}
	d.suspect = d.suspect || slices.Contains(nameableKeys, key)

	c.active = c.active || slices.Contains(activeKeys, key) ||
		(key == "S" || key == "Type") && slices.Contains(activeTypes, v.name) ||
		v.suspect && (!list || v.plain)
	c.hidden = c.hidden || hiddenMembership(v)

	if slices.Contains(keptKeys, key) {
		if d.entries == nil {
			d.entries = map[string]value{}
		}
		d.entries[key] = v
	}
}

func (c *content) object(id int, v value, stream bool) {
	if v.kind == reference { // an object that is only a way to another one
		c.usedElsewhere(v.number)
	}
	switch {
	case stream && (v.suspect || v.has("F")), v.suspect && v.plain: // /F: the data is in another file
		c.active = true
	case v.suspect:
		c.suspects = append(c.suspects, id)
	case v.kind == name: // rare enough to not look for who uses it
		c.active = c.active || slices.Contains(activeTypes, v.name)
		c.hidden = c.hidden || slices.Contains(hiddenNames, v.name)
	}
	c.hidden = c.hidden || hiddenMembership(v)
	if id == 0 {
		c.root = v.entries["Root"]
	}

	emptyArray := v.kind == array && v.empty
	if !emptyArray && !v.has("OCProperties") && !v.has("OFF") && !v.has("BaseState") && !(v.has("D") && v.has("OCGs")) {
		return
	}
	if len(c.layers) < maxLayers {
		c.layers[id] = v
	} else if !emptyArray { // no real file has so many
		c.hidden = true
	}
}

func (c *content) usedElsewhere(id int) {
	if id < 0 || id > maxObjectNumber {
		c.active = true // not a file that PDFium numbered
		return
	}
	if id >= len(c.elsewhere) {
		c.elsewhere = append(c.elsewhere, make([]bool, id+1-len(c.elsewhere))...)
	}
	c.elsewhere[id] = true
}

func (c *content) isActive() bool {
	return c.active || slices.ContainsFunc(c.suspects, func(id int) bool { return id < len(c.elsewhere) && c.elsewhere[id] })
}

// hasHiddenLayer tells if a layer is off when the file is opened. ISO 32000-1, 8.11.4.
func (c *content) hasHiddenLayer() bool {
	follow := func(v value) value {
		if v.kind == reference {
			return c.layers[v.number]
		}
		return v
	}
	properties := follow(follow(c.root).entries["OCProperties"])
	config := follow(properties.entries["D"])
	off, base := config.entries["OFF"], config.entries["BaseState"]
	return c.hidden || base.name == "OFF" || (off.kind == array || off.kind == reference) && !follow(off).empty
}

// hiddenMembership tells if content is shown only while a layer is off. ISO 32000-1, 8.11.2.2.
func hiddenMembership(v value) bool {
	policy := v.entries["P"].name
	return v.entries["Type"].name == "OCMD" && (policy == "AllOff" || policy == "AnyOff" || v.has("VE"))
}

// hiddenLayers reads the file while PDFium saves it, without a copy in memory.
func (d *Doc) hiddenLayers() (bool, error) {
	read, write := io.Pipe()
	var found *content
	var problem error
	done := make(chan struct{})
	go func() {
		defer close(done)
		found, problem = readContent(read)
		_, _ = io.Copy(io.Discard, read) // PDFium still writes the end of the file
	}()
	_, err := d.pdfium.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{Document: d.ref, Flags: requests.SaveFlagNoIncremental, FileWriter: write})
	_ = write.CloseWithError(err)
	<-done
	if err := errors.Join(err, problem); err != nil {
		return false, err
	}
	return found.hasHiddenLayer(), nil
}
