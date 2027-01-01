// Package preview draws pages of PDF files as pictures.
package preview

import (
	"context"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// JPEG draws a page, counted from 0, and returns the picture with its real size. A page that would have too many
// pixels is drawn with a lower dpi.
func JPEG(ctx context.Context, e *engine.Engine, data []byte, page, dpi int) (img []byte, w, h int, err error) {
	err = e.Do(ctx, data, func(d *engine.Doc) error {
		img, w, h, err = d.JPEG(page, dpi)
		return err
	})
	if err != nil {
		return nil, 0, 0, err
	}
	return img, w, h, nil
}
