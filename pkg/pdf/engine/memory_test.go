package engine

import (
	"testing"
	"unsafe"
)

func TestMemory_Limit(t *testing.T) {
	const size = 1 << 20
	m, err := reserve(size)
	if err != nil {
		t.Fatal(err)
	}
	defer m.release()

	small, full := m.Reallocate(1000), m.Reallocate(size)
	if len(small) != 1000 || len(full) != size || unsafe.SliceData(small) != unsafe.SliceData(full) {
		t.Errorf("%d and %d bytes, want 1000 and %d at the same address", len(small), len(full), size)
	}
	if got := m.Reallocate(size + 1); got != nil {
		t.Errorf("%d bytes over the limit, want nil", len(got))
	}
}
