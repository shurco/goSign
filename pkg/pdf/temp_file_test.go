package pdf

import (
	"strconv"
	"sync"
	"testing"
)

// Two documents are built at the same moment. A shared file would put the pages of one into the other.
func TestTempPDFFile_Unique(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	var (
		wg    sync.WaitGroup
		paths sync.Map
	)
	for i := range 500 {
		wg.Go(func() {
			path, _, err := tempPDFFile([]byte(strconv.Itoa(i)), "test")
			if err != nil {
				t.Errorf("write: %v", err)
				return
			}
			if other, taken := paths.LoadOrStore(path, i); taken {
				t.Errorf("%s is the file of %d and of %v", path, i, other)
			}
		})
	}
	wg.Wait()
}
