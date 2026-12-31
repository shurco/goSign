package docform

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidate_SignatureMethod(t *testing.T) {
	form := testForm(placed("f", "r1", TypeSignature))
	for name, tt := range map[string]struct {
		method any
		kept   bool
	}{
		"drawn":   {MethodDrawn, true},
		"typed":   {MethodTyped, true},
		"upload":  {MethodUpload, true},
		"unknown": {"pasted", false},
		"number":  {1.0, false},
	} {
		t.Run(name, func(t *testing.T) {
			own := answers{"f": dataURL("image/png", onePixel(t)), "f" + MethodSuffix: tt.method}
			clean, errs := Validate(form, "r1", own, nil, signedAt)
			require.Empty(t, errs)
			_, kept := clean["f"+MethodSuffix]
			require.Equal(t, tt.kept, kept)
		})
	}

	clean, _ := Validate(testForm(placed("f", "r1", TypeText)), "r1", answers{"f": "x", "f" + MethodSuffix: MethodDrawn}, nil, signedAt)
	require.NotContains(t, clean, "f"+MethodSuffix, "only a signature has a way")
}

func TestAttachment_Answer(t *testing.T) {
	a := Attachment{FileID: "f1", Name: "scan.pdf", SHA256: "ab"}
	got, ok := AttachmentOf(a.Answer())
	require.True(t, ok)
	require.Equal(t, a, got)

	for _, value := range []any{nil, "scan.pdf", answers{}, answers{"file_id": 1.0}} {
		_, ok := AttachmentOf(value)
		require.False(t, ok, "%v", value)
	}
}

func onePixel(t *testing.T) []byte {
	t.Helper()

	var file bytes.Buffer
	require.NoError(t, png.Encode(&file, image.NewGray(image.Rect(0, 0, 1, 1))))
	return file.Bytes()
}
