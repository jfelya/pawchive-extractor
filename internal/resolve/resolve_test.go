package resolve

import (
	"testing"

	"pawchive-extractor/internal/pawchive"
)

func TestCandidatesOrder(t *testing.T) {
	f := pawchive.File{
		Name:    "Page 266.png",
		Path:    "/202/3c/abc.png",
		Server:  "https://n4.pawchive.pw",
		TempURL: "https://t1.pawchive.pw/f/x/y.png?e=1&s=2",
	}
	got := Candidates(f)
	if len(got) != 3 {
		t.Fatalf("want 3 candidates, got %d", len(got))
	}
	if got[0].Source != Full || got[0].URL != "https://n4.pawchive.pw/data/202/3c/abc.png?f=Page+266.png" {
		t.Fatalf("full candidate wrong: %+v", got[0])
	}
	if got[1].Source != Signed {
		t.Fatalf("signed candidate wrong: %+v", got[1])
	}
	if got[2].Source != Preview || got[2].URL != "https://img.pawchive.pw/thumbnail/data/202/3c/abc.png" {
		t.Fatalf("preview candidate wrong: %+v", got[2])
	}
}

func TestCandidatesPreviewOnly(t *testing.T) {
	f := pawchive.File{Path: "/1a/fd/x.jpg", Server: "https://n1.pawchive.pw"}
	got := Candidates(f)
	if len(got) != 2 || got[1].Source != Preview {
		t.Fatalf("unexpected candidates: %+v", got)
	}
}

func TestIsImageIsVideo(t *testing.T) {
	if !IsImage("a.JPG") || IsImage("a.zip") {
		t.Fatal("IsImage failed")
	}
	if !IsVideo("b.mp4") || IsVideo("b.png") {
		t.Fatal("IsVideo failed")
	}
}

func TestCandidatesRejectForeignHost(t *testing.T) {
	f := pawchive.File{
		Name:    "x.png",
		Path:    "/aa/bb/x.png",
		Server:  "https://evil.example.com",
		TempURL: "https://evil.example.com/f/x.png",
	}
	got := Candidates(f)
	if len(got) != 1 || got[0].Source != Preview {
		t.Fatalf("foreign hosts must be dropped, got %+v", got)
	}
}

func TestHashFromPath(t *testing.T) {
	h := "3ba498fc3aff57570aea225c5c8947de13f0ff4178042825a40b420062eda9a1"
	if got := HashFromPath("/13b/a4/" + h + ".jpg"); got != h {
		t.Fatalf("got %q, want %q", got, h)
	}
	if got := HashFromPath("/a/b/short.jpg"); got != "" {
		t.Fatalf("unexpected hash %q", got)
	}
	if got := HashFromPath("/a/b/zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz.jpg"); got != "" {
		t.Fatalf("non-hex accepted: %q", got)
	}
}
