// Package engine runs PDFium in a WebAssembly sandbox: no access to the disk of the host, and limits for size,
// time and memory. No other package imports go-pdfium.
package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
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
}

// Defaults are the limits of the server and of the worker. The README lists them.
var Defaults = Config{
	MaxBytes:  50 << 20,
	MaxPages:  500,
	MaxSidePt: 14_400,
	MaxPixels: 40_000_000,
	Timeout:   60 * time.Second,
	MemoryMB:  512,
	Instances: 1,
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
}

// New compiles PDFium, which takes a second or more: one engine per process, made at the start.
// The engine lives until Close, also when ctx ends earlier.
func New(ctx context.Context, c Config) (*Engine, error) {
	workers := min(compileWorkers, runtime.GOMAXPROCS(0))
	pool, err := webassembly.Init(webassembly.Config{
		Context:  experimental.WithCompilationWorkers(context.WithoutCancel(ctx), workers),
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
	return &Engine{config: c, pool: pool, slots: make(chan struct{}, c.Instances)}, nil
}

// Do opens data, checks it against the limits and calls fn. It waits for a free instance as long as ctx allows.
// The Doc and every file made from it are gone when Do returns. fn must not change data.
func (e *Engine) Do(ctx context.Context, data []byte, fn func(*Doc) error) error {
	// The queue is here and not in the pool: a waiting call of the pool can miss the instance that becomes free.
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}

	instance, err := e.pool.GetInstanceWithContext(ctx)
	if err != nil {
		return fmt.Errorf("start a PDFium instance: %w", err)
	}
	// Kill also ends a normal call: unlike Close it runs no more code of PDFium, so it cannot hang.
	kill := sync.OnceFunc(func() { _ = instance.Kill() })
	defer kill()

	work, cancel := context.WithTimeout(ctx, e.config.Timeout)
	defer cancel()
	stop := context.AfterFunc(work, kill)

	doc, err := (&session{pdfium: instance, limits: e.config}).open(data)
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
