package audit

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// scribble is a picture of a signature: a line on a transparent ground that reaches down to its lower side.
func scribble(t *testing.T, seed int) []byte {
	t.Helper()
	const w, h = 600, 200
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	ink := color.NRGBA{R: 22, G: 10, B: 6, A: 255}
	for step := range 4000 {
		at := float64(step) / 4000
		turn := at * math.Pi * float64(6+seed%5)
		x := 20 + at*540 + 30*math.Sin(turn*2)
		y := h - 6 - (h-20)*math.Abs(math.Sin(turn))*(1-at/2)
		for dx := range 6 {
			for dy := range 6 {
				img.Set(int(x)+dx, int(y)+dy, ink)
			}
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// preview is a document that looks like a real one. All of it is made up.
func preview(t *testing.T, signers int) Input {
	t.Helper()
	in := sample(0)
	at := time.Date(2026, 12, 22, 9, 15, 4, 0, time.UTC)
	event := func(kind, who, ip string) {
		at = at.Add(3 * time.Minute)
		in.Events = append(in.Events, Event{Seq: len(in.Events) + 1, Type: kind, Who: who, IP: ip, At: at})
	}
	names := []string{"Анна Лебедева", "Мира Новак", "Jonas Berger", "Ольга Ким", "Maria Silva"}
	event("document.created", "Лена Орлова", "")
	event("document.sent", "Лена Орлова", "")
	for i := range signers {
		name, ip := names[i%len(names)], fmt.Sprintf("203.0.113.%d", i+1)
		event("signer.invited", name, "")
		sent := at
		event("signer.opened", name, ip)
		opened := at
		event("signer.signed", name, ip)
		in.Signers = append(in.Signers, Signer{
			Name: name, Email: fmt.Sprintf("signer%02d@example.test", i+1), Role: "Контрагент", SentAt: sent, OpenedAt: opened, SignedAt: at,
			IP: ip, Location: "Берлин, Германия", Consent: "Agreed to version 1 of the text, language ru",
			Signature: scribble(t, i), SignatureID: fmt.Sprintf("7F3A-%04d", i+1),
		})
	}
	event("document.completed", in.Signers[signers-1].Name, in.Signers[signers-1].IP) // the last signature completes
	in.Completed = Event{Seq: len(in.Events), Type: "document.completed", At: at, Hash: in.Completed.Hash}
	return in
}

// TestAudit_Preview writes the pages for 1, 5 and 50 signers, for a person to look at. It does nothing unless
// SHEET_PREVIEW_DIR names a directory.
func TestAudit_Preview(t *testing.T) {
	dir := os.Getenv("SHEET_PREVIEW_DIR")
	if dir == "" {
		t.Skip("SHEET_PREVIEW_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, signers := range []int{1, 5, 50} {
		name := filepath.Join(dir, fmt.Sprintf("signers-%02d.pdf", signers))
		if err := os.WriteFile(name, render(t, preview(t, signers)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
