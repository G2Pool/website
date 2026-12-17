package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type observerPool struct {
	ShareHeight          *uint64        `json:"share_height"`
	TipTimestamp         *int64         `json:"tip_timestamp"`
	GrinHeight           *uint64        `json:"grin_height"`
	PoolGPS              *float64       `json:"pool_gps"`
	NetworkPct           *float64       `json:"network_pct"`
	UncleRatePct         *float64       `json:"uncle_rate_pct"`
	AvgShareIntervalSecs *float64       `json:"avg_share_interval_secs"`
	Effort               observerEffort `json:"effort"`
}

type observerEffort struct {
	AvgAllPct  *float64 `json:"avg_all_pct"`
	CurrentPct *float64 `json:"current_pct"`
}

type observerWindow struct {
	Available bool              `json:"available"`
	Accounts  []json.RawMessage `json:"accounts"`
}

type observerDiagnostics struct {
	UpstreamStatus           string             `json:"upstream_status"`
	LastPollAt               *int64             `json:"last_poll_at"`
	NativeSyncing            bool               `json:"native_syncing"`
	NativeSyncStatus         string             `json:"native_sync_status"`
	PoolRecovering           bool               `json:"pool_recovering"`
	BlocksAll                observerBlockCount `json:"blocks_all"`
	TotalConfirmedRewardGrin float64            `json:"total_confirmed_reward_grin"`
}

type observerBlockCount struct {
	Confirmed uint64 `json:"confirmed"`
	Pending   uint64 `json:"pending"`
}

type PoolConfig struct {
	Title       string
	ObserverAPI string
	PublicURL   string
}

type PoolSnapshot struct {
	Config      PoolConfig
	Reachable   bool
	Pool        observerPool
	Window      observerWindow
	Diagnostics observerDiagnostics
}

type Poller struct {
	client   *http.Client
	interval time.Duration
	pools    []PoolConfig
	states   []*atomic.Pointer[PoolSnapshot]
}

func NewPoller(pools []PoolConfig, interval time.Duration) *Poller {
	states := make([]*atomic.Pointer[PoolSnapshot], len(pools))
	for i, cfg := range pools {
		ptr := &atomic.Pointer[PoolSnapshot]{}
		ptr.Store(&PoolSnapshot{Config: cfg})
		states[i] = ptr
	}
	return &Poller{
		client:   &http.Client{Timeout: 4 * time.Second},
		interval: interval,
		pools:    pools,
		states:   states,
	}
}

func (p *Poller) Start(ctx context.Context) {
	p.pollAll(ctx)
	go func() {
		ticker := time.NewTicker(p.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				p.pollAll(ctx)
			}
		}
	}()
}

func (p *Poller) Snapshots() []PoolSnapshot {
	out := make([]PoolSnapshot, len(p.states))
	for i, ptr := range p.states {
		out[i] = *ptr.Load()
	}
	return out
}

func (p *Poller) pollAll(ctx context.Context) {
	var wg sync.WaitGroup
	for i, cfg := range p.pools {
		wg.Add(1)
		go func(idx int, c PoolConfig) {
			defer wg.Done()
			snap := p.pollOne(ctx, c)
			p.states[idx].Store(&snap)
		}(i, cfg)
	}
	wg.Wait()
}

func (p *Poller) pollOne(ctx context.Context, cfg PoolConfig) PoolSnapshot {
	snap := PoolSnapshot{Config: cfg}
	base := strings.TrimRight(cfg.ObserverAPI, "/")
	if base == "" {
		return snap
	}

	if err := p.fetchJSON(ctx, base+"/api/v1/pool", &snap.Pool); err != nil {
		return snap
	}
	if err := p.fetchJSON(ctx, base+"/api/v1/window", &snap.Window); err != nil {
		return snap
	}
	if err := p.fetchJSON(ctx, base+"/api/v1/diagnostics", &snap.Diagnostics); err != nil {
		return snap
	}

	snap.Reachable = true
	return snap
}

func (p *Poller) fetchJSON(ctx context.Context, url string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(dst)
}

type PoolCardView struct {
	Title         string
	PublicURL     string
	StatusLabel   string
	StatusClass   string
	PoolGPS       string
	NetworkShare  string
	ActiveMiners  string
	BlocksFound   string
	BlocksSub     string
	ShareHeight   string
	TipAge        string
	CurrentEffort string
	EffortSub     string
	GrinHeight    string
	MetaLine      string
	Notice        string
}

