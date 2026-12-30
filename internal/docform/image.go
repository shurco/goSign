package docform

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
)

const (
	maxImage = 1 << 20 // bytes of the file
	// A small file can hold a huge picture, which takes 4 to 8 bytes of memory per pixel.
	maxPixels = 16 << 20

	msgImageBroken = "The image cannot be read"
)

type imageCodec struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
}

var imageCodecs = map[string]imageCodec{
	"data:image/png":  {png.DecodeConfig, png.Decode},
	"data:image/jpeg": {jpeg.DecodeConfig, jpeg.Decode},
}

// checkImage returns what is wrong with the data URL of an image, or "".
func checkImage(url string) string {
	kind, data, _ := strings.Cut(url, ";base64,")
	codec, ok := imageCodecs[kind]
	if !ok {
		return "Only PNG and JPEG images are accepted"
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return msgImageBroken
	}
	if len(raw) > maxImage {
		return "The image is larger than 1 MB"
	}
	config, err := codec.config(bytes.NewReader(raw))
	if err != nil {
		return msgImageBroken
	}
	if int64(config.Width)*int64(config.Height) > maxPixels {
		return "The image has too many pixels"
	}
	if _, err := codec.decode(bytes.NewReader(raw)); err != nil {
		return msgImageBroken
	}
	return ""
}
