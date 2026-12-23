//go:build ignore

// Repeatable performance benchmark and budget gate for kerf.
// Run via `make perf` (full desktop + headless budgets) or `make perf-headless` (CI-safe).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/text"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/mermaid"
)

type result struct {
	name   string
	value  float64
	min    float64
	max    float64
	unit   string
	budget float64
}

func (r result) passed() bool {
	return r.value <= r.budget
}

func main() {
	headless := flag.Bool("headless", false, "run only headless budgets (no GUI window or display server)")
	binFlag := flag.String("bin", "", "existing kerf binary to benchmark (builds a stripped binary if omitted)")
	runs := flag.Int("runs", 5, "timed runs per GUI cold-start check")
	flag.Parse()

	readme, err := os.ReadFile("README.md")
	if err != nil {
		fatal("read README.md: %v", err)
	}
	// Normalize corpus sizes so prose edits to README.md do not skew fixed budgets.
	smallBytes := sizeCorpus(readme, 9*1024)
	bigBytes := sizeCorpus(readme, 560*1024)

	var results []result

	// 1. Headless micro-budgets (run everywhere, including CI).
	results = append(results, benchAvg("Parse small doc (~9 KB)", 200, 2.0, func() {
		_ = doc.ParseBytes("small", "README.md", "README.md", smallBytes)
	}))
	results = append(results, benchAvg("Parse large doc (~560 KB)", 10, 50.0, func() {
		_ = doc.ParseBytes("big", "big.md", "big.md", bigBytes)
	}))

	flowSrc := "flowchart LR\n  MD[Markdown] --> IR[Source IR]\n  IR --> GPU[Gio GPU]\n  GPU --> Fast(Frame 1)\n  IR --> Rev{--review?}\n  Rev -->|JSON| Bot[Agent]"
	results = append(results, benchAvg("Mermaid flowchart layout", 500, 0.5, func() {
		d, err := mermaid.Parse(flowSrc)
		if err != nil {
			fatal("mermaid parse: %v", err)
		}
		_ = mermaid.ComputeLayout(d)
	}))

	// Embedded Go fonts must skip the OS font-directory scan (~240ms on macOS).
	t0 := time.Now()
	_ = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	fontMs := msSince(t0)
	results = append(results, result{
		name:   "Embedded font shaper",
		value:  fontMs,
		min:    fontMs,
		max:    fontMs,
		unit:   "ms",
		budget: 40.0,
	})

	if !*headless {
		tmpDir, err := os.MkdirTemp("", "kerf-perf-*")
		if err != nil {
			fatal("temp dir: %v", err)
		}
		defer os.RemoveAll(tmpDir)

		binPath := *binFlag
		if binPath == "" {
			binPath = filepath.Join(tmpDir, "kerf")
			if runtime.GOOS == "windows" {
				binPath += ".exe"
			}
			build := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", binPath, "./cmd/kerf")
			build.Stderr = os.Stderr
			if err := build.Run(); err != nil {
				fatal("build kerf: %v", err)
			}
		}

		info, err := os.Stat(binPath)
		if err != nil {
			fatal("stat %s: %v", binPath, err)
		}
		sizeMB := float64(info.Size()) / (1024 * 1024)
		results = append(results, result{
			name:   "Release binary size",
			value:  sizeMB,
			min:    sizeMB,
			max:    sizeMB,
			unit:   "MB",
			budget: 20.0,
		})

		bigPath := filepath.Join(tmpDir, "big.md")
		if err := os.WriteFile(bigPath, bigBytes, 0o600); err != nil {
			fatal("write big.md: %v", err)
		}

		// Cold start to GPU Frame 1 (1 warmup to prime OS binary cache, then N timed runs).
		results = append(results, benchColdStart("Cold start Frame 1 (README)", binPath, "README.md", *runs, 150.0))
		results = append(results, benchColdStart("Cold start Frame 1 (~560 KB)", binPath, bigPath, *runs, 180.0))

		// Warm --reuse CLI round-trip against an isolated background instance.
		results = append(results, benchReuse(binPath, tmpDir, 10, 20.0))
	}

	printReport(results)
}

func benchAvg(name string, iters int, budgetMs float64, fn func()) result {
	// One warmup call before timing.
	fn()
	samples := make([]float64, iters)
	for i := 0; i < iters; i++ {
		t0 := time.Now()
		fn()
		samples[i] = msSince(t0)
	}
	sort.Float64s(samples)
	return result{
		name:   name,
		value:  median(samples),
		min:    samples[0],
		max:    samples[len(samples)-1],
		unit:   "ms",
		budget: budgetMs,
	}
}