func buildPoolCard(s PoolSnapshot, now time.Time) PoolCardView {
	v := PoolCardView{
		Title:         s.Config.Title,
		PublicURL:     s.Config.PublicURL,
		PoolGPS:       "-",
		NetworkShare:  "pool rate",
		ActiveMiners:  "-",
		BlocksFound:   "-",
		BlocksSub:     "confirmed",
		ShareHeight:   "-",
		TipAge:        "sharechain tip",
		CurrentEffort: "-",
		EffortSub:     "current round",
		GrinHeight:    "-",
	}

	if !s.Reachable {
		v.StatusLabel = "Offline"
		v.StatusClass = "bad"
		v.Notice = "Observer unreachable."
		return v
	}

	v.StatusLabel, v.StatusClass = deriveStatus(s)

	if s.Pool.PoolGPS != nil {
		v.PoolGPS = formatGPS(*s.Pool.PoolGPS)
	}
	if s.Pool.NetworkPct != nil {
		v.NetworkShare = fmt.Sprintf("%.2f%% of Grin", *s.Pool.NetworkPct)
	}
	if s.Window.Available {
		v.ActiveMiners = formatUint(uint64(len(s.Window.Accounts)))
	}

	v.BlocksFound = formatUint(s.Diagnostics.BlocksAll.Confirmed)
	if s.Diagnostics.BlocksAll.Pending > 0 {
		v.BlocksSub = fmt.Sprintf("+%d pending", s.Diagnostics.BlocksAll.Pending)
	} else if s.Diagnostics.TotalConfirmedRewardGrin > 0 {
		v.BlocksSub = fmt.Sprintf("%.1f GRIN paid", s.Diagnostics.TotalConfirmedRewardGrin)
	}

	if s.Pool.ShareHeight != nil {
		v.ShareHeight = "#" + formatUint(*s.Pool.ShareHeight)
	}
	if s.Pool.TipTimestamp != nil {
		v.TipAge = formatAge(now, time.Unix(*s.Pool.TipTimestamp, 0))
	}

	if s.Pool.Effort.CurrentPct != nil {
		v.CurrentEffort = fmt.Sprintf("%.0f%%", *s.Pool.Effort.CurrentPct)
	}
	if s.Pool.Effort.AvgAllPct != nil {
		v.EffortSub = fmt.Sprintf("avg %.0f%%", *s.Pool.Effort.AvgAllPct)
	}

	if s.Pool.GrinHeight != nil {
		v.GrinHeight = formatUint(*s.Pool.GrinHeight)
	}

	var parts []string
	if s.Pool.AvgShareIntervalSecs != nil {
		parts = append(parts, fmt.Sprintf("share interval %.1fs", *s.Pool.AvgShareIntervalSecs))
	}
	if s.Pool.UncleRatePct != nil {
		parts = append(parts, fmt.Sprintf("uncles %.1f%%", *s.Pool.UncleRatePct))
	}
	if s.Diagnostics.LastPollAt != nil {
		parts = append(parts, "polled "+formatAge(now, time.Unix(*s.Diagnostics.LastPollAt, 0)))
	}
	if len(parts) > 0 {
		line := strings.Join(parts, ", ")
		v.MetaLine = strings.ToUpper(line[:1]) + line[1:]
	}

	if s.Diagnostics.UpstreamStatus == "offline" {
		v.Notice = "Upstream G2Pool node offline (showing archived observer data)."
	} else if s.Diagnostics.NativeSyncing && s.Diagnostics.NativeSyncStatus != "" {
		v.Notice = "Embedded Grin node syncing (" + s.Diagnostics.NativeSyncStatus + ")."
	}

	return v
}

func deriveStatus(s PoolSnapshot) (string, string) {
	switch s.Diagnostics.UpstreamStatus {
	case "offline":
		return "Node offline", "bad"
	case "starting":
		return "Starting", "warn"
	case "stale":
		return "Stale", "warn"
	}
	if s.Diagnostics.NativeSyncing {
		return "Syncing", "warn"
	}
	if s.Diagnostics.PoolRecovering {
		return "Recovering", "warn"
	}
	return "", ""
}

func formatGPS(gps float64) string {
	if math.IsNaN(gps) || math.IsInf(gps, 0) || gps < 0 {
		return "-"
	}
	switch {
	case gps >= 1000:
		return fmt.Sprintf("%.2f kGPS", gps/1000)
	case gps >= 100:
		return fmt.Sprintf("%.1f GPS", gps)
	case gps >= 10:
		return fmt.Sprintf("%.2f GPS", gps)
	default:
		return fmt.Sprintf("%.3f GPS", gps)
	}
}

func formatUint(n uint64) string {
	raw := fmt.Sprintf("%d", n)
	if len(raw) <= 3 {
		return raw
	}
	var b strings.Builder
	rem := len(raw) % 3
	if rem > 0 {
		b.WriteString(raw[:rem])
	}
	for i := rem; i < len(raw); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(raw[i : i+3])
	}
	return b.String()
}

func formatAge(now, then time.Time) string {
	d := now.Sub(then)
	if d < 0 {
		return "just now"
	}
	secs := int64(d.Seconds())
	switch {
	case secs < 5:
		return "just now"
	case secs < 60:
		return fmt.Sprintf("%ds ago", secs)
	case secs < 3600:
		return fmt.Sprintf("%dm ago", secs/60)
	case secs < 86400:
		return fmt.Sprintf("%dh %dm ago", secs/3600, (secs%3600)/60)
	default:
		return fmt.Sprintf("%dd %dh ago", secs/86400, (secs%86400)/3600)
	}
}
