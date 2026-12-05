package knowledge

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/shridarpatil/whatomate/internal/safehttp"
	"golang.org/x/net/html"
)

const (
	DefaultCrawlMaxPages  = 10
	MaxAllowedCrawlPages  = 25
	DefaultCrawlMaxDepth  = 1
	MaxAllowedCrawlDepth  = 3
	DefaultMaxPageBytes   = 2 * 1024 * 1024
	DefaultCrawlTimeout   = 60 * time.Second
	DefaultPageReqTimeout = 15 * time.Second
	crawlerUserAgent      = "WhatsMateBot/1.0 (+https://whatsmate.io/)"
)

// CrawlOptions bounds public same-domain crawling.
type CrawlOptions struct {
	MaxPages      int
	MaxDepth      int
	RespectRobots bool
	MaxPageBytes  int64
	HTTPClient    *http.Client // Defaults to safehttp.NewClient(nil, DefaultPageReqTimeout)
}

// CrawledPage holds extracted text sections for one crawled public page.
type CrawledPage struct {
	CanonicalURL string
	Title        string
	ContentHash  string
	Sections     []ExtractedSection
}

// CrawlResult summarizes a completed crawl.
type CrawlResult struct {
	Pages      []CrawledPage
	FailedURLs map[string]string
}

// NormalizeCrawlOptions clamps options into safe V1 bounds.
func NormalizeCrawlOptions(opts CrawlOptions) CrawlOptions {
	if opts.MaxPages <= 0 {
		opts.MaxPages = DefaultCrawlMaxPages
	}
	if opts.MaxPages > MaxAllowedCrawlPages {
		opts.MaxPages = MaxAllowedCrawlPages
	}
	if opts.MaxDepth < 0 {
		opts.MaxDepth = 0
	}
	if opts.MaxDepth > MaxAllowedCrawlDepth {
		opts.MaxDepth = MaxAllowedCrawlDepth
	}
	if opts.MaxPageBytes <= 0 {
		opts.MaxPageBytes = DefaultMaxPageBytes
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = safehttp.NewClient(nil, DefaultPageReqTimeout)
	}
	return opts
}

// ValidatePublicCrawlURL validates scheme, hostname, and rejects obvious local/private targets.
// Network-level SSRF & DNS rebinding protection is also enforced per dial/redirect via safehttp.
func ValidatePublicCrawlURL(rawURL string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, fmt.Errorf("URL is required")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("only http and https URLs are supported")
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("URLs with embedded credentials are not allowed")
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, fmt.Errorf("URL must include a valid hostname")
	}
	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") ||
		strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
		return nil, fmt.Errorf("private or local hostnames are not allowed")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if safehttp.Blocked(addr, nil) {
			return nil, fmt.Errorf("private or reserved IP addresses are not allowed")
		}
	}
	parsed.Fragment = ""
	return parsed, nil
}

// CrawlWebsite performs a bounded, same-domain, SSRF-safe public crawl.
func CrawlWebsite(ctx context.Context, rootRaw string, opts CrawlOptions) (*CrawlResult, error) {
	rootURL, err := ValidatePublicCrawlURL(rootRaw)
	if err != nil {
		return nil, err
	}
	opts = NormalizeCrawlOptions(opts)

	crawlCtx, cancel := context.WithTimeout(ctx, DefaultCrawlTimeout)
	defer cancel()

	rootHost := strings.ToLower(rootURL.Hostname())
	var robots *robotsRules
	if opts.RespectRobots {
		robots, err = fetchRobotsTxt(crawlCtx, opts.HTTPClient, rootURL)
		if err != nil {
			return nil, err
		}
	}

	type queueItem struct {
		u     *url.URL
		depth int
	}

	visited := make(map[string]struct{})
	queue := []queueItem{{u: rootURL, depth: 0}}
	visited[canonicalizeURL(rootURL)] = struct{}{}

	result := &CrawlResult{
		FailedURLs: make(map[string]string),
	}

	for len(queue) > 0 && len(result.Pages) < opts.MaxPages {
		if err := crawlCtx.Err(); err != nil {
			break
		}

		item := queue[0]
		queue = queue[1:]

		if robots != nil && !robots.Allowed(item.u.RequestURI()) {
			result.FailedURLs[item.u.String()] = "blocked by robots.txt"
			continue
		}

		page, links, finalURL, fetchErr := fetchAndExtractPage(crawlCtx, opts.HTTPClient, item.u, rootHost, opts.MaxPageBytes)
		if fetchErr != nil {
			result.FailedURLs[item.u.String()] = fetchErr.Error()
			continue
		}

		// Record canonical post-redirect URL to avoid re-crawling aliases.
		visited[canonicalizeURL(finalURL)] = struct{}{}
		result.Pages = append(result.Pages, page)

		if item.depth < opts.MaxDepth {
			for _, link := range links {
				if len(visited) >= opts.MaxPages*4 {
					break
				}
				if !strings.EqualFold(link.Hostname(), rootHost) {
					continue
				}
				canon := canonicalizeURL(link)
				if _, seen := visited[canon]; seen {
					continue
				}
				visited[canon] = struct{}{}
				queue = append(queue, queueItem{u: link, depth: item.depth + 1})
			}
		}
	}

	if len(result.Pages) == 0 {
		if reason, ok := result.FailedURLs[rootURL.String()]; ok {
			return result, fmt.Errorf("failed to crawl %s: %s", rootURL.String(), reason)
		}
		return result, fmt.Errorf("no crawlable public pages found at %s", rootURL.String())
	}
	return result, nil
}

