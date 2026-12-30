package engine

// memory is the memory of one instance, outside of the Go heap and reserved in full at once. Wazero by itself grows
// a memory by copying it into a larger one, and the old copies stay until the garbage collector runs: a file of a few
// KB could take more than twice the limit. In the Go heap one such memory would let the collector wait until the heap
// has twice its size. Pages that PDFium does not touch take no memory.
type memory struct{ reserved []byte }

// Reallocate never moves the memory. Over the limit it returns nil, which PDFium sees as a lack of memory.
func (m memory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.reserved)) {
		return nil
	}
	return m.reserved[:size]
}

// Free does nothing: a call that was killed may still run for a moment. Do releases the memory when fn is done.
func (m memory) Free() {}
