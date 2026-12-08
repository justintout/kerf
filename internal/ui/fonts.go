package ui

import (
	"os"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"github.com/justintout/kerf/internal/config"
)

// FontSet holds the Gio text shaper and active typeface names.
// By default it uses embedded Go fonts so cold start NEVER blocks scanning OS font directories.
type FontSet struct {
	Shaper   *text.Shaper
	BodyFace font.Typeface
	MonoFace font.Typeface
}

// NewFontSet initializes embedded fonts instantly and optionally overlays custom
// user fonts configured via body_font / mono_font (family name) or
// body_font_path / mono_font_path (file, directory, or glob, with ~ expansion).
func NewFontSet(typo config.Typography) *FontSet {
	collection := append([]text.FontFace(nil), gofont.Collection()...)
	bodyFace := font.Typeface("Go")
	monoFace := font.Typeface("Go Mono")

	if paths := config.ResolveFontFiles(typo.BodyFontPath, typo.BodyFont); len(paths) > 0 {
		if faces := loadFontFiles(paths, "CustomBody"); len(faces) > 0 {
			collection = append(faces, collection...)
			bodyFace = "CustomBody"
		}
	}
	if paths := config.ResolveFontFiles(typo.MonoFontPath, typo.MonoFont); len(paths) > 0 {
		if faces := loadFontFiles(paths, "CustomMono"); len(faces) > 0 {
			collection = append(faces, collection...)
			monoFace = "CustomMono"
		}
	}

	shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(collection))
	return &FontSet{
		Shaper:   shaper,
		BodyFace: bodyFace,
		MonoFace: monoFace,
	}
}

func loadFontFiles(paths []string, typeface font.Typeface) []text.FontFace {
	var all []text.FontFace
	for _, p := range paths {
		if faces, err := loadFontFile(p, typeface); err == nil && len(faces) > 0 {
			all = append(all, faces...)
		}
	}
	return all
}

func loadFontFile(path string, typeface font.Typeface) ([]text.FontFace, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	faces, err := opentype.ParseCollection(data)
	if err != nil {
		return nil, err
	}
	for i := range faces {
		faces[i].Font.Typeface = typeface
	}
	return faces, nil
}

// Body returns a body font with given weight and style.
func (f *FontSet) Body(w font.Weight, s font.Style) font.Font {
	return font.Font{
		Typeface: f.BodyFace,
		Weight:   w,
		Style:    s,
	}
}

// Mono returns a monospace font with given weight and style.
func (f *FontSet) Mono(w font.Weight, s font.Style) font.Font {
	return font.Font{
		Typeface: f.MonoFace,
		Weight:   w,
		Style:    s,
	}
}
