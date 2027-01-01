// Package engine runs PDFium in a WebAssembly sandbox: no access to the disk of the host, and limits for size,
// time and memory. No other package imports go-pdfium.
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// The errors of a file that cannot be processed. Their text never has content of the file.
var (
	ErrEncrypted    = errors.New("the PDF is encrypted or restricted")
	ErrDamaged      = errors.New("the PDF is damaged")
	ErrTooLarge     = errors.New("the PDF is too large")
	ErrTooManyPages = errors.New("the PDF has too many pages")
	ErrTimeout      = errors.New("the PDF takes too long to process")

	// ErrActiveContent comes from Save: a script, an action or an attached file is in a part that pages need.
	ErrActiveContent = errors.New("the PDF has active content inside its pages")
)

// Config limits what one file may cost.
type Config struct {
	MaxBytes  int64         // size of a file
	MaxPages  int           // pages of a file
	MaxSidePt float64       // longest side of a page in points
	MaxPixels int           // pixels of a rendered page
	Timeout   time.Duration // time of one Do, without the wait for a free instance
	MemoryMB  int           // memory of one instance
	Instances int           // calls of Do that run at the same time

	// MaxObjects is how many objects of pages one Do asks PDFium for, by itself: go-pdfium keeps a handle on the
	// heap of the server for each until Do returns, which MemoryMB does not count.
	MaxObjects int
	// EraseTime is how long after the start of a Do pages are still written anew to remove text. Erase covers
	// the text of the pages that follow, so that a long document does not run out of Timeout.
	EraseTime time.Duration
}

// Defaults are the limits of the server and of the worker. The README lists them.
var Defaults = Config{
	MaxBytes:  50 << 20,
	MaxPages:  600, // a template has 500 at most, the finished file also has the pages of signatures
	MaxSidePt: 14_400,
	MaxPixels: 40_000_000,
	Timeout:   60 * time.Second,
	MemoryMB:  512,
	Instances: 1,

	MaxObjects: 200_000,
	EraseTime:  20 * time.Second,
}

// wasmPagesPerMB: WebAssembly counts memory in pages of 64 KiB.
const wasmPagesPerMB = 16

// compileWorkers: four make the start three times faster, more only cost memory.
const compileWorkers = 4

// Engine holds the compiled PDFium. Every Do gets a new instance with clean memory.
type Engine struct {
	config Config
	pool   pdfium.Pool
	slots  chan struct{} // one for each running Do

	starting sync.Mutex // guards next
	next     memory     // for the instance that starts now
}

// New compiles PDFium, which takes a second or more: one engine per process, made at the start.
// The engine lives until Close, also when ctx ends earlier.
func New(ctx context.Context, c Config) (*Engine, error) {
	e := &Engine{config: c, slots: make(chan struct{}, c.Instances)}
	ctx = context.WithoutCancel(ctx)
	ctx = experimental.WithCompilationWorkers(ctx, min(compileWorkers, runtime.GOMAXPROCS(0)))
	ctx = experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory {
		return e.next
	}))
	pool, err := webassembly.Init(webassembly.Config{
		Context:  ctx,
		MaxTotal: c.Instances,
		FSConfig: wazero.NewFSConfig(), // empty: without it the library mounts the root of the host
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling). // PDFium does not start without exceptions
			WithCloseOnContextDone(true).                                                      // lets Kill end a running call
			WithMemoryLimitPages(uint32(c.MemoryMB * wasmPagesPerMB)),
		Stdout: io.Discard,
		Stderr: io.Discard,
	})
	if err != nil {
		return nil, fmt.Errorf("start PDFium: %w", err)
	}
	e.pool = pool
	debug.FreeOSMemory() // compiling takes some hundred MB
	return e, nil
}

// Do opens data, checks it against the limits and calls fn. It waits for a free instance as long as ctx allows.
// The Doc and every file made from it are gone when Do returns, and the memory of PDFium with them.
// fn must not change data.
func (e *Engine) Do(ctx context.Context, data []byte, fn func(*Doc) error) error {
	// The queue is here and not in the pool: a waiting call of the pool can miss the instance that becomes free.
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil { // select takes any case that is ready
		return err
	}

	memory, err := reserve(e.config.MemoryMB << 20)
	if err != nil {
		return fmt.Errorf("reserve memory for PDFium: %w", err)
	}
	defer memory.release()
	instance, err := e.start(ctx, memory)
	if err != nil {
		return fmt.Errorf("start a PDFium instance: %w", err)
	}
	// Kill also ends a normal call: unlike Close it runs no more code of PDFium, so it cannot hang.
	kill := sync.OnceFunc(func() { _ = instance.Kill() })
	defer kill()

	work, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()
	stop := context.AfterFunc(work, kill)

	one := &session{pdfium: instance, limits: e.config, objects: e.config.MaxObjects, eraseUntil: time.Now().Add(e.config.EraseTime)}
	doc, err := one.open(data)
	if err == nil {
		err = fn(doc)
	}
	if !stop() { // killed: what fn returned is only a consequence
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrTimeout
	}
	return err
}

// start makes an instance that uses the memory. The library has no way to pass it along with the call.
func (e *Engine) start(ctx context.Context, m memory) (pdfium.Pdfium, error) {
	e.starting.Lock()
	defer e.starting.Unlock()
	e.next = m
	return e.pool.GetInstanceWithContext(ctx)
}

// Close waits for the running calls and frees the memory. A later Do returns an error.
func (e *Engine) Close() error {
	for range cap(e.slots) {
		e.slots <- struct{}{}
	}
	defer func() {
		for range cap(e.slots) {
			<-e.slots
		}
	}()
	return e.pool.Close()
}
