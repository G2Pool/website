package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMarkdownRewriteAndTOC(t *testing.T) {
	md := []byte("# Title\n\nSee [arch](architecture.md#coupons) and [guide](docs/guide.md).\n\n![diagram](images/sharechain-and-uncles.png)\n![bad](images/../secret.png)\n\n## 1. First\n\n### Details\n")
	page, imgs, err := renderMarkdown(md, "Fallback")
	if err != nil {
		t.Fatalf("renderMarkdown: %v", err)
	}
	if page.Title != "Title" {
		t.Fatalf("title = %q, want Title", page.Title)
	}
	if len(page.TOC) != 2 || page.TOC[0].Level != 2 || page.TOC[1].Level != 3 {
		t.Fatalf("unexpected TOC: %+v", page.TOC)
	}
	if len(imgs) != 1 || imgs[0] != "sharechain-and-uncles.png" {
		t.Fatalf("unexpected imgs: %+v", imgs)
	}
	body := string(page.Body)
	if strings.Contains(body, "<h1") {
		t.Fatalf("expected leading h1 stripped from body: %s", body)
	}
	if !strings.Contains(body, `href="/architecture#coupons"`) {
		t.Fatalf("architecture link not rewritten: %s", body)
	}
	if !strings.Contains(body, `href="/guide"`) {
		t.Fatalf("guide link not rewritten: %s", body)
	}
	if !strings.Contains(body, `src="/docs/images/sharechain-and-uncles.png"`) {
		t.Fatalf("image path not rewritten: %s", body)
	}
}

func TestRemoteDocSyncETagCacheAndRoutes(t *testing.T) {
	var hits atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		etag := `"v1"`
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		switch r.URL.Path {
		case "/docs/guide.md":
			_, _ = w.Write([]byte("# Remote Guide\n\n## Start\n\nRun `g2pool`.\n"))
		case "/docs/architecture.md":
			_, _ = w.Write([]byte("# Remote Arch\n\n![pic](images/flow.png)\n"))
		case "/docs/images/flow.png":
			_, _ = w.Write([]byte("png-bytes"))
		case "/g2pool.png":
			_, _ = w.Write([]byte("logo-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))

	cacheDir := t.TempDir()
	store := NewDocStore(DocSyncConfig{
		RawBaseURL: remote.URL,
		CacheDir:   cacheDir,
		Interval:   time.Hour,
	})
	if err := store.Init(context.Background()); err != nil {
		t.Fatalf("Init: %v", err)
	}
	b := store.Load()
	if b.Guide.Title != "Remote Guide" || b.Architecture.Title != "Remote Arch" {
		t.Fatalf("unexpected titles: %q, %q", b.Guide.Title, b.Architecture.Title)
	}

	// Second sync hits 304 Not Modified without rebuilding the bundle.
	before := hits.Load()
	if err := store.SyncOnce(context.Background()); err != nil {
		t.Fatalf("SyncOnce 304: %v", err)
	}
	if hits.Load() <= before || store.Load() != b {
		t.Fatalf("expected 304 to reuse existing bundle")
	}

	// Verify HTTP routes against the synced bundle.
	tmpls, err := parseTemplates()
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{
		templates: tmpls,
		poller:    NewPoller([]PoolConfig{{Title: "Mainnet Alpha", PublicURL: "https://main.alpha.g2pool.org"}}, time.Minute),
		docs:      store,
		docsRepo:  "G2Pool/G2Pool",
		docsRef:   "main",
		mainURL:   "https://main.alpha.g2pool.org",
		testURL:   "https://test.alpha.g2pool.org",
	}
	h := srv.Handler()
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/", http.StatusOK},
		{http.MethodGet, "/guide", http.StatusOK},
		{http.MethodGet, "/architecture", http.StatusOK},
		{http.MethodGet, "/docs/images/flow.png", http.StatusOK},
		{http.MethodGet, "/g2pool.png", http.StatusOK},
		{http.MethodGet, "/docs/images/missing.png", http.StatusNotFound},
		{http.MethodGet, "/missing", http.StatusNotFound},
		{http.MethodPost, "/", http.StatusMethodNotAllowed},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}

	// Shut down remote and verify a fresh DocStore boots from disk cache.
	remote.Close()
	offline := NewDocStore(DocSyncConfig{
		RawBaseURL: remote.URL,
		CacheDir:   cacheDir,
		Interval:   time.Hour,
	})
	if err := offline.Init(context.Background()); err != nil {
		t.Fatalf("offline Init from cache failed: %v", err)
	}
	if offline.Load().Guide.Title != "Remote Guide" || string(offline.Load().Images["flow.png"]) != "png-bytes" {
		t.Fatalf("cached bundle mismatch")
	}
}

func TestPollerLiveAndOffline(t *testing.T) {
	obs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/pool":
			_, _ = w.Write([]byte(`{"share_height":420,"tip_timestamp":1700000000,"grin_height":3500000,"pool_gps":48.25,"network_pct":6.5,"uncle_rate_pct":3.2,"avg_share_interval_secs":10.1,"effort":{"current_pct":72.4,"avg_all_pct":98.1}}`))
		case "/api/v1/window":
			_, _ = w.Write([]byte(`{"available":true,"receipts":100,"accounts":[{"account":"a"},{"account":"b"}]}`))
		case "/api/v1/diagnostics":
			_, _ = w.Write([]byte(`{"upstream_status":"ok","last_poll_at":1700000010,"native_syncing":false,"pool_recovering":false,"blocks_all":{"confirmed":4,"pending":1,"orphaned":0},"total_confirmed_reward_grin":240.0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer obs.Close()

	poller := NewPoller([]PoolConfig{
		{Title: "Mainnet Alpha", ObserverAPI: obs.URL, PublicURL: "https://main.alpha.g2pool.org"},
		{Title: "Testnet Alpha", ObserverAPI: "http://127.0.0.1:1", PublicURL: "https://test.alpha.g2pool.org"},
	}, time.Minute)
	poller.pollAll(context.Background())

	snaps := poller.Snapshots()
	now := time.Unix(1700000040, 0)

	mainCard := buildPoolCard(snaps[0], now)
	if mainCard.StatusLabel != "" || mainCard.PoolGPS != "48.25 GPS" || mainCard.ActiveMiners != "2" || mainCard.BlocksFound != "4" || mainCard.ShareHeight != "#420" {
		t.Fatalf("unexpected mainnet card: %+v", mainCard)
	}

	testCard := buildPoolCard(snaps[1], now)
	if testCard.StatusLabel != "Offline" || testCard.Notice == "" {
		t.Fatalf("unexpected offline testnet card: %+v", testCard)
	}
}
