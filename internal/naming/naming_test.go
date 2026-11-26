package naming

import (
	"strings"
	"testing"
)

func TestRomanize(t *testing.T) {
	cases := map[string]string{
		"ありがとう":     "arigatou",
		"がっこう":      "gakkou",
		"チャレンジ":     "charenji",
		"きょう":       "kyou",
		"コーヒー":      "koohii",
		"ふたなり人妻":    "futanari人妻",
		"10 Meters": "10 Meters",
	}
	for in, want := range cases {
		if got := Romanize(in); got != want {
			t.Errorf("Romanize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		`a/b:c*?"<>|`:       "a b c",
		"  spaces   here  ": "spaces here",
		"trailing...":       "trailing",
		"CON":               "_CON",
	}
	for in, want := range cases {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPostFolder(t *testing.T) {
	got := PostFolder("2025-11-24T21:42:07", "10 Meters Tall — Pages 266 - 269", "173116567")
	want := "2025-11-24 - 10 Meters Tall — Pages 266 - 269 [173116567]"
	if got != want {
		t.Fatalf("PostFolder = %q, want %q", got, want)
	}
	if got := PostFolder("", "", "42"); got != "post [42]" {
		t.Fatalf("fallback folder = %q", got)
	}
}

func TestFileName(t *testing.T) {
	if got := FileName(1, "Page 266.png"); got != "01 - Page 266.png" {
		t.Fatalf("FileName = %q", got)
	}
	if got := FileName(12, "ふたなり.jpg"); got != "12 - futanari.jpg" {
		t.Fatalf("FileName romaji = %q", got)
	}
}

func TestUnique(t *testing.T) {
	used := map[string]bool{}
	a := Unique("01 - a.png", used)
	b := Unique("01 - a.png", used)
	if a == b {
		t.Fatalf("expected unique names, got %q twice", a)
	}
	if !strings.Contains(b, "(2)") {
		t.Fatalf("expected counter suffix, got %q", b)
	}
}
