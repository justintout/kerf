package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"gioui.org/app"
	"github.com/justintout/kerf/internal/cli"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/ipc"
	"github.com/justintout/kerf/internal/platform"
	"github.com/justintout/kerf/internal/ui"
	"github.com/justintout/kerf/internal/update"
	"github.com/justintout/kerf/skills"
)

func main() {
	opts, err := cli.Parse(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "kerf: %v\n", err)
		os.Exit(2)
	}

	if opts.ShowHelp {
		cli.PrintHelp(os.Stdout)
		return
	}
	if opts.ShowHelpJSON {
		if err := cli.PrintHelpJSON(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "kerf: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if opts.ShowVersion {
		fmt.Printf("kerf %s\n", cli.Version)
		return
	}
	if opts.PrintDefaultConfig {
		fmt.Print(config.Default().MarshalTOML())
		return
	}
	if opts.PrintSkill {
		fmt.Print(skills.Kerf)
		return
	}
	if opts.RunUpdate {
		if err := runUpdateCLI(opts.CheckUpdateOnly); err != nil {
			fmt.Fprintf(os.Stderr, "kerf update: %v\n", err)
			os.Exit(1)
		}
		return
	}

	go update.CleanupStaleFiles()

	// Normalize WSL/POSIX paths on Windows (no-op on macOS/Linux).
	opts.ConfigPath = platform.NormalizePath(opts.ConfigPath)
	opts.ReviewOut = platform.NormalizePath(opts.ReviewOut)
	opts.IPCAddr = platform.NormalizePath(opts.IPCAddr)

	// Load TOML config (returns defaults immediately if file does not exist).
	cfgPath := opts.ConfigPath
	if cfgPath == "" {
		cfgPath = config.DefaultPath()
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "kerf: config warning (%s): %v\n", cfgPath, err)
	}
	opts.ApplyToConfig(&cfg)

	// Detect stdin input: explicit "-" argument OR piped stdin when no file args given.
	wantStdin := false
	var fileInputs []string
	for _, in := range opts.Inputs {
		if in == "-" {
			wantStdin = true
		} else if doc.IsRemoteURL(in) {
			if opts.Anchor == "" {
				if _, frag, err := doc.NormalizeRemoteURL(in); err == nil && frag != "" {
					opts.Anchor = "#" + frag
				}
			}
			fileInputs = append(fileInputs, in)
		} else {
			fileInputs = append(fileInputs, platform.NormalizePath(in))
		}
	}
	if !wantStdin && len(fileInputs) == 0 && stdinHasPipe() {
		wantStdin = true
	}

	// Fast warm-reuse IPC path (~2ms socket round-trip, ~15ms CLI): disabled in --review mode since review
	// must block and emit a deterministic decision payload on exit.
	if cfg.Behavior.ReuseWindow && !opts.Review {
		var stdinData []byte
		if wantStdin {
			stdinData, err = io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintf(os.Stderr, "kerf: failed reading stdin: %v\n", err)
				os.Exit(1)
			}
		}
		absPaths := make([]string, 0, len(fileInputs))
		for _, p := range fileInputs {
			if doc.IsRemoteURL(p) {
				absPaths = append(absPaths, p)
				continue
			}
			if abs, err := filepath.Abs(p); err == nil {
				absPaths = append(absPaths, abs)
			} else {
				absPaths = append(absPaths, p)
			}
		}
		var watchPtr *bool
		if opts.Watch.Set {
			v := opts.Watch.Val
			watchPtr = &v
		}
		req := ipc.OpenRequest{
			Paths:        absPaths,
			StdinContent: string(stdinData),
			Title:        opts.Title,
			Mode:         opts.Mode,
			Chrome:       opts.Chrome,
			Theme:        opts.Theme,
			Anchor:       opts.Anchor,
			Line:         opts.Line,
			Watch:        watchPtr,
		}
		if sent, err := ipc.Send(opts.IPCAddr, req); err == nil && sent {
			return
		}
		// Fall through if no existing instance responded: reuse already-read stdin data.
		if wantStdin {
			ws := doc.NewWorkspace()
			if len(fileInputs) > 0 {
				if err := ws.OpenInputs(fileInputs); err != nil {
					fmt.Fprintf(os.Stderr, "kerf: %v\n", err)
					os.Exit(1)
				}
			}
			title := opts.Title
			if title == "" {
				title = "stdin.md"
			}
			ws.OpenVirtual("stdin", title, stdinData)
			runWindow(cfg, ws, ui.LaunchOptions{
				ConfigPath:    cfgPath,
				WindowTitle:   opts.Title,
				InitialAnchor: opts.Anchor,
				InitialLine:   opts.Line,
				EnableIPC:     true,
				IPCAddr:       opts.IPCAddr,
				Follow:        opts.Follow.Val,
			}, opts)
			return
		}
	}

	// Populate initial workspace synchronously for local files (<1ms) so Frame 1
	// paints full styled Markdown immediately. Stdin streams incrementally without blocking!
	ws := doc.NewWorkspace()
	if len(fileInputs) > 0 {
		if err := ws.OpenInputs(fileInputs); err != nil {
			fmt.Fprintf(os.Stderr, "kerf: %v\n", err)
			os.Exit(1)
		}
	}

	var stdinReader io.Reader
	stdinTitle := opts.Title
	if stdinTitle == "" {
		stdinTitle = "stdin.md"
	}
	if wantStdin {
		ws.OpenVirtual("stdin", stdinTitle, nil)
		stdinReader = os.Stdin
	}

	follow := opts.Follow.Val
	if wantStdin && !opts.Follow.Set {
		// Default to live-follow when piping an open stream unless explicitly overridden.
		follow = false
	}

	launchOpts := ui.LaunchOptions{
		ConfigPath:    cfgPath,
		WindowTitle:   opts.Title,
		InitialAnchor: opts.Anchor,
		InitialLine:   opts.Line,
		EnableIPC:     !opts.Review,
		IPCAddr:       opts.IPCAddr,
		StdinStream:   stdinReader,
		StdinTitle:    stdinTitle,
		Follow:        follow,
		ReviewMode:    opts.Review,
	}

	runWindow(cfg, ws, launchOpts, opts)
}

