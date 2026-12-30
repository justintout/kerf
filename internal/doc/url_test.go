package doc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNormalizeRemoteURL(t *testing.T) {
	tests := []struct {
		raw      string
		wantURL  string
		wantFrag string
		wantErr  bool
	}{
		{
			raw:      "https://example.com/docs/guide.md#install",
			wantURL:  "https://example.com/docs/guide.md",
			wantFrag: "install",
		},
		{
			raw:      "https://github.com/justintout/kerf/blob/main/docs/RELEASING.md#signing",
			wantURL:  "https://raw.githubusercontent.com/justintout/kerf/main/docs/RELEASING.md",
			wantFrag: "signing",
		},
		{
			raw:      "https://gitlab.com/group/proj/-/blob/main/README.md",
			wantURL:  "https://gitlab.com/group/proj/-/raw/main/README.md",
			wantFrag: "",
		},
		{
			raw:     "file:///tmp/README.md",
			wantErr: true,
		},
		{
			raw:     "https://",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		gotURL, gotFrag, err := NormalizeRemoteURL(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("NormalizeRemoteURL(%q) succeeded (%q), want error", tc.raw, gotURL)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeRemoteURL(%q) unexpected error: %v", tc.raw, err)
		}
		if gotURL != tc.wantURL || gotFrag != tc.wantFrag {
			t.Fatalf("NormalizeRemoteURL(%q) = (%q, %q), want (%q, %q)", tc.raw, gotURL, gotFrag, tc.wantURL, tc.wantFrag)
		}
	}
}

func TestFetchURLAndWorkspace(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/docs/spec.md", http.StatusFound)
		case "/docs/spec.md":
			n := hits.Add(1)
			w.Header().Set("Content-Type", "text/markdown")
			if n == 1 {
				_, _ = w.Write([]byte("# Spec v1\n\n## API\n\nHello remote.\n"))
			} else {
				_, _ = w.Write([]byte("# Spec v2\n\nUpdated body.\n"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ws := NewWorkspace()
	if err := ws.OpenInputs([]string{srv.URL + "/redirect#api"}); err != nil {
		t.Fatalf("OpenInputs(URL) failed: %v", err)
	}
	d := ws.ActiveDoc()
	if d == nil {
		t.Fatal("expected active remote document")
	}
	if d.SourceURL != srv.URL+"/docs/spec.md" {
		t.Fatalf("SourceURL = %q, want redirected URL %q", d.SourceURL, srv.URL+"/docs/spec.md")
	}
	if d.Title != "spec.md" || d.Path != "" {
		t.Fatalf("unexpected remote metadata: title=%q path=%q", d.Title, d.Path)
	}
	if !strings.Contains(d.Buffer.String(), "Spec v1") {
		t.Fatalf("unexpected content: %q", d.Buffer.String())
	}

	// Opening the same canonical URL again focuses the existing tab without duplicating.
	if _, frag, err := ws.OpenURL(context.Background(), srv.URL+"/docs/spec.md#api"); err != nil {
		t.Fatalf("OpenURL dedupe failed: %v", err)
	} else if frag != "api" || len(ws.Tabs) != 1 {
		t.Fatalf("expected deduped tab with frag=api, got tabs=%d frag=%q", len(ws.Tabs), frag)
	}

	// ReloadURL re-fetches updated content in place.
	updated, ok, err := ws.ReloadURL(context.Background(), d.SourceURL)
	if err != nil || !ok {
		t.Fatalf("ReloadURL failed: ok=%v err=%v", ok, err)
	}
	if !strings.Contains(updated.Buffer.String(), "Spec v2") || updated.Revision != 1 {
		t.Fatalf("unexpected reloaded doc: rev=%d body=%q", updated.Revision, updated.Buffer.String())
	}

	// Relative links resolve cleanly against SourceURL.
	resolved, frag, err := ResolveRelativeURL(d.SourceURL, "./other.md#notes")
	if err != nil || resolved != srv.URL+"/docs/other.md" || frag != "notes" {
		t.Fatalf("ResolveRelativeURL = (%q, %q, %v)", resolved, frag, err)
	}

	// Non-2xx returns error.
	if _, _, err := FetchURL(context.Background(), srv.URL+"/missing.md"); err == nil {
		t.Fatal("expected error for 404 URL")
	}
}
