package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Server struct {
	templates *Templates
	poller    *Poller
	docs      *DocStore
	docsRepo  string
	docsRef   string
	mainURL   string
	testURL   string
}

func main() {
	var (
		listen           = flag.String("listen", "127.0.0.1:8086", "HTTP listen address")
		docsRepo         = flag.String("docs-repo", "G2Pool/G2Pool", "GitHub owner/repo to sync docs from")
		docsRef          = flag.String("docs-ref", "main", "Git branch or ref to sync docs from")
		docsSyncInterval = flag.Duration("docs-sync-interval", 15*time.Minute, "Interval for syncing docs from GitHub")
		cacheDir         = flag.String("cache-dir", "docs-cache", "Disk cache directory for synced docs")
		mainObserver     = flag.String("main-observer", "http://127.0.0.1:8082", "Mainnet Alpha observer API base URL")
		mainURL          = flag.String("main-url", "https://main.alpha.g2pool.org", "Mainnet Alpha public observer URL")
		testObserver     = flag.String("test-observer", "http://127.0.0.1:8083", "Testnet Alpha observer API base URL")
		testURL          = flag.String("test-url", "https://test.alpha.g2pool.org", "Testnet Alpha public observer URL")
		pollInterval     = flag.Duration("poll-interval", 15*time.Second, "Observer polling interval")
	)
	flag.Parse()

	if *pollInterval < time.Second {
		log.Fatal("poll-interval must be at least 1s")
	}
	if *docsSyncInterval < time.Minute {
		log.Fatal("docs-sync-interval must be at least 1m")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	repo := strings.Trim(*docsRepo, "/")
	ref := strings.Trim(*docsRef, "/")
	docs := NewDocStore(DocSyncConfig{
		RawBaseURL: fmt.Sprintf("https://raw.githubusercontent.com/%s/%s", repo, ref),
		CacheDir:   *cacheDir,
		Interval:   *docsSyncInterval,
	})
	if err := docs.Init(ctx); err != nil {
		log.Fatalf("load docs: %v", err)
	}

	// Trigger immediate doc sync on SIGUSR1 so tmux kill-session (SIGHUP) terminates cleanly.
	trigger := make(chan struct{}, 1)
	sigusr1 := make(chan os.Signal, 1)
	signal.Notify(sigusr1, syscall.SIGUSR1)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-sigusr1:
				select {
				case trigger <- struct{}{}:
				default:
				}
			}
		}
	}()
	docs.Start(ctx, trigger)

	templates, err := parseTemplates()
	if err != nil {
		log.Fatalf("parse templates: %v", err)
	}

	pools := []PoolConfig{
		{
			Title:       "Mainnet Alpha",
			ObserverAPI: *mainObserver,
			PublicURL:   *mainURL,
		},
		{
			Title:       "Testnet Alpha",
			ObserverAPI: *testObserver,
			PublicURL:   *testURL,
		},
	}

	poller := NewPoller(pools, *pollInterval)
	poller.Start(ctx)

	srv := &Server{
		templates: templates,
		poller:    poller,
		docs:      docs,
		docsRepo:  repo,
		docsRef:   ref,
		mainURL:   *mainURL,
		testURL:   *testURL,
	}

	httpServer := &http.Server{
		Addr:              *listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutCtx)
	}()

	log.Printf("g2pool.org listening on %s (syncing %s@%s every %s)", *listen, repo, ref, *docsSyncInterval)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("listen: %v", err)
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/docs/images/", s.serveDocImage)
	mux.HandleFunc("/g2pool.png", s.serveLogo)
	mux.HandleFunc("/guide", func(w http.ResponseWriter, r *http.Request) {
		b := s.docs.Load()
		s.serveDoc(w, r, "guide", b.Guide, "docs/guide.md", len(b.Logo) > 0)
	})
	mux.HandleFunc("/architecture", func(w http.ResponseWriter, r *http.Request) {
		b := s.docs.Load()
		s.serveDoc(w, r, "architecture", b.Architecture, "docs/architecture.md", len(b.Logo) > 0)
	})
	mux.HandleFunc("/", s.serveRoot)
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) serveDocImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rawName := strings.TrimPrefix(r.URL.Path, "/docs/images/")
	name, ok := cleanImageName(rawName)
	if !ok {
		s.serveNotFound(w, r)
		return
	}
	bundle := s.docs.Load()
	data, exists := bundle.Images[name]
	if !exists {
		s.serveNotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(filepath.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

func (s *Server) serveLogo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	logo := s.docs.Load().Logo
	if len(logo) == 0 {
		s.serveNotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if r.Method == http.MethodGet {
		_, _ = w.Write(logo)
	}
}

func (s *Server) serveRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.serveNotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	now := time.Now().UTC()
	snaps := s.poller.Snapshots()
	cards := make([]PoolCardView, len(snaps))
	for i, snap := range snaps {
		cards[i] = buildPoolCard(snap, now)
	}

	body, err := renderTemplate(s.templates.home, PageData{
		PageTitle: "G2Pool",
		ActiveNav: "home",
		HasLogo:   len(s.docs.Load().Logo) > 0,
		MainURL:   s.mainURL,
		TestURL:   s.testURL,
		Pools:     cards,
	})
	if err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet {
		_, _ = w.Write(body)
	}
}

func (s *Server) serveDoc(w http.ResponseWriter, r *http.Request, activeNav string, doc DocPage, sourcePath string, hasLogo bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := renderTemplate(s.templates.doc, PageData{
		PageTitle: doc.Title + " - G2Pool",
		ActiveNav: activeNav,
		HasLogo:   hasLogo,
		MainURL:   s.mainURL,
		TestURL:   s.testURL,
		Doc:       doc,
		DocSource: fmt.Sprintf("https://github.com/%s/blob/%s/%s", s.docsRepo, s.docsRef, sourcePath),
	})
	if err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if r.Method == http.MethodGet {
		_, _ = w.Write(body)
	}
}

func (s *Server) serveNotFound(w http.ResponseWriter, r *http.Request) {
	body, err := renderTemplate(s.templates.notFound, PageData{
		PageTitle:   "404 Not Found - G2Pool",
		HasLogo:     len(s.docs.Load().Logo) > 0,
		MainURL:     s.mainURL,
		TestURL:     s.testURL,
		NotFoundURL: r.URL.Path,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}