func runWindow(cfg config.Config, ws *doc.Workspace, launchOpts ui.LaunchOptions, opts cli.Options) {
	a := ui.NewApp(cfg, ws, launchOpts)
	mgr := ui.NewWindowManager(
		launchOpts.EnableIPC,
		launchOpts.IPCAddr,
		logCrash,
		func(runErr error) {
			if runErr != nil {
				fmt.Fprintf(os.Stderr, "kerf: %v\n", runErr)
				os.Exit(1)
			}
			if opts.Review {
				res := a.ReviewResult()
				if err := res.WriteJSON(opts.ReviewOut); err != nil {
					fmt.Fprintf(os.Stderr, "kerf: review output error: %v\n", err)
					os.Exit(1)
				}
				os.Exit(res.ExitCode())
			}
			os.Exit(0)
		},
	)
	mgr.StartWindow(a)

	// app.Events replaces app.Main() and must run on the main goroutine.
	for ev := range app.Events {
		if ue, ok := ev.(app.URLEvent); ok && ue.URL != nil {
			mgr.OpenURL(ue.URL)
		}
	}
}

func runUpdateCLI(checkOnly bool) error {
	ctx := context.Background()
	client := update.DefaultClient()
	res, err := client.Check(ctx, cli.Version)
	if err != nil {
		return err
	}

	if checkOnly {
		switch {
		case res.IsDev:
			fmt.Printf("kerf %s (latest release: v%s)\n", cli.Version, res.LatestVersion)
			fmt.Printf("Run 'kerf update' to install v%s.\n", res.LatestVersion)
		case res.UpdateAvailable:
			fmt.Printf("Update available: v%s -> v%s\n", res.CurrentVersion, res.LatestVersion)
			if res.Release.HTMLURL != "" {
				fmt.Printf("Release: %s\n", res.Release.HTMLURL)
			}
			fmt.Println("Run 'kerf update' to install.")
		default:
			fmt.Printf("kerf v%s is up to date.\n", res.CurrentVersion)
		}
		return nil
	}

	if !res.UpdateAvailable {
		fmt.Printf("kerf v%s is already up to date.\n", res.CurrentVersion)
		return nil
	}
	if res.Asset == nil {
		return fmt.Errorf("no prebuilt asset for this platform; download manually from %s", res.Release.HTMLURL)
	}

	fmt.Printf("Updating kerf (%s -> v%s) using %s...\n", cli.Version, res.LatestVersion, res.Asset.Name)
	lastStage := ""
	inst, err := client.Install(ctx, res, func(p update.Progress) {
		if p.Stage != lastStage && p.Stage != "" && p.Stage != "done" {
			lastStage = p.Stage
			switch p.Stage {
			case "downloading":
				fmt.Println("Downloading release asset...")
			case "verifying":
				fmt.Println("Verifying SHA-256 checksum...")
			case "installing":
				fmt.Println("Installing update...")
			}
		}
	})
	if err != nil {
		return err
	}
	if inst.Canceled {
		fmt.Println("Update canceled.")
		return nil
	}
	fmt.Printf("Updated kerf to v%s (%s).\n", inst.NewVersion, inst.TargetPath)
	return nil
}

func stdinHasPipe() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) == 0
}

func logCrash(r any, stack []byte) {
	msg := fmt.Sprintf("[%s] kerf panic: %v\n%s\n", time.Now().Format(time.RFC3339), r, stack)
	fmt.Fprint(os.Stderr, msg)
	crashPath := filepath.Join(filepath.Dir(config.DefaultPath()), "crash.log")
	_ = os.MkdirAll(filepath.Dir(crashPath), 0o755)
	if f, err := os.OpenFile(crashPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString(msg)
		_ = f.Close()
	}
}
