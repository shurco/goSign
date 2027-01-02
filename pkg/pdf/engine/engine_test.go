package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pdfium_errors "github.com/klippa-app/go-pdfium/errors"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

const instances = 2

// start gives the tests one engine: with the race detector its start takes many seconds. It has the time limit
// of the server: drawing a large page takes a second here and several on a busy machine with the race detector,
// and those tests are about memory.
var start = sync.OnceValues(func() (*engine.Engine, error) {
	c := engine.Defaults
	c.Instances = instances
	return engine.New(context.Background(), c)
})

func testEngine(t *testing.T) *engine.Engine {
	t.Helper()
	e, err := start()
	if err != nil {
		t.Fatalf("start the engine: %v", err)
	}
	return e
}

func letter(content string) testpdf.Page { return testpdf.Page{W: 612, H: 792, Content: content} }

func draw(d *engine.Doc) error {
	_, _, _, err := d.JPEG(0, 72)
	return err
}

// assertAlive checks that the engine still works after a file that it refused.
func assertAlive(t *testing.T, e *engine.Engine) {
	t.Helper()
	if err := e.Do(t.Context(), testpdf.Build(letter(testpdf.Line(72, 700, "ALIVE"))), draw); err != nil {
		t.Errorf("the next call: %v", err)
	}
}

// The file never ends, so this test waits for the whole limit: a short one, on an engine of its own.
func TestEngine_Timeout(t *testing.T) {
	c := engine.Defaults
	c.Timeout = 5 * time.Second
	e, err := engine.New(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	if err := e.Do(t.Context(), endless(), draw); !errors.Is(err, engine.ErrTimeout) {
		t.Errorf("error = %v, want ErrTimeout", err)
	}
	assertAlive(t, e)
}

func TestEngine_Cancel(t *testing.T) {
	e := testEngine(t)
	ctx, cancel := context.WithCancel(t.Context())
	err := e.Do(ctx, endless(), func(d *engine.Doc) error {
		cancel()
		return draw(d)
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if err := e.Do(ctx, endless(), draw); !errors.Is(err, context.Canceled) {
		t.Errorf("a call with a dead context: error = %v, want context.Canceled", err)
	}
	assertAlive(t, e)
}

func TestEngine_Panic(t *testing.T) {
	e := testEngine(t)
	for range instances + 1 { // more than there are, so one that is lost blocks the next call
		func() {
			defer func() {
				if got := recover(); got != "boom" {
					t.Errorf("recovered %v, want the panic of fn", got)
				}
			}()
			_ = e.Do(t.Context(), testpdf.Build(letter("")), func(*engine.Doc) error { panic("boom") })
		}()
	}
	assertAlive(t, e)
}

// PDFium has to answer that the file does not exist. If it could read the disk, it would say that the
// file has a wrong format, because it is not a PDF.
func TestEngine_NoHostFS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.pdf")
	if err := os.WriteFile(path, []byte("a file of the host"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := testEngine(t).Do(t.Context(), testpdf.Build(letter("")), func(d *engine.Doc) error {
		return d.OpenPath(path)
	})
	if !errors.Is(err, pdfium_errors.ErrFile) {
		t.Errorf("error = %v, want %v", err, pdfium_errors.ErrFile)
	}
}

func TestEngine_Bombs(t *testing.T) {
	e := testEngine(t)
	for name, tc := range map[string]struct {
		data []byte
		want []error
	}{
		"huge page":        {testpdf.Build(testpdf.Page{W: 14_401, H: 100}), []error{engine.ErrTooLarge}},
		"100 000 pages":    {testpdf.Build(slices.Repeat([]testpdf.Page{letter("")}, 100_000)...), []error{engine.ErrTooManyPages}},
		"inflation 1:1000": {inflating(t), []error{engine.ErrDamaged, engine.ErrTimeout}},  // no memory, or no time on a slow machine
		"nested XObjects":  {nestedForms(), []error{engine.ErrDamaged, engine.ErrTimeout}}, // the same: PDFium reads every form again
	} {
		t.Run(name, func(t *testing.T) {
			err := e.Do(t.Context(), tc.data, draw)
			if !slices.ContainsFunc(tc.want, func(want error) bool { return errors.Is(err, want) }) {
				t.Errorf("error = %v, want one of %v", err, tc.want)
			}
			assertAlive(t, e)
		})
	}
}

func TestEngine_Refuses(t *testing.T) {
	e := testEngine(t)
	for name, tc := range map[string]struct {
		data []byte
		want error
	}{
		"password":                        {encrypted(t, "secret"), engine.ErrEncrypted},
		"restrictions without a password": {encrypted(t, ""), engine.ErrEncrypted},
		"broken bytes":                    {[]byte("%PDF-1.7 and nothing else"), engine.ErrDamaged},
		"empty input":                     {nil, engine.ErrDamaged},
		"too many bytes":                  {make([]byte, engine.Defaults.MaxBytes+1), engine.ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			called := false
			err := e.Do(t.Context(), tc.data, func(*engine.Doc) error {
				called = true
				return nil
			})
			if !errors.Is(err, tc.want) || called {
				t.Errorf("error = %v, fn called = %t, want %v and no call", err, called, tc.want)
			}
			err = e.Do(t.Context(), testpdf.Build(letter("")), func(d *engine.Doc) error {
				_, err := d.Open(tc.data)
				return err
			})
			if !errors.Is(err, tc.want) {
				t.Errorf("Doc.Open: error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestEngine_Parallel(t *testing.T) {
	e := testEngine(t)
	var running, most atomic.Int32
	var calls sync.WaitGroup
	for i := range 20 {
		width := float64(100 + i)
		calls.Go(func() {
			err := e.Do(t.Context(), testpdf.Build(testpdf.Page{W: width, H: 300}), func(d *engine.Doc) error {
				now := running.Add(1)
				defer running.Add(-1)
				for seen := most.Load(); now > seen && !most.CompareAndSwap(seen, now); seen = most.Load() {
				}
				_, w, h, err := d.JPEG(0, 72)
				if err == nil && (w != int(width) || h != 300) {
					t.Errorf("picture = %d x %d, want %g x 300", w, h, width)
				}
				return err
			})
			if err != nil {
				t.Errorf("call %d: %v", i, err)
			}
		})
	}
	calls.Wait()
	if most.Load() > instances {
		t.Errorf("%d calls at the same time, want at most %d", most.Load(), instances)
	}
}
