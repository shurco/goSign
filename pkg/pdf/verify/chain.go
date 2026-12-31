package verify

import (
	"cmp"
	"slices"
)

// chain is what the tables of a file say together, from the last one to the first.
type chain struct {
	revision
	tables  map[int]int               // the ends of the tables, by their begin
	current map[uint32]listedObject   // what the last table says that has the number
	older   []listedObject            // what tables before it say, if that is something else
	hidden  map[uint32]bool           // the numbers that only a second table lists as an object
	objects []listedObject            // that lie in the file on their own, in this order
	members map[uint32][]listedObject // current objects in object streams, by the number of the stream
}

// readChain follows the tables of a file.
//
// A table can name a second one in /XRefStm, for objects that programs before PDF 1.5 do not know (ISO
// 32000-1, 7.5.8.4). All files of Microsoft Office have one. The library does not read it, all programs
// that show files do. So it may only add objects, and none of the others may say something else there.
func readChain(file revision) (*chain, error) {
	c := &chain{
		revision: file, tables: map[int]int{}, current: map[uint32]listedObject{},
		hidden: map[uint32]bool{}, members: map[uint32][]listedObject{},
	}
	for place := int(c.reader.XrefInformation.StartPos); place >= 0; {
		table, err := c.next(place)
		if err != nil || len(c.tables) == 1 && !c.isNewest() {
			return nil, cmp.Or(err, errDoubt)
		}
		place = table.previous
		// In the first table the objects of the second one are free.
		free := func(object listedObject) bool { return object.free }
		listed := slices.DeleteFunc(slices.Clone(table.listed), free)
		if err := c.add(listed, false); err != nil {
			return nil, err
		}
		if table.second > 0 && c.tables[c.startNear(table.second)] == 0 {
			second, err := c.next(table.second)
			if err != nil || second.previous >= 0 || second.second > 0 {
				return nil, cmp.Or(err, errDoubt)
			}
			if err := c.add(second.listed, true); err != nil {
				return nil, err
			}
		}
		if err := c.add(table.listed, false); err != nil {
			return nil, err
		}
	}
	// A table that is a stream lists itself.
	c.objects = slices.DeleteFunc(c.objects, func(object listedObject) bool { return c.tables[object.offset] > 0 })
	slices.SortFunc(c.objects, func(a, b listedObject) int {
		return cmp.Or(cmp.Compare(a.offset, b.offset), cmp.Compare(a.number, b.number))
	})
	c.objects = slices.Compact(c.objects)
	return c, c.checkOrder()
}

// next reads the table at a place where none was read yet.
func (c *chain) next(place int) (table, error) {
	if place >= len(c.data) || len(c.tables) == maxRevisions {
		return table{}, errDoubt
	}
	if err := c.readTable(place); err != nil {
		return table{}, err
	}
	if c.tables[c.table.start] > 0 {
		return table{}, errDoubt // a circle
	}
	c.tables[c.table.start] = c.table.end
	twice := map[uint32]bool{}
	for i := range c.table.listed {
		object := &c.table.listed[i]
		if twice[object.number] || !object.free && (object.generation != 0 || object.offset < 0 || object.offset >= len(c.data)) {
			return table{}, errDoubt
		}
		twice[object.number] = true
		if !object.free && object.stream == 0 {
			object.offset = c.startNear(object.offset)
		}
	}
	return c.table, nil
}

// add puts entries behind those of the tables that were read before.
func (c *chain) add(listed []listedObject, second bool) error {
	for _, object := range listed {
		if !object.free && object.stream == 0 {
			c.objects = append(c.objects, object)
		}
		now, found := c.current[object.number]
		switch {
		case !found:
			c.current[object.number] = object
			if second && !object.free {
				c.hidden[object.number] = true
			}
			if object.stream > 0 {
				c.members[object.stream] = append(c.members[object.stream], object)
			}
		case second || !c.hidden[object.number] || object.free:
			if now != object {
				c.older = append(c.older, object)
			}
		case now == object:
			delete(c.hidden, object.number)
		default:
			return errDoubt // the library finds this one, other programs the one in the second table
		}
	}
	return nil
}

// checkOrder wants every object behind its older versions: a program that searches the file takes the last one.
func (c *chain) checkOrder() error {
	place := func(object listedObject) int {
		if object.stream > 0 {
			return c.current[object.stream].offset
		}
		return object.offset
	}
	for _, object := range c.older {
		if now := c.current[object.number]; !now.free && !object.free && place(now) <= place(object) {
			return errDoubt
		}
	}
	return nil
}
