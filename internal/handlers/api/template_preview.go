package api

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/shurco/gosign/pkg/pdf"
)

// generatePagePreview generates a preview image from a PDF page using pdftoppm.
// It renders the first page of the PDF at 150 DPI and saves it as a JPEG image.
// The output image is saved to the specified outputPath.
// Requires pdftoppm utility from poppler-utils package to be installed.
func (h *TemplateHandler) generatePagePreview(pdfPath, outputPath string) error {
	// Check if pdftoppm is available
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return fmt.Errorf("pdftoppm not found: %w (install poppler-utils package)", err)
	}

	// Get page count using digitorus/pdf
	pageResult, err := pdf.ExtractPages(pdf.ExtractPagesInput{PDFPath: pdfPath})
	if err != nil {
		return fmt.Errorf("failed to get page count: %w", err)
	}
	if pageResult.PageCount < 1 {
		return fmt.Errorf("PDF has no pages")
	}

	// Create temporary directory for pdftoppm output
	tmpDir := filepath.Dir(outputPath)
	tmpPrefix := filepath.Join(tmpDir, fmt.Sprintf("preview_%d", time.Now().UnixNano()))

	// Use pdftoppm to convert first page to JPEG at 150 DPI
	// pdftoppm -jpeg -r 150 -f 1 -l 1 -singlefile input.pdf output_prefix
	// With -singlefile and single page, creates output_prefix.jpg (without page number)
	cmd := exec.Command("pdftoppm",
		"-jpeg",     // Output format: JPEG
		"-r", "150", // Resolution: 150 DPI
		"-f", "1", // First page: 1
		"-l", "1", // Last page: 1 (only first page)
		"-singlefile", // Output single file without page number suffix
		pdfPath,       // Input PDF
		tmpPrefix,     // Output prefix (will create tmpPrefix.jpg)
	)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to run pdftoppm: %w (stderr: %s)", err, stderr.String())
	}

	// pdftoppm with -singlefile creates output with .jpg extension (no page number)
	generatedFile := tmpPrefix + ".jpg"

	// Check if file was created
	if _, err := os.Stat(generatedFile); os.IsNotExist(err) {
		// Try alternative naming (some versions might use -1.jpg even with -singlefile)
		altFile := tmpPrefix + "-1.jpg"
		if _, altErr := os.Stat(altFile); altErr == nil {
			generatedFile = altFile
		} else {
			return fmt.Errorf("pdftoppm did not create output file (tried: %s, %s)", generatedFile, altFile)
		}
	}

	// Move/rename to final output path
	if err := os.Rename(generatedFile, outputPath); err != nil {
		// If rename fails (different filesystems), try copy and remove
		data, readErr := os.ReadFile(generatedFile)
		if readErr != nil {
			return fmt.Errorf("failed to read generated file: %w (rename error: %v)", readErr, err)
		}
		if writeErr := os.WriteFile(outputPath, data, 0644); writeErr != nil {
			return fmt.Errorf("failed to write output file: %w (rename error: %v)", writeErr, err)
		}
		os.Remove(generatedFile) // Clean up temp file
	}

	return nil
}

// scaleBilinear scales src from srcRect into dst at dstRect using bilinear interpolation (stdlib only).
func scaleBilinear(dst *image.RGBA, dstRect image.Rectangle, src image.Image, srcRect image.Rectangle) {
	dx, dy := dstRect.Dx(), dstRect.Dy()
	sx0, sy0 := srcRect.Min.X, srcRect.Min.Y
	sw, sh := srcRect.Dx(), srcRect.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	for y := 0; y < dy; y++ {
		for x := 0; x < dx; x++ {
			fx := float64(sx0) + (float64(x)+0.5)/float64(dx)*float64(sw) - 0.5
			fy := float64(sy0) + (float64(y)+0.5)/float64(dy)*float64(sh) - 0.5
			x0 := int(fx)
			y0 := int(fy)
			if x0 < srcRect.Min.X {
				x0 = srcRect.Min.X
			}
			if y0 < srcRect.Min.Y {
				y0 = srcRect.Min.Y
			}
			x1 := x0 + 1
			y1 := y0 + 1
			if x1 >= srcRect.Max.X {
				x1 = srcRect.Max.X - 1
			}
			if y1 >= srcRect.Max.Y {
				y1 = srcRect.Max.Y - 1
			}
			wx := fx - float64(x0)
			wy := fy - float64(y0)
			c00 := toRGBA(src.At(x0, y0))
			c10 := toRGBA(src.At(x1, y0))
			c01 := toRGBA(src.At(x0, y1))
			c11 := toRGBA(src.At(x1, y1))
			r := lerpU8(lerpF(c00.R, c10.R, wx), lerpF(c01.R, c11.R, wx), wy)
			g := lerpU8(lerpF(c00.G, c10.G, wx), lerpF(c01.G, c11.G, wx), wy)
			b := lerpU8(lerpF(c00.B, c10.B, wx), lerpF(c01.B, c11.B, wx), wy)
			a := lerpU8(lerpF(c00.A, c10.A, wx), lerpF(c01.A, c11.A, wx), wy)
			dst.SetRGBA(dstRect.Min.X+x, dstRect.Min.Y+y, color.RGBA{R: r, G: g, B: b, A: a})
		}
	}
}

func toRGBA(c color.Color) struct{ R, G, B, A float64 } {
	r, g, b, a := c.RGBA()
	return struct{ R, G, B, A float64 }{
		R: float64(r >> 8),
		G: float64(g >> 8),
		B: float64(b >> 8),
		A: float64(a >> 8),
	}
}

func lerpF(a, b, t float64) float64 {
	return a*(1-t) + b*t
}

func lerpU8(a, b, t float64) uint8 {
	x := lerpF(a, b, t)
	if x <= 0 {
		return 0
	}
	if x >= 255 {
		return 255
	}
	return uint8(x + 0.5)
}

// createThumbnail creates a small thumbnail version of the image
func createThumbnail(imageData []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(imageData))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	// Calculate thumbnail size (max 200px width, maintain aspect ratio)
	srcBounds := img.Bounds()
	srcWidth := srcBounds.Dx()
	srcHeight := srcBounds.Dy()

	maxWidth := 200
	thumbnailWidth := maxWidth
	thumbnailHeight := (srcHeight * maxWidth) / srcWidth
	if thumbnailHeight > 200 {
		thumbnailHeight = 200
		thumbnailWidth = (srcWidth * 200) / srcHeight
	}

	// Create thumbnail using stdlib bilinear scaling (no golang.org/x/image)
	thumbnail := image.NewRGBA(image.Rect(0, 0, thumbnailWidth, thumbnailHeight))
	scaleBilinear(thumbnail, thumbnail.Bounds(), img, srcBounds)

	// Encode to JPEG
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumbnail, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("failed to encode thumbnail: %w", err)
	}

	return buf.Bytes(), nil
}
