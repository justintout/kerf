package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justintout/kerf/internal/config"
)

func TestParseAndApply(t *testing.T) {
	var errBuf bytes.Buffer
	opts, err := Parse([]string{
		"--mode=split",
		"--chrome=minimal",
		"--theme=tokyo-night",
		"--anchor=#api",
		"--line=42",
		"--width=900",
		"--height=650",
		"--reuse",
		"--topmost",
		"--no-watch",
		"--follow",
		"--review",
		"--review-out=/tmp/review.json",
		"--quit-on-esc",
		"README.md",
		"./docs",
	}, &errBuf)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(opts.Inputs) != 2 || opts.Inputs[0] != "README.md" || opts.Inputs[1] != "./docs" {
		t.Fatalf("unexpected inputs: %+v", opts.Inputs)
	}

	cfg := config.Default()
	opts.ApplyToConfig(&cfg)

	if cfg.Layout.DefaultMode != config.ModeSplit {
		t.Fatalf("expected split mode, got %v", cfg.Layout.DefaultMode)
	}
	if cfg.Layout.Chrome != config.ChromeMinimal {
		t.Fatalf("expected minimal chrome, got %v", cfg.Layout.Chrome)
	}
	if cfg.Theme != "tokyo-night" {
		t.Fatalf("expected tokyo-night theme, got %q", cfg.Theme)
	}
	if cfg.Behavior.Watch {
		t.Fatalf("expected --no-watch to disable watch")
	}
	if !opts.Follow.Set || !opts.Follow.Val || !opts.Review || opts.ReviewOut != "/tmp/review.json" {
		t.Fatalf("expected follow/review flags parsed: %+v", opts)
	}
	if !cfg.Behavior.ReuseWindow || !cfg.Window.TopMost || !cfg.Behavior.QuitOnEsc {
		t.Fatalf("expected boolean flags applied: %+v %+v", cfg.Behavior, cfg.Window)
	}
	if cfg.Window.Width != 900 || cfg.Window.Height != 650 {
		t.Fatalf("unexpected window size: %+v", cfg.Window)
	}
}

func TestHelpJSONSchema(t *testing.T) {
	var buf bytes.Buffer
	if err := PrintHelpJSON(&buf); err != nil {
		t.Fatalf("PrintHelpJSON failed: %v", err)
	}
	var schema Schema
	if err := json.Unmarshal(buf.Bytes(), &schema); err != nil {
		t.Fatalf("invalid JSON from --help-json: %v", err)
	}
	if schema.Name != "kerf" || len(schema.Flags) < 10 || len(schema.Examples) < 3 {
		t.Fatalf("incomplete schema: %+v", schema)
	}
}

func TestInvalidEnumRejected(t *testing.T) {
	var errBuf bytes.Buffer
	if _, err := Parse([]string{"--mode=invalid"}, &errBuf); err == nil {
		t.Fatal("expected error for invalid --mode")
	}
	if _, err := Parse([]string{"--chrome=nope"}, &errBuf); err == nil {
		t.Fatal("expected error for invalid --chrome")
	}
}

func TestInterspersedFlagsAfterPositional(t *testing.T) {
	var errBuf bytes.Buffer
	opts, err := Parse([]string{
		"docs/sample.md",
		"--review",
		"--review-out", "dist/review.json",
		"--mode=split",
		"--follow",
		"README.md",
	}, &errBuf)
	if err != nil {
		t.Fatalf("interspersed Parse failed: %v", err)
	}
	if len(opts.Inputs) != 2 || opts.Inputs[0] != "docs/sample.md" || opts.Inputs[1] != "README.md" {
		t.Fatalf("unexpected inputs: %+v", opts.Inputs)
	}
	if !opts.Review || opts.ReviewOut != "dist/review.json" || opts.Mode != "split" || !opts.Follow.Val {
		t.Fatalf("interspersed flags not parsed: %+v", opts)
	}
}

func TestSkillCommand(t *testing.T) {
	var errBuf bytes.Buffer
	opts, err := Parse([]string{"skill"}, &errBuf)
	if err != nil {
		t.Fatalf("Parse skill failed: %v", err)
	}
	if !opts.PrintSkill || len(opts.Inputs) != 0 {
		t.Fatalf("expected PrintSkill with no inputs, got %+v", opts)
	}

	fileOpts, err := Parse([]string{"./skill"}, &errBuf)
	if err != nil {
		t.Fatalf("Parse ./skill failed: %v", err)
	}
	if fileOpts.PrintSkill || len(fileOpts.Inputs) != 1 || fileOpts.Inputs[0] != "./skill" {
		t.Fatalf("expected ./skill to be treated as path, got %+v", fileOpts)
	}
}

func TestUpdateCommandAndURLInputs(t *testing.T) {
	var errBuf bytes.Buffer
	opts, err := Parse([]string{"update"}, &errBuf)
	if err != nil {
		t.Fatalf("Parse update failed: %v", err)
	}
	if !opts.RunUpdate || opts.CheckUpdateOnly {
		t.Fatalf("expected RunUpdate=true CheckUpdateOnly=false, got %+v", opts)
	}

	checkOpts, err := Parse([]string{"update", "--check"}, &errBuf)
	if err != nil {
		t.Fatalf("Parse update --check failed: %v", err)
	}
	if !checkOpts.RunUpdate || !checkOpts.CheckUpdateOnly {
		t.Fatalf("expected RunUpdate=true CheckUpdateOnly=true, got %+v", checkOpts)
	}

	fileOpts, err := Parse([]string{"./update"}, &errBuf)
	if err != nil {
		t.Fatalf("Parse ./update failed: %v", err)
	}
	if fileOpts.RunUpdate || len(fileOpts.Inputs) != 1 || fileOpts.Inputs[0] != "./update" {
		t.Fatalf("expected ./update to be treated as path, got %+v", fileOpts)
	}

	urlOpts, err := Parse([]string{"https://example.com/README.md#usage", "--mode=split"}, &errBuf)
	if err != nil {
		t.Fatalf("Parse URL input failed: %v", err)
	}
	if len(urlOpts.Inputs) != 1 || urlOpts.Inputs[0] != "https://example.com/README.md#usage" || urlOpts.Mode != "split" {
		t.Fatalf("unexpected URL parse result: %+v", urlOpts)
	}
}
