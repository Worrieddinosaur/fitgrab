// Package fetcher resolves and decrypts fuckingfast.co links from FitGirl pages,
// PrivateBin v2 pastes, and raw text or HTML snippets.
package fetcher

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

const (
	defaultTimeout   = 25 * time.Second
	defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64)"
	maxBodyBytes     = 16 << 20 // 16 MiB safety cap for HTTP responses
)

var (
	// ErrEmptyInput indicates the caller supplied blank input.
	ErrEmptyInput = errors.New("informe uma URL da FitGirl, URL do paste ou links fuckingfast.co")
	// ErrNoLinks indicates no fuckingfast.co links were found after parsing/decrypting.
	ErrNoLinks = errors.New("nenhum link fuckingfast.co encontrado nessa entrada")

	ffLinkRe   = regexp.MustCompile(`(?i)https?://(?:www\.)?fuckingfast\.co/[^\s"'<>\]]+`)
	pasteURLRe = regexp.MustCompile(`(?i)https?://paste\.fitgirl-repacks\.site/\?[0-9a-f]+#[A-Za-z0-9]+`)
	anchorRe   = regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']+)["'][^>]*>(.*?)</a>`)
	slugClean  = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

// Result holds the resolved fuckingfast.co URLs and suggested output filename.
type Result struct {
	Links      []string
	OutputFile string
}

// Client fetches FitGirl pages and decrypts PrivateBin pastes.
type Client struct {
	HTTPClient *http.Client
	UserAgent  string
}

// NewClient returns a Client configured with sensible timeouts and headers.
func NewClient() *Client {
	return &Client{
		HTTPClient: &http.Client{Timeout: defaultTimeout},
		UserAgent:  defaultUserAgent,
	}
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: defaultTimeout}
}

func (c *Client) userAgent() string {
	if c != nil && c.UserAgent != "" {
		return c.UserAgent
	}
	return defaultUserAgent
}

// ExtractLinks pulls unique fuckingfast.co URLs from HTML, markdown, or plain text.
func ExtractLinks(text string) []string {
	matches := ffLinkRe.FindAllString(html.UnescapeString(text), -1)
	seen := make(map[string]struct{}, len(matches))
	links := make([]string, 0, len(matches))
	for _, m := range matches {
		u := strings.TrimRight(m, ").,;]")
		if _, ok := seen[u]; !ok {
			seen[u] = struct{}{}
			links = append(links, u)
		}
	}
	return links
}

// PartFilename returns the display filename from a fuckingfast.co URL (#filename or path tail).
func PartFilename(ffURL string) string {
	if idx := strings.LastIndexByte(ffURL, '#'); idx >= 0 && idx+1 < len(ffURL) {
		return ffURL[idx+1:]
	}
	trimmed := strings.TrimRight(ffURL, "/")
	if idx := strings.LastIndexByte(trimmed, '/'); idx >= 0 && idx+1 < len(trimmed) {
		return trimmed[idx+1:]
	}
	return ffURL
}

// SuggestOutputFile derives a clean .txt filename from the user's input URL.
func SuggestOutputFile(rawInput string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(rawInput), "\n")
	line := strings.TrimSpace(first)
	u, err := url.Parse(line)
	if err == nil && strings.HasPrefix(strings.ToLower(line), "http") {
		host := strings.ToLower(u.Host)
		switch {
		case strings.Contains(host, "paste.fitgirl-repacks.site") && u.RawQuery != "":
			id, _, _ := strings.Cut(u.RawQuery, "&")
			if len(id) > 8 {
				id = id[:8]
			}
			return "paste_" + slugClean.ReplaceAllString(id, "") + "_links.txt"
		case !strings.Contains(host, "fuckingfast.co"):
			slug := path.Base(strings.Trim(u.Path, "/"))
			slug = strings.TrimSpace(slugClean.ReplaceAllString(slug, "-"))
			if slug != "" && slug != "." && slug != "/" {
				return slug + "_links.txt"
			}
		}
	}
	return "ff_links.txt"
}

// Fetch resolves fuckingfast.co links from a PrivateBin URL, FitGirl repack URL, or raw text/HTML.
func (c *Client) Fetch(ctx context.Context, raw string) (Result, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Result{}, ErrEmptyInput
	}

	var nonEmpty []string
	for _, ln := range strings.Split(raw, "\n") {
		if s := strings.TrimSpace(ln); s != "" {
			nonEmpty = append(nonEmpty, s)
		}
	}
	firstLine := ""
	if len(nonEmpty) > 0 {
		firstLine = nonEmpty[0]
	}
	isSingleHTTP := len(nonEmpty) == 1 &&
		strings.HasPrefix(strings.ToLower(firstLine), "http") &&
		!strings.ContainsAny(firstLine, "< \t")

	outFile := SuggestOutputFile(raw)
	var ffLinks []string
	seen := make(map[string]struct{})
	addLinks := func(items []string) {
		for _, l := range items {
			if _, ok := seen[l]; !ok {
				seen[l] = struct{}{}
				ffLinks = append(ffLinks, l)
			}
		}
	}

	// 1) PrivateBin paste URL(s)
	pasteURLs := pasteURLRe.FindAllString(raw, -1)
	if len(pasteURLs) == 0 && isSingleHTTP && strings.Contains(strings.ToLower(firstLine), "paste.fitgirl-repacks.site") {
		pasteURLs = []string{firstLine}
	}
	for _, pURL := range pasteURLs {
		text, err := c.DecryptPrivateBin(ctx, pURL)
		if err != nil {
			return Result{}, err
		}
		addLinks(ExtractLinks(text))
	}

	// 2) FitGirl game page URL
	if len(ffLinks) == 0 && isSingleHTTP && !strings.Contains(strings.ToLower(firstLine), "fuckingfast.co") {
		pageHTML, err := c.fetchPageHTML(ctx, firstLine)
		if err != nil {
			return Result{}, err
		}
		pageLinks, err := c.linksFromPageHTML(ctx, pageHTML)
		if err != nil {
			return Result{}, err
		}
		addLinks(pageLinks)
	}

	// 3) Raw HTML, markdown, or plain fuckingfast.co links
	if len(ffLinks) == 0 {
		addLinks(ExtractLinks(raw))
	}
	if len(ffLinks) == 0 {
		return Result{}, ErrNoLinks
	}

	return Result{Links: ffLinks, OutputFile: outFile}, nil
}

func (c *Client) fetchPageHTML(ctx context.Context, pageURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.userAgent())

	res, err := c.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("erro de rede ao acessar página: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d ao acessar página", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func (c *Client) linksFromPageHTML(ctx context.Context, pageHTML string) ([]string, error) {
	links := ExtractLinks(pageHTML)
	seen := make(map[string]struct{}, len(links))
	for _, l := range links {
		seen[l] = struct{}{}
	}
	appendUnique := func(items []string) {
		for _, l := range items {
			if _, ok := seen[l]; !ok {
				seen[l] = struct{}{}
				links = append(links, l)
			}
		}
	}

	var ffPastes, otherPastes []string
	seenPaste := make(map[string]struct{})
	addPaste := func(u string, prefer bool) {
		u = strings.TrimSpace(html.UnescapeString(u))
		if _, ok := seenPaste[u]; ok || !strings.Contains(u, "#") {
			return
		}
		seenPaste[u] = struct{}{}
		if prefer {
			ffPastes = append(ffPastes, u)
		} else {
			otherPastes = append(otherPastes, u)
		}
	}

	for _, m := range anchorRe.FindAllStringSubmatch(pageHTML, -1) {
		href := m[1]
		label := strings.ToLower(m[2])
		if strings.Contains(strings.ToLower(href), "paste.fitgirl-repacks.site") {
			addPaste(href, strings.Contains(label, "fuckingfast"))
		} else if strings.Contains(strings.ToLower(href), "fuckingfast.co") {
			appendUnique(ExtractLinks(href))
		}
	}
	for _, m := range pasteURLRe.FindAllString(pageHTML, -1) {
		addPaste(m, false)
	}

	// Prioritize pastes explicitly labeled "FuckingFast" to avoid unnecessary 100k-iteration PBKDF2 work.
	pastesToCheck := ffPastes
	if len(links) == 0 && len(pastesToCheck) == 0 {
		pastesToCheck = otherPastes
	}
	for _, pURL := range pastesToCheck {
		text, err := c.DecryptPrivateBin(ctx, pURL)
		if err != nil {
			if len(links) == 0 {
				return nil, err
			}
			continue
		}
		appendUnique(ExtractLinks(text))
	}
	if len(links) == 0 && len(otherPastes) > 0 && len(ffPastes) > 0 {
		for _, pURL := range otherPastes {
			if text, err := c.DecryptPrivateBin(ctx, pURL); err == nil {
				appendUnique(ExtractLinks(text))
			}
		}
	}
	return links, nil
}
