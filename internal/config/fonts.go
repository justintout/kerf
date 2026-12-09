package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const maxResolvedFontFiles = 16

// ResolveFontFiles resolves custom font files from an explicit path/dir/glob
// (with ~ expansion) and/or a font family name (e.g. "Fira Code", "Inter").
//
// When both inputs are empty, ResolveFontFiles returns nil immediately with
// zero filesystem I/O so default cold-start avoids the OS font-scan stall.
func ResolveFontFiles(pathOrGlob, familyName string) []string {
	pathOrGlob = strings.TrimSpace(pathOrGlob)
	familyName = strings.TrimSpace(familyName)
	if pathOrGlob == "" && familyName == "" {
		return nil
	}

	if pathOrGlob != "" {
		if files := resolveFontPathSpec(pathOrGlob); len(files) > 0 {
			return capFontFiles(files)
		}
	}

	if familyName != "" {
		if files := findSystemFontFiles(familyName, systemFontDirs(runtime.GOOS)); len(files) > 0 {
			return capFontFiles(files)
		}
	}

	return nil
}

// ExpandHomePath expands a leading "~/" or "~\" to the current user's home directory.
func ExpandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p[0] != '~' {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if p[1] == '/' || p[1] == '\\' {
		return filepath.Join(home, p[2:])
	}
	return p
}

func resolveFontPathSpec(spec string) []string {
	expanded := ExpandHomePath(spec)

	// 1. Glob pattern (e.g. ~/Fonts/FiraCode-*.ttf)
	if hasGlobMeta(expanded) {
		matches, err := filepath.Glob(expanded)
		if err != nil {
			return nil
		}
		var out []string
		for _, m := range matches {
			if info, err := os.Stat(m); err == nil && !info.IsDir() && isFontExt(m) {
				out = append(out, m)
			}
		}
		sort.Strings(out)
		return out
	}

	info, err := os.Stat(expanded)
	if err != nil {
		return nil
	}

	// 2. Single font file
	if !info.IsDir() {
		if isFontExt(expanded) {
			return []string{expanded}
		}
		return nil
	}

	// 3. Directory of font files (load all weights in the folder)
	entries, err := os.ReadDir(expanded)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if isFontExt(name) {
			out = append(out, filepath.Join(expanded, name))
		}
	}
	sort.Strings(out)
	return out
}

func findSystemFontFiles(familyName string, dirs []string) []string {
	target := normalizeFontToken(familyName)
	if target == "" {
		return nil
	}

	var exact []string
	var broader []string
	seen := make(map[string]struct{})

	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				// Keep directory traversal shallow (at most 3 levels deep).
				rel, relErr := filepath.Rel(dir, path)
				if relErr == nil && rel != "." && strings.Count(rel, string(filepath.Separator)) >= 3 {
					return filepath.SkipDir
				}
				return nil
			}
			if !isFontExt(d.Name()) {
				return nil
			}
			if _, dup := seen[path]; dup {
				return nil
			}
			stem := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			matchKind := matchFontStem(stem, target)
			switch matchKind {
			case fontMatchExact:
				seen[path] = struct{}{}
				exact = append(exact, path)
			case fontMatchBroader:
				seen[path] = struct{}{}
				broader = append(broader, path)
			}
			return nil
		})
	}

	sort.Strings(exact)
	if len(exact) > 0 {
		return exact
	}
	sort.Strings(broader)
	return broader
}

type fontMatchKind int

const (
	fontMatchNone fontMatchKind = iota
	fontMatchBroader
	fontMatchExact
)

// matchFontStem checks whether a font filename stem (e.g. "FiraCode-Regular",
// "FiraCodeVF", "FiraCodeNerdFont-Bold") matches a normalized family token
// (e.g. "firacode"). Exact family + optional style/weight suffix beats broader
// derivative matches like Nerd Font variants.
func matchFontStem(stem, target string) fontMatchKind {
	norm := normalizeFontToken(stem)
	if norm == "" || !strings.HasPrefix(norm, target) {
		return fontMatchNone
	}
	rest := norm[len(target):]
	if rest == "" {
		return fontMatchExact
	}
	// Known weight/style/variable suffixes right after the family name count as exact.
	styleTokens := []string{
		"regular", "bold", "italic", "oblique", "medium", "semibold", "demibold",
		"light", "extralight", "ultralight", "thin", "black", "heavy", "extrabold",
		"book", "roman", "vf", "variable", "variablefont", "wght", "opsz", "ret", "retina",
	}
	rem := rest
	for len(rem) > 0 {
		matched := false
		for _, tok := range styleTokens {
			if strings.HasPrefix(rem, tok) {
				rem = rem[len(tok):]
				matched = true
				break
			}
		}
		if !matched {
			return fontMatchBroader
		}
	}
	return fontMatchExact
}

func normalizeFontToken(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func systemFontDirs(goos string) []string {
	home, _ := os.UserHomeDir()
	switch goos {
	case "windows":
		var dirs []string
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		dirs = append(dirs, filepath.Join(winDir, "Fonts"))
		return dirs
	case "darwin":
		var dirs []string
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
		}
		dirs = append(dirs, "/Library/Fonts", "/System/Library/Fonts", "/System/Library/Fonts/Supplemental")
		return dirs
	default:
		var dirs []string
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			dirs = append(dirs, filepath.Join(xdg, "fonts"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts"))
		}
		dirs = append(dirs, "/usr/local/share/fonts", "/usr/share/fonts")
		return dirs
	}
}

func isFontExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ttf", ".otf", ".ttc":
		return true
	default:
		return false
	}
}

func hasGlobMeta(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

func capFontFiles(files []string) []string {
	if len(files) > maxResolvedFontFiles {
		return files[:maxResolvedFontFiles]
	}
	return files
}
