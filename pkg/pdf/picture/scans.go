package picture

import "bytes"

// maxScans is far more than the ten scans of a progressive JPEG and the one or two of a thumbnail inside it.
const maxScans = 64

// TooManyScans tells that a JPEG has more scans than any encoder writes. image/jpeg has no limit, and every scan
// costs the time of the whole picture, also one of a few bytes: a file of 1 MB can keep a processor busy for
// minutes. Ask before the picture is decoded. It is false for other formats.
func TooManyScans(data []byte) bool {
	// 0xff 0xd8 begins a JPEG and 0xff 0xda a scan. Between the markers a 0xff has a zero behind it.
	return bytes.HasPrefix(data, []byte{0xff, 0xd8}) && bytes.Count(data, []byte{0xff, 0xda}) > maxScans
}
