package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/justintout/kerf/internal/config"
	"github.com/ncruces/zenity"
)

// OpenFiles opens the OS-native multi-file picker filtered for Markdown files.
// Returns (nil, nil) if the user cancels the dialog.
func OpenFiles(defaultDir string) ([]string, error) {
	opts := []zenity.Option{
		zenity.Title("Open Markdown File(s)"),
		zenity.FileFilters{
			{
				Name:     "Markdown files",
				Patterns: []string{"*.md", "*.markdown", "*.mdown", "*.mkd", "*.mdx"},
				CaseFold: true,
			},
			{
				Name:     "All files",
				Patterns: []string{"*"},
			},
		},
	}
	if defaultDir != "" {
		opts = append(opts, zenity.Filename(filepath.Clean(defaultDir)+string(os.PathSeparator)))
	}
	paths, err := zenity.SelectFileMultiple(opts...)
	if err != nil {
		if errors.Is(err, zenity.ErrCanceled) {
			return nil, nil
		}
		return nil, err
	}
	return paths, nil
}

// OpenFolder opens the OS-native directory picker.
// Returns ("", nil) if the user cancels the dialog.
func OpenFolder(defaultDir string) (string, error) {
	opts := []zenity.Option{
		zenity.Title("Open Markdown Folder"),
		zenity.Directory(),
	}
	if defaultDir != "" {
		opts = append(opts, zenity.Filename(filepath.Clean(defaultDir)+string(os.PathSeparator)))
	}
	dir, err := zenity.SelectFile(opts...)
	if err != nil {
		if errors.Is(err, zenity.ErrCanceled) {
			return "", nil
		}
		return "", err
	}
	return dir, nil
}

// SaveFile opens the OS-native save file dialog filtered for Markdown files.
// Returns ("", nil) if the user cancels the dialog.
func SaveFile(defaultDir, defaultName string) (string, error) {
	opts := []zenity.Option{
		zenity.Title("Save Markdown File"),
		zenity.ConfirmOverwrite(),
		zenity.FileFilters{
			{
				Name:     "Markdown files",
				Patterns: []string{"*.md", "*.markdown", "*.mdown", "*.mkd", "*.mdx"},
				CaseFold: true,
			},
			{
				Name:     "All files",
				Patterns: []string{"*"},
			},
		},
	}
	if defaultDir != "" || defaultName != "" {
		target := defaultName
		if defaultDir != "" {
			if defaultName != "" {
				target = filepath.Join(filepath.Clean(defaultDir), defaultName)
			} else {
				target = filepath.Clean(defaultDir) + string(os.PathSeparator)
			}
		}
		opts = append(opts, zenity.Filename(target))
	}
	path, err := zenity.SelectFileSave(opts...)
	if err != nil {
		if errors.Is(err, zenity.ErrCanceled) {
			return "", nil
		}
		return "", err
	}
	return path, nil
}

// EnsureConfigFile guarantees that config.toml exists on disk, creating it with
// documented defaults if missing, and returns its absolute path.
func EnsureConfigFile(path string) (string, error) {
	if path == "" {
		path = config.DefaultPath()
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if _, err := os.Stat(abs); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return abs, err
		}
		if err := os.WriteFile(abs, []byte(config.Default().MarshalTOML()), 0o644); err != nil {
			return abs, err
		}
	}
	return abs, nil
}

// OpenInSystem opens a local file or URL in the OS default editor/handler asynchronously.
func OpenInSystem(target string) {
	if target == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	go func() {
		_ = cmd.Start()
	}()
}