func fetchAndExtractPage(
	ctx context.Context,
	client *http.Client,
	target *url.URL,
	rootHost string,
	maxBytes int64,
) (CrawledPage, []*url.URL, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return CrawledPage{}, nil, nil, err
	}
	req.Header.Set("User-Agent", crawlerUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain,text/markdown;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return CrawledPage{}, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL
		if !strings.EqualFold(finalURL.Hostname(), rootHost) {
			return CrawledPage{}, nil, nil, fmt.Errorf("redirect left allowed domain (%s)", finalURL.Hostname())
		}
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return CrawledPage{}, nil, nil, fmt.Errorf("page requires authentication or access is restricted (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CrawledPage{}, nil, nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return CrawledPage{}, nil, nil, fmt.Errorf("read response: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return CrawledPage{}, nil, nil, fmt.Errorf("page exceeds %d MB size limit", maxBytes/(1024*1024))
	}

	var title string
	var sections []ExtractedSection
	var links []*url.URL

	switch ct {
	case "", "text/html", "application/xhtml+xml":
		title, sections, links, err = extractHTMLPage(finalURL, body)
		if err != nil {
			return CrawledPage{}, nil, nil, err
		}
	case "text/plain", "text/markdown":
		title = finalURL.Path
		if title == "" || title == "/" {
			title = finalURL.Hostname()
		}
		sections = splitMarkdownSections(title, string(body))
	default:
		return CrawledPage{}, nil, nil, fmt.Errorf("unsupported content-type %q", ct)
	}

	if len(sections) == 0 {
		return CrawledPage{}, nil, nil, fmt.Errorf("page contains no extractable text")
	}

	canon := canonicalizeURL(finalURL)
	for i := range sections {
		if sections[i].Metadata == nil {
			sections[i].Metadata = map[string]any{}
		}
		sections[i].Metadata["url"] = canon
	}

	return CrawledPage{
		CanonicalURL: canon,
		Title:        title,
		ContentHash:  ComputeSHA256(body),
		Sections:     sections,
	}, links, finalURL, nil
}

func extractHTMLPage(baseURL *url.URL, body []byte) (string, []ExtractedSection, []*url.URL, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return "", nil, nil, fmt.Errorf("parse HTML: %w", err)
	}

	var title string
	var sections []ExtractedSection
	var links []*url.URL

	currentHeading := ""
	var buf strings.Builder

	flush := func() {
		text := normalizeWhitespace(buf.String())
		buf.Reset()
		if text == "" {
			return
		}
		heading := currentHeading
		if heading == "" {
			heading = title
		}
		sections = append(sections, ExtractedSection{
			Heading: heading,
			Content: text,
		})
	}

	skipTag := func(tag string) bool {
		switch tag {
		case "script", "style", "noscript", "svg", "iframe", "nav", "footer":
			return true
		}
		return false
	}

	isHeadingTag := func(tag string) bool {
		return tag == "h1" || tag == "h2" || tag == "h3" || tag == "h4"
	}

	isBlockTag := func(tag string) bool {
		switch tag {
		case "p", "div", "section", "article", "li", "tr", "br", "blockquote", "pre", "dd", "dt":
			return true
		}
		return false
	}

	var extractPlainText func(*html.Node) string
	extractPlainText = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(extractPlainText(c))
		}
		return b.String()
	}

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if skipTag(tag) {
				return
			}
			if tag == "title" && title == "" {
				title = normalizeWhitespace(extractPlainText(n))
				return
			}
			if tag == "a" {
				for _, attr := range n.Attr {
					if strings.EqualFold(attr.Key, "href") {
						if u := resolveSameHostHTTPURL(baseURL, attr.Val); u != nil {
							links = append(links, u)
						}
					}
				}
			}
			if isHeadingTag(tag) {
				headingText := normalizeWhitespace(extractPlainText(n))
				if headingText != "" {
					flush()
					currentHeading = headingText
				}
				return
			}
			if isBlockTag(tag) {
				buf.WriteString("\n")
			}
		} else if n.Type == html.TextNode {
			text := strings.TrimSpace(n.Data)
			if text != "" {
				if buf.Len() > 0 {
					last := buf.String()[buf.Len()-1]
					if last != '\n' && last != ' ' {
						buf.WriteByte(' ')
					}
				}
				buf.WriteString(text)
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}

		if n.Type == html.ElementNode && isBlockTag(strings.ToLower(n.Data)) {
			buf.WriteString("\n\n")
		}
	}

	walk(doc)
	flush()

	if title == "" {
		title = baseURL.Hostname()
		if baseURL.Path != "" && baseURL.Path != "/" {
			title = baseURL.Path
		}
	}
	return title, sections, links, nil
}