func benchColdStart(name, binPath, mdPath string, runs int, budgetMs float64) result {
	runOnce := func() float64 {
		cmd := exec.Command(binPath, mdPath)
		cmd.Env = append(os.Environ(), "KERF_BENCH_FRAME1=1")
		t0 := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			fatal("%s failed: %v\n%s", name, err, string(out))
		}
		return msSince(t0)
	}

	// Warm OS page/code-signature cache once before measuring steady-state cold starts.
	_ = runOnce()

	samples := make([]float64, runs)
	for i := 0; i < runs; i++ {
		samples[i] = runOnce()
	}
	sort.Float64s(samples)
	return result{
		name:   name,
		value:  median(samples),
		min:    samples[0],
		max:    samples[len(samples)-1],
		unit:   "ms",
		budget: budgetMs,
	}
}

func benchReuse(binPath, tmpDir string, runs int, budgetMs float64) result {
	ipcAddr := filepath.Join(tmpDir, "bench.sock")
	if runtime.GOOS == "windows" {
		ipcAddr = filepath.Join(tmpDir, "bench.ipc")
	}

	host := exec.Command(binPath, "README.md", "--ipc-addr="+ipcAddr)
	if err := host.Start(); err != nil {
		fatal("start host kerf: %v", err)
	}
	defer func() {
		_ = host.Process.Kill()
		_ = host.Wait()
	}()

	// Wait for the host IPC listener to come up.
	ready := false
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(ipcAddr); err == nil {
			probe := exec.Command(binPath, "README.md", "--reuse", "--ipc-addr="+ipcAddr)
			if probe.Run() == nil {
				ready = true
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !ready {
		fatal("host kerf did not open IPC listener at %s", ipcAddr)
	}

	samples := make([]float64, runs)
	for i := 0; i < runs; i++ {
		target := "docs/RELEASING.md"
		if i%2 == 1 {
			target = "README.md"
		}
		cmd := exec.Command(binPath, target, "--reuse", "--ipc-addr="+ipcAddr)
		t0 := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			fatal("--reuse failed: %v\n%s", err, string(out))
		}
		samples[i] = msSince(t0)
	}
	sort.Float64s(samples)
	return result{
		name:   "Warm --reuse CLI round-trip",
		value:  median(samples),
		min:    samples[0],
		max:    samples[len(samples)-1],
		unit:   "ms",
		budget: budgetMs,
	}
}

func printReport(results []result) {
	fmt.Printf("%-30s %10s %18s %11s %6s\n", "Metric", "Median", "Min - Max", "Budget", "Result")
	fmt.Println(strings.Repeat("-", 80))
	failed := 0
	for _, r := range results {
		status := "PASS"
		if !r.passed() {
			status = "FAIL"
			failed++
		}
		valStr := formatVal(r.value, r.unit)
		rangeStr := fmt.Sprintf("%s - %s", formatVal(r.min, r.unit), formatVal(r.max, r.unit))
		if r.min == r.max {
			rangeStr = "-"
		}
		budgetStr := "<= " + formatVal(r.budget, r.unit)
		fmt.Printf("%-30s %10s %18s %11s %6s\n", r.name, valStr, rangeStr, budgetStr, status)
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "\n%d performance budget(s) exceeded.\n", failed)
		os.Exit(1)
	}
}

func formatVal(v float64, unit string) string {
	switch {
	case v < 1:
		return fmt.Sprintf("%.3f %s", v, unit)
	case v < 10:
		return fmt.Sprintf("%.2f %s", v, unit)
	default:
		return fmt.Sprintf("%.1f %s", v, unit)
	}
}

func median(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Nanoseconds()) / 1e6
}

func sizeCorpus(seed []byte, targetBytes int) []byte {
	if len(seed) == 0 {
		fatal("benchmark seed corpus is empty")
	}
	var b strings.Builder
	b.Grow(targetBytes + len(seed) + 2)
	for b.Len() < targetBytes {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.Write(seed)
	}
	s := b.String()
	if len(s) > targetBytes {
		if cut := strings.LastIndexByte(s[:targetBytes], '\n'); cut > 0 {
			s = s[:cut+1]
		} else {
			s = s[:targetBytes]
		}
	}
	return []byte(s)
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "perf: "+format+"\n", args...)
	os.Exit(1)
}
