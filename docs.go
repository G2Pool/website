package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

const maxRemoteFileBytes = 8 << 20

type TOCEntry struct {
	Level int
	ID    string
	Title string
}

type DocPage struct {
	Title string
	Body  template.HTML
	TOC   []TOCEntry
}

type DocBundle struct {
	Guide        DocPage
	Architecture DocPage
	Images       map[string][]byte
	Logo         []byte
}

type DocSyncConfig struct {
	RawBaseURL string
	CacheDir   string
	Interval   time.Duration
}

type DocStore struct {
	cfg     DocSyncConfig
	client  *http.Client
	current atomic.Pointer[DocBundle]

	mu       sync.Mutex
	etags    map[string]string
	rawFiles map[string][]byte
}

func NewDocStore(cfg DocSyncConfig) *DocStore {
	return &DocStore{
		cfg:      cfg,
		client:   &http.Client{Timeout: 15 * time.Second},
		etags:    make(map[string]string),
		rawFiles: make(map[string][]byte),
	}
}

func (s *DocStore) Load() *DocBundle {
	return s.current.Load()
}

// Init fetches docs from GitHub and falls back to the local cache if unreachable.
func (s *DocStore) Init(ctx context.Context) error {
	if err := s.SyncOnce(ctx); err == nil {
		return nil
	} else if s.cfg.CacheDir != "" {
		log.Printf("initial docs sync failed (%v); loading cache %s", err, s.cfg.CacheDir)
		bundle, cacheErr := loadBundleFromCache(s.cfg.CacheDir)
		if cacheErr == nil {
			s.current.Store(bundle)
			return nil
		}
		return fmt.Errorf("remote sync failed (%w) and cache unavailable (%v)", err, cacheErr)
	} else {
		return err
	}
}

func (s *DocStore) Start(ctx context.Context, trigger <-chan struct{}) {
	go func() {
		ticker := time.NewTicker(s.cfg.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.SyncOnce(ctx); err != nil {
					log.Printf("docs sync failed: %v", err)
				}
			case <-trigger:
				if err := s.SyncOnce(ctx); err != nil {
					log.Printf("manual docs sync failed: %v", err)
				} else {
					log.Printf("synced docs from %s", s.cfg.RawBaseURL)
				}
			}
		}
	}()
}

func (s *DocStore) SyncOnce(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	guideBytes, guideChanged, err := s.fetchRemoteFileLocked(ctx, "docs/guide.md")
	if err != nil {
		return fmt.Errorf("fetch docs/guide.md: %w", err)
	}
	archBytes, archChanged, err := s.fetchRemoteFileLocked(ctx, "docs/architecture.md")
	if err != nil {
		return fmt.Errorf("fetch docs/architecture.md: %w", err)
	}

	guidePage, guideImgs, err := renderMarkdown(guideBytes, "Operator and Miner Guide")
	if err != nil {
		return fmt.Errorf("render guide.md: %w", err)
	}
	archPage, archImgs, err := renderMarkdown(archBytes, "How G2Pool Works")
	if err != nil {
		return fmt.Errorf("render architecture.md: %w", err)
	}

	imgNames := mergeStrings(guideImgs, archImgs)
	images := make(map[string][]byte, len(imgNames))
	anyChanged := guideChanged || archChanged || s.current.Load() == nil

	for _, name := range imgNames {
		data, changed, err := s.fetchRemoteFileLocked(ctx, "docs/images/"+name)
		if err != nil {
			return fmt.Errorf("fetch docs/images/%s: %w", name, err)
		}
		images[name] = data
		if changed {
			anyChanged = true
		}
	}

	logoBytes, logoChanged, err := s.fetchRemoteFileLocked(ctx, "g2pool.png")
	if err != nil {
		log.Printf("warning: fetch g2pool.png: %v", err)
		if cur := s.current.Load(); cur != nil {
			logoBytes = cur.Logo
		}
	} else if logoChanged {
		anyChanged = true
	}

	if !anyChanged {
		return nil
	}

	bundle := &DocBundle{
		Guide:        guidePage,
		Architecture: archPage,
		Images:       images,
		Logo:         logoBytes,
	}
	s.current.Store(bundle)

	if s.cfg.CacheDir != "" {
		if err := writeCache(s.cfg.CacheDir, guideBytes, archBytes, images, logoBytes); err != nil {
			log.Printf("warning: write docs cache: %v", err)
		}
	}
	return nil
}