func resolveSameHostHTTPURL(base *url.URL, href string) *url.URL {
	trimmed := strings.TrimSpace(href)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(strings.ToLower(trimmed), "mailto:") ||
		strings.HasPrefix(strings.ToLower(trimmed), "tel:") ||
		strings.HasPrefix(strings.ToLower(trimmed), "javascript:") {
		return nil
	}
	rel, err := url.Parse(trimmed)
	if err != nil {
		return nil
	}
	resolved := base.ResolveReference(rel)
	scheme := strings.ToLower(resolved.Scheme)
	if (scheme != "http" && scheme != "https") || resolved.User != nil {
		return nil
	}
	if !strings.EqualFold(resolved.Hostname(), base.Hostname()) {
		return nil
	}
	resolved.Fragment = ""
	return resolved
}

func canonicalizeURL(u *url.URL) string {
	copyURL := *u
	copyURL.Fragment = ""
	copyURL.Host = strings.ToLower(copyURL.Host)
	if copyURL.Path == "" {
		copyURL.Path = "/"
	}
	if len(copyURL.Path) > 1 {
		copyURL.Path = strings.TrimRight(copyURL.Path, "/")
	}
	return copyURL.String()
}

type robotsRule struct {
	allow bool
	path  string
}

type robotsRules struct {
	rules []robotsRule
}

func fetchRobotsTxt(ctx context.Context, client *http.Client, root *url.URL) (*robotsRules, error) {
	robotsURL := &url.URL{
		Scheme: root.Scheme,
		Host:   root.Host,
		Path:   "/robots.txt",
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", crawlerUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		// If robots.txt fails due to SSRF/blocked IP, propagate immediately.
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("site restricts automated crawling (robots.txt HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return &robotsRules{}, nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return &robotsRules{}, nil
	}
	return parseRobotsTxt(string(body)), nil
}

func parseRobotsTxt(raw string) *robotsRules {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var starRules, botRules []robotsRule
	currentTarget := "" // "star", "bot", ""

	for _, line := range lines {
		if idx := strings.IndexByte(line, '#'); idx != -1 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon == -1 {
			continue
		}
		field := strings.ToLower(strings.TrimSpace(line[:colon]))
		val := strings.TrimSpace(line[colon+1:])

		switch field {
		case "user-agent":
			ua := strings.ToLower(val)
			switch ua {
			case "whatsmatebot":
				currentTarget = "bot"
			case "*":
				currentTarget = "star"
			default:
				currentTarget = ""
			}
		case "disallow":
			if val == "" || currentTarget == "" {
				continue
			}
			r := robotsRule{allow: false, path: val}
			if currentTarget == "bot" {
				botRules = append(botRules, r)
			} else {
				starRules = append(starRules, r)
			}
		case "allow":
			if val == "" || currentTarget == "" {
				continue
			}
			r := robotsRule{allow: true, path: val}
			if currentTarget == "bot" {
				botRules = append(botRules, r)
			} else {
				starRules = append(starRules, r)
			}
		}
	}

	active := starRules
	if len(botRules) > 0 {
		active = botRules
	}
	// Longest prefix match wins; Allow breaks ties with Disallow.
	sort.SliceStable(active, func(i, j int) bool {
		if len(active[i].path) != len(active[j].path) {
			return len(active[i].path) > len(active[j].path)
		}
		return active[i].allow && !active[j].allow
	})
	return &robotsRules{rules: active}
}

// Allowed reports whether path is permitted under parsed robots.txt rules.
func (r *robotsRules) Allowed(requestURI string) bool {
	if r == nil || len(r.rules) == 0 {
		return true
	}
	for _, rule := range r.rules {
		if strings.HasPrefix(requestURI, rule.path) {
			return rule.allow
		}
	}
	return true
}
