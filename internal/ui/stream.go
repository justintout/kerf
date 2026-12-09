package ui

import (
	"bytes"
	"io"
	"time"
)

// startStdinStream reads Markdown incrementally from r on a background goroutine,
// coalescing updates every ~35ms so even high-speed LLM token streams stay responsive
// without delaying Frame 1 startup.
func (a *App) startStdinStream(r io.Reader, title string) {
	if r == nil {
		return
	}
	if title == "" {
		title = "stdin.md"
	}
	a.post(func() {
		a.streaming = true
		a.streamEOF = false
	})

	go func() {
		var buf bytes.Buffer
		chunk := make([]byte, 4096)
		lastFlush := time.Time{}

		flush := func(eof bool) {
			snap := make([]byte, buf.Len())
			copy(snap, buf.Bytes())
			a.post(func() {
				a.ws.OpenVirtual("stdin", title, snap)
				a.rawDocID = ""
				if a.follow {
					a.scrollToBottom()
				}
				if eof {
					a.streaming = false
					a.streamEOF = true
				}
				a.refreshSearch()
			})
			lastFlush = time.Now()
		}

		for {
			n, err := r.Read(chunk)
			if n > 0 {
				buf.Write(chunk[:n])
				if lastFlush.IsZero() || time.Since(lastFlush) >= 35*time.Millisecond {
					flush(false)
				}
			}
			if err != nil {
				flush(true)
				return
			}
		}
	}()
}

func (a *App) scrollToBottom() {
	d := a.ws.ActiveDoc()
	if d == nil || len(d.Blocks) == 0 {
		return
	}
	a.styledList.Position.First = len(d.Blocks) - 1
	a.styledList.Position.Offset = 0
}
