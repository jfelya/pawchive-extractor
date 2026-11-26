package imageproc

import (
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/disintegration/imaging"
)

func TestComputeSize(t *testing.T) {
	cases := []struct{ w, h, max, wantW, wantH int }{
		{2048, 2896, 1920, 1358, 1920},
		{800, 600, 1920, 800, 600},
		{4000, 1000, 1920, 1920, 480},
		{100, 100, 0, 100, 100},
	}
	for _, c := range cases {
		gotW, gotH := ComputeSize(c.w, c.h, c.max)
		if gotW != c.wantW || gotH != c.wantH {
			t.Errorf("ComputeSize(%d,%d,%d) = %dx%d, want %dx%d", c.w, c.h, c.max, gotW, gotH, c.wantW, c.wantH)
		}
	}
}

func TestComputeUpscale(t *testing.T) {
	gotW, gotH := ComputeUpscale(660, 800, 1280)
	if gotW != 1056 || gotH != 1280 {
		t.Fatalf("got %dx%d, want 1056x1280", gotW, gotH)
	}
	if w, h := ComputeUpscale(2000, 1500, 1280); w != 2000 || h != 1500 {
		t.Fatalf("must never shrink on upscale: %dx%d", w, h)
	}
}

func TestEmbeddedEncoder(t *testing.T) {
	if len(embeddedEncoder) == 0 {
		t.Fatal("cwebp.exe was not embedded")
	}
	sum := sha256.Sum256(embeddedEncoder)
	if got := hex.EncodeToString(sum[:]); got != embeddedSHA {
		t.Fatalf("embedded encoder hash = %s, want %s", got, embeddedSHA)
	}
	p := FindCWebP()
	if p == "" {
		t.Fatal("FindCWebP returned empty")
	}
	out, err := exec.Command(p, "-version").CombinedOutput()
	if err != nil {
		t.Fatalf("cwebp -version failed: %v", err)
	}
	if !strings.Contains(string(out), "1.5.0") {
		t.Fatalf("unexpected cwebp version: %s", out)
	}
}

func TestProcessResizesAndConverts(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.png")
	img := imaging.New(2400, 1600, color.NRGBA{R: 120, G: 60, B: 200, A: 255})
	if err := imaging.Save(img, src); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out.webp")
	res, err := Process(src, dst, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 1920 || res.Height != 1280 {
		t.Fatalf("resized to %dx%d, want 1920x1280", res.Width, res.Height)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal("output missing")
	}
	if res.Bytes <= 0 {
		t.Fatal("empty output")
	}
}

func TestProcessUpscale(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.png")
	img := imaging.New(660, 800, color.NRGBA{R: 200, G: 100, B: 60, A: 255})
	if err := imaging.Save(img, src); err != nil {
		t.Fatal(err)
	}
	o := DefaultOptions()
	o.Upscale = true
	o.UpscaleTo = 1280
	o.MaxSide = 0
	out := filepath.Join(dir, "out.webp")
	res, err := Process(src, out, o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 1056 || res.Height != 1280 {
		t.Fatalf("got %dx%d, want 1056x1280", res.Width, res.Height)
	}
	if !strings.HasSuffix(res.Output, ".webp") || res.Bytes <= 0 {
		t.Fatalf("bad output: %+v", res)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal("webp missing")
	}
}
