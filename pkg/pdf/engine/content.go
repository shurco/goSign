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
	activeKeys  = []string{"OpenAction", "AA", "JS", "JavaScript", "EmbeddedFiles", "EF", "AF", "Ref"}
	activeTypes = []string{
		"JavaScript", "Launch", "GoToR", "GoToE", "URI", "SubmitForm", "ImportData", // values of /S
		"Filespec", "F", "EmbeddedFile", // values of /Type
	}

	// The keys in these dictionaries are names that the author of the file chose. A font can have the name /AA.
	nameLists = []string{"Font", "XObject", "ExtGState", "ColorSpace", "Pattern", "Shading", "Properties", "CharProcs"}

	keptKeys = []string{"Length", "F", "Root", "OCProperties", "OCGs", "D", "OFF", "BaseState", "Type", "P", "VE"}
)

// maxLayers is how many objects the search for hidden layers remembers.
const maxLayers = 10_000

// content is what the dictionaries of a file tell about it.
type content struct {
	active   bool
	suspects []int        // objects that are active if they are no name list
	lists    map[int]bool // the name lists that are objects of their own

	hidden bool
	root   value
	layers map[int]value // the objects between the catalog and the state of the layers
}

// readContent reads a file that PDFium saved.
func readContent(file io.Reader) (*content, error) {
	c := &content{lists: map[int]bool{}, layers: map[int]value{}}
	return c, objectReader{in: bufio.NewReader(file), entry: c.entry, object: c.object}.read()
}

func (c *content) entry(d *value, key string, v value) {
	list := slices.Contains(nameLists, key)
	if list && v.kind == reference {
		c.lists[v.number] = true
	}
	c.active = c.active || v.active && !list
	c.hidden = c.hidden || hiddenMembership(v)

	if slices.Contains(activeKeys, key) || (key == "S" || key == "Type") && slices.Contains(activeTypes, v.name) {
		d.active = true
	}
	if slices.Contains(keptKeys, key) {
		if d.entries == nil {
			d.entries = map[string]value{}
		}
		d.entries[key] = v
	}
}

func (c *content) object(id int, v value, stream bool) {
	switch {
	case stream && (v.active || v.has("F")), v.kind == array && v.active: // /F: the data is in another file
		c.active = true
	case v.active:
		c.suspects = append(c.suspects, id)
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

func (c *content) isActive() bool {
	return c.active || slices.ContainsFunc(c.suspects, func(id int) bool { return !c.lists[id] })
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
