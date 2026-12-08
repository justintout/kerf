package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveFontFilesEmptyFastPath(t *testing.T) {
	if got := ResolveFontFiles("", ""); got != nil {
		t.Fatalf("expected nil for empty inputs, got %v", got)
	}
}

func TestResolveFontFilesDirectDirAndGlob(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"FiraCode-Regular.ttf",
		"FiraCode-Bold.ttf",
		"Inter-Regular.otf",
		"README.txt",
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Direct single file
	single := filepath.Join(dir, "FiraCode-Regular.ttf")
	if got := ResolveFontFiles(single, ""); len(got) != 1 || got[0] != single {
		t.Fatalf("direct file resolve failed: %v", got)
	}

	// Directory returns all 3 font files (excluding README.txt)
	if got := ResolveFontFiles(dir, ""); len(got) != 3 {
		t.Fatalf("directory resolve expected 3 fonts, got %v", got)
	}

	// Glob returns only matching FiraCode weights
	glob := filepath.Join(dir, "FiraCode-*.ttf")
	if got := ResolveFontFiles(glob, ""); len(got) != 2 {
		t.Fatalf("glob resolve expected 2 FiraCode fonts, got %v", got)
	}
}

func TestFindSystemFontFilesPrefersExactFamily(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"FiraCode-Regular.ttf",
		"FiraCode-Bold.ttf",
		"FiraCodeNerdFont-Regular.ttf",
		"JetBrainsMono-Regular.ttf",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := findSystemFontFiles("Fira Code", []string{dir})
	if len(got) != 2 {
		t.Fatalf("expected 2 exact FiraCode matches (not NerdFont), got %v", got)
	}

	// When only a derivative exists, fall back to broader match
	dir2 := t.TempDir()
	nerd := filepath.Join(dir2, "FiraCodeNerdFont-Regular.ttf")
	if err := os.WriteFile(nerd, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	got2 := findSystemFontFiles("Fira Code", []string{dir2})
	if len(got2) != 1 || got2[0] != nerd {
		t.Fatalf("expected NerdFont fallback, got %v", got2)
	}
}

func TestExpandHomePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home dir")
	}
	got := ExpandHomePath("~/Fonts/FiraCode.ttf")
	want := filepath.Join(home, "Fonts", "FiraCode.ttf")
	if got != want {
		t.Fatalf("ExpandHomePath = %q, want %q", got, want)
	}
}
