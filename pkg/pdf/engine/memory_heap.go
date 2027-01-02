//go:build !linux && !darwin

package engine

// Firmisto runs on Linux. Elsewhere the garbage collector releases the memory, later than it should.
func reserve(size int) (memory, error) { return memory{make([]byte, size)}, nil }

func (memory) release() {}
