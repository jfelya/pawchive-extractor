// Package imageproc resizes and converts downloaded images to WebP.
//
// Resizing is done in Go with Lanczos; encoding is delegated to the official
// cwebp binary so the knobs match XnConvert (quality, method, filter strength,
// sharpness, sharp YUV).
package imageproc

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"

	"pawchive-extractor/internal/winproc"
)

// The official libwebp 1.5.0 x64 encoder is embedded so the app stays a single
// portable file. It is written to the user cache on first use.
//
//go:embed bin/cwebp.exe
var embeddedEncoder []byte

// embeddedSHA pins the exact binary that ships with the app.
const embeddedSHA = "6fcb809892083ce6558878082c0b5a927442654dac963b0d02268f6e99986787"

var (
	extractOnce sync.Once
	extracted   string
)

// ErrNoEncoder is returned when cwebp cannot be found.
var ErrNoEncoder = errors.New("imageproc: cwebp.exe not found (place it next to the app or in PATH)")

// Options mirrors the XnConvert "WebP" dialog.
type Options struct {
	MaxSide        int   // longest side limit; 0 disables shrinking
	Quality        int   // 0-100
	TargetBytes    int64 // when > 0, cwebp hits this size instead of Quality
	Method         int   // 0-6
	FilterStrength int   // 0-100
	Sharpness      int   // 0-7
	SharpYUV       bool  // -sharp_yuv
	StripMetadata  bool  // -metadata none
	Upscale        bool  // allow enlarging previews
	UpscaleTo      int   // target longest side when upscaling
}

// DefaultOptions are the values agreed for this project.
func DefaultOptions() Options {
	return Options{
		MaxSide:        1920,
		Quality:        85,
		Method:         6,
		FilterStrength: 20,
		Sharpness:      0,
		SharpYUV:       true,
		StripMetadata:  true,
		Upscale:        false,
		UpscaleTo:      1280,
	}
}

// Result describes the produced file.
type Result struct {
	Width  int
	Height int
	Bytes  int64
	Output string
}

// ComputeSize returns the target size for a longest-side limit.
func ComputeSize(w, h, maxSide int) (int, int) {
	longest := w
	if h > longest {
		longest = h
	}
	if maxSide <= 0 || longest <= maxSide || longest == 0 {
		return w, h
	}
	ratio := float64(maxSide) / float64(longest)
	return maxInt(1, int(math.Round(float64(w)*ratio))), maxInt(1, int(math.Round(float64(h)*ratio)))
}

// ComputeUpscale returns the target size when enlarging to a longest side.
func ComputeUpscale(w, h, to int) (int, int) {
	longest := w
	if h > longest {
		longest = h
	}
	if to <= longest || longest == 0 {
		return w, h
	}
	ratio := float64(to) / float64(longest)
	return maxInt(1, int(math.Round(float64(w)*ratio))), maxInt(1, int(math.Round(float64(h)*ratio)))
}

// FindCWebP locates the encoder: env override, app folder, embedded copy, PATH.
func FindCWebP() string {
	if p := os.Getenv("PAWCHIVE_CWEBP"); p != "" && fileExists(p) {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "cwebp.exe")
		if fileExists(p) {
			return p
		}
	}
	if p := ensureEmbedded(); p != "" {
		return p
	}
	if p, err := exec.LookPath("cwebp"); err == nil {
		return p
	}
	return ""
}

// ensureEmbedded writes the embedded encoder to the user cache once and
// verifies its SHA-256 before trusting it.
func ensureEmbedded() string {
	extractOnce.Do(func() {
		if len(embeddedEncoder) == 0 {
			return
		}
		dir, err := os.UserCacheDir()
		if err != nil {
			return
		}
		dir = filepath.Join(dir, "PawchiveExtractor")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
		p := filepath.Join(dir, "cwebp.exe")
		if fileExists(p) && sha256Hex(p) == embeddedSHA {
			extracted = p
			return
		}
		tmp := fmt.Sprintf("%s.%d.tmp", p, os.Getpid())
		if err := os.WriteFile(tmp, embeddedEncoder, 0o755); err != nil {
			return
		}
		if err := os.Rename(tmp, p); err != nil {
			os.Remove(tmp)
			return
		}
		extracted = p
	})
	return extracted
}

// EncoderSHA reports the SHA-256 of the encoder that will be used.
func EncoderSHA() string {
	p := FindCWebP()
	if p == "" {
		return ""
	}
	return sha256Hex(p)
}

// EmbeddedSHA returns the pinned hash of the bundled encoder.
func EmbeddedSHA() string { return embeddedSHA }

func sha256Hex(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Process converts src to WebP at dst, resizing as configured.
func Process(src, dst string, o Options) (Result, error) {
	cwebp := FindCWebP()
	if cwebp == "" {
		return Result{}, ErrNoEncoder
	}
	img, err := imaging.Open(src, imaging.AutoOrientation(true))
	if err != nil {
		return Result{}, fmt.Errorf("imageproc: decode %s: %w", src, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	if o.Upscale && o.UpscaleTo > 0 {
		nw, nh := ComputeUpscale(w, h, o.UpscaleTo)
		if nw != w || nh != h {
			img = imaging.Resize(img, nw, nh, imaging.Lanczos)
			img = imaging.Sharpen(img, 0.6)
			w, h = nw, nh
		}
	}
	nw, nh := ComputeSize(w, h, o.MaxSide)
	if nw != w || nh != h {
		img = imaging.Resize(img, nw, nh, imaging.Lanczos)
		w, h = nw, nh
	}

	tmp := dst + ".src.png"
	if err := imaging.Save(img, tmp); err != nil {
		return Result{}, err
	}
	defer os.Remove(tmp)

	args := []string{
		"-m", strconv.Itoa(o.Method),
		"-f", strconv.Itoa(o.FilterStrength),
		"-sharpness", strconv.Itoa(o.Sharpness),
		"-o", dst,
	}
	if o.TargetBytes > 0 {
		args = append(args, "-size", strconv.FormatInt(o.TargetBytes, 10))
	} else {
		args = append(args, "-q", strconv.Itoa(o.Quality))
	}
	if o.SharpYUV {
		args = append(args, "-sharp_yuv")
	}
	if o.StripMetadata {
		args = append(args, "-metadata", "none")
	}
	args = append(args, tmp)

	cmd := exec.Command(cwebp, args...)
	winproc.Hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return Result{}, fmt.Errorf("imageproc: cwebp: %v: %s", err, string(out))
	}
	st, err := os.Stat(dst)
	if err != nil {
		return Result{}, err
	}
	return Result{Width: w, Height: h, Bytes: st.Size(), Output: dst}, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
