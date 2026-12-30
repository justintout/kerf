package doc

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const maxRemoteDocBytes = 32 << 20 // 32 MiB

// RemoteHTTPClient is used by FetchURL to download remote Markdown files.
var RemoteHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
}

// IsRemoteURL reports whether raw is an HTTP or HTTPS URL with a non-empty host.
func IsRemoteURL(raw string) bool {
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// NormalizeRemoteURL validates an HTTP(S) URL, extracts any #fragment anchor,
// and rewrites known web blob viewer URLs (GitHub, GitLab) to their raw file endpoints.
func NormalizeRemoteURL(raw string) (fetchURL string, fragment string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", fmt.Errorf("empty URL")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", fmt.Errorf("invalid URL %q: %w", s, err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", "", fmt.Errorf("unsupported URL scheme %q (expected http or https)", u.Scheme)
	}
	if u.Host == "" {
		return "", "", fmt.Errorf("URL %q is missing a host", s)
	}

	fragment = u.Fragment
	u.Fragment = ""

	rewriteCodeHostRaw(u)
	return u.String(), fragment, nil
}

func rewriteCodeHostRaw(u *url.URL) {
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com", "www.github.com":
		// https://github.com/{owner}/{repo}/blob/{ref}/{path...}
		parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		if len(parts) >= 5 && parts[2] == "blob" {
			u.Host = "raw.githubusercontent.com"
			u.Path = "/" + parts[0] + "/" + parts[1] + "/" + strings.Join(parts[3:], "/")
			q := u.Query()
			q.Del("plain")
			u.RawQuery = q.Encode()
		}
	case "gitlab.com", "www.gitlab.com":
		// https://gitlab.com/{group}/{project}/-/blob/{ref}/{path...}
		if idx := strings.Index(u.Path, "/-/blob/"); idx >= 0 {
			u.Path = u.Path[:idx] + "/-/raw/" + u.Path[idx+len("/-/blob/"):]
		}
	}
}

// TitleFromURL derives a concise tab title from a remote URL.
func TitleFromURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return rawURL
	}
	p := strings.TrimRight(u.Path, "/")
	if p != "" {
		base := path.Base(p)
		if unesc, err := url.PathUnescape(base); err == nil && unesc != "" {
			base = unesc
		}
		if base != "" && base != "." && base != "/" {
			return base
		}
	}
	if u.Host != "" {
		return u.Host
	}
	return rawURL
}

// ResolveRelativeURL resolves a relative or absolute reference against baseURL.
// It returns the resolved URL without fragment and the fragment separately.
func ResolveRelativeURL(baseURL, target string) (resolved string, fragment string, err error) {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", "", err
	}
	ref, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return "", "", err
	}
	out := base.ResolveReference(ref)
	fragment = out.Fragment
	out.Fragment = ""
	return out.String(), fragment, nil
}

// IsMarkdownURL reports whether a URL path has a markdown file extension.
func IsMarkdownURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return IsMarkdownExt(u.Path)
}

// FetchURL downloads a remote Markdown document over HTTP(S) and parses it into a Document.
// It returns the parsed Document and any #fragment anchor from the requested URL.
func FetchURL(ctx context.Context, rawURL string) (*Document, string, error) {
	fetchURL, fragment, err := NormalizeRemoteURL(rawURL)
	if err != nil {
		return nil, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fetchURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "text/markdown, text/plain;q=0.9, */*;q=0.1")
	req.Header.Set("User-Agent", "kerf")

	resp, err := RemoteHTTPClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %s (%s)", resp.Status, fetchURL)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteDocBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxRemoteDocBytes {
		return nil, "", fmt.Errorf("remote document exceeds %d MB limit", maxRemoteDocBytes>>20)
	}

	finalURL := fetchURL
	if resp.Request != nil && resp.Request.URL != nil {
		u := *resp.Request.URL
		u.Fragment = ""
		finalURL = u.String()
	}

	d := ParseBytes(finalURL, "", TitleFromURL(finalURL), data)
	d.SourceURL = finalURL
	d.BaseDir = ""
	return d, fragment, nil
}