func (s *DocStore) fetchRemoteFileLocked(ctx context.Context, relPath string) ([]byte, bool, error) {
	url := strings.TrimRight(s.cfg.RawBaseURL, "/") + "/" + relPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	if etag := s.etags[relPath]; etag != "" && s.rawFiles[relPath] != nil {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		if cached, ok := s.rawFiles[relPath]; ok {
			return cached, false, nil
		}
		return nil, false, errors.New("304 without cached body")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteFileBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > maxRemoteFileBytes {
		return nil, false, fmt.Errorf("file exceeds %d bytes", maxRemoteFileBytes)
	}

	changed := !bytes.Equal(s.rawFiles[relPath], data)
	s.rawFiles[relPath] = data
	if etag := resp.Header.Get("ETag"); etag != "" {
		s.etags[relPath] = etag
	}
	return data, changed, nil
}

func loadBundleFromCache(cacheDir string) (*DocBundle, error) {
	guideBytes, err := os.ReadFile(filepath.Join(cacheDir, "guide.md"))
	if err != nil {
		return nil, fmt.Errorf("read guide.md: %w", err)
	}
	archBytes, err := os.ReadFile(filepath.Join(cacheDir, "architecture.md"))
	if err != nil {
		return nil, fmt.Errorf("read architecture.md: %w", err)
	}

	guidePage, guideImgs, err := renderMarkdown(guideBytes, "Operator and Miner Guide")
	if err != nil {
		return nil, fmt.Errorf("render guide.md: %w", err)
	}
	archPage, archImgs, err := renderMarkdown(archBytes, "How G2Pool Works")
	if err != nil {
		return nil, fmt.Errorf("render architecture.md: %w", err)
	}

	imgNames := mergeStrings(guideImgs, archImgs)
	images := make(map[string][]byte, len(imgNames))
	for _, name := range imgNames {
		data, err := os.ReadFile(filepath.Join(cacheDir, "images", name))
		if err != nil {
			return nil, fmt.Errorf("read images/%s: %w", name, err)
		}
		images[name] = data
	}

	var logo []byte
	if data, err := os.ReadFile(filepath.Join(cacheDir, "g2pool.png")); err == nil {
		logo = data
	}

	return &DocBundle{
		Guide:        guidePage,
		Architecture: archPage,
		Images:       images,
		Logo:         logo,
	}, nil
}

func writeCache(cacheDir string, guide, arch []byte, images map[string][]byte, logo []byte) error {
	if err := os.MkdirAll(filepath.Join(cacheDir, "images"), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(cacheDir, "guide.md"), guide); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(cacheDir, "architecture.md"), arch); err != nil {
		return err
	}
	for name, data := range images {
		if err := writeAtomic(filepath.Join(cacheDir, "images", name), data); err != nil {
			return err
		}
	}
	if len(logo) > 0 {
		if err := writeAtomic(filepath.Join(cacheDir, "g2pool.png"), logo); err != nil {
			return err
		}
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func renderMarkdown(src []byte, fallbackTitle string) (DocPage, []string, error) {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)

	reader := text.NewReader(src)
	doc := md.Parser().Parse(reader)

	page := DocPage{Title: fallbackTitle}
	var firstH1 ast.Node
	imgSet := make(map[string]struct{})

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Heading:
			label := extractNodeText(node, src)
			if node.Level == 1 && firstH1 == nil {
				if label != "" {
					page.Title = label
				}
				firstH1 = node
			} else if node.Level == 2 || node.Level == 3 {
				if idAttr, ok := node.AttributeString("id"); ok {
					id := attrString(idAttr)
					if id != "" && label != "" {
						page.TOC = append(page.TOC, TOCEntry{
							Level: node.Level,
							ID:    id,
							Title: label,
						})
					}
				}
			}
		case *ast.Link:
			node.Destination = []byte(rewriteDocLink(string(node.Destination)))
		case *ast.Image:
			dest, imgName := rewriteImageLink(string(node.Destination))
			node.Destination = []byte(dest)
			if imgName != "" {
				imgSet[imgName] = struct{}{}
			}
		}
		return ast.WalkContinue, nil
	})

	if firstH1 != nil && firstH1.Parent() != nil {
		firstH1.Parent().RemoveChild(firstH1.Parent(), firstH1)
	}

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return DocPage{}, nil, err
	}
	page.Body = template.HTML(buf.String())

	imgs := make([]string, 0, len(imgSet))
	for name := range imgSet {
		imgs = append(imgs, name)
	}
	sort.Strings(imgs)
	return page, imgs, nil
}

func extractNodeText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := cur.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
		case *ast.CodeSpan:
			for c := t.FirstChild(); c != nil; c = c.NextSibling() {
				if seg, ok := c.(*ast.Text); ok {
					b.Write(seg.Segment.Value(src))
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

func attrString(v any) string {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case string:
		return x
	default:
		return ""
	}
}

func rewriteDocLink(dest string) string {
	if strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://") || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
		return dest
	}
	path, frag, hasFrag := strings.Cut(dest, "#")
	path = strings.TrimPrefix(path, "./")
	var mapped string
	switch path {
	case "architecture.md", "docs/architecture.md":
		mapped = "/architecture"
	case "guide.md", "docs/guide.md":
		mapped = "/guide"
	default:
		return dest
	}
	if hasFrag {
		return mapped + "#" + frag
	}
	return mapped
}

func rewriteImageLink(dest string) (string, string) {
	clean := strings.TrimPrefix(dest, "./")
	var rel string
	switch {
	case strings.HasPrefix(clean, "images/"):
		rel = strings.TrimPrefix(clean, "images/")
	case strings.HasPrefix(clean, "docs/images/"):
		rel = strings.TrimPrefix(clean, "docs/images/")
	default:
		return dest, ""
	}
	name, ok := cleanImageName(rel)
	if !ok {
		return dest, ""
	}
	return "/docs/images/" + name, name
}

func cleanImageName(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return name, true
	default:
		return "", false
	}
}

func mergeStrings(a, b []string) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	var out []string
	for _, list := range [][]string{a, b} {
		for _, s := range list {
			if _, ok := seen[s]; !ok {
				seen[s] = struct{}{}
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}
