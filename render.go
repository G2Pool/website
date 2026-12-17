package main

import (
	"bytes"
	"html/template"
)

const stylesheet = `
:root {
  color-scheme: light;
  --ink: #171717;
  --muted: #595959;
  --line: #171717;
  --paper: #f7f3e8;
  --panel: #fffdf6;
  --head: #eadfbd;
  --code: #eee8d8;
  --yellow: #ffd84d;
  --red-bg: #ffb7b0;
  --warn-bg: #ffe7a3;
}

*, *::before, *::after { box-sizing: border-box; }
body {
  margin: 0;
  background: var(--paper);
  color: var(--ink);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace;
  line-height: 1.5;
}
.wrap { width: min(1160px, calc(100% - 24px)); margin: 14px auto 40px; }
a {
  color: var(--ink);
  text-decoration: underline;
  text-decoration-thickness: 2px;
  text-underline-offset: 2px;
}
a:hover { background: var(--yellow); text-decoration: none; }
:focus-visible { outline: 2px solid var(--ink); outline-offset: 2px; }

.notice, .panel, .stats > div, .masthead-box, .card {
  border: 2px solid var(--line);
  background: var(--panel);
  box-shadow: 4px 4px 0 var(--line);
}
.notice { padding: 10px 12px; margin: 12px 0 0; font-size: 0.9em; box-shadow: none; }
.notice.warn { background: var(--warn-bg); }
.panel { padding: 14px 16px; margin: 0 0 14px; }
.masthead-box { margin: 0 0 14px; }
.masthead-top {
  background: var(--yellow);
  padding: 14px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.brand {
  display: inline-block;
  margin: 0;
  font-size: clamp(24px, 4vw, 34px);
  font-weight: 700;
  line-height: 1.05;
  text-decoration: none;
  color: var(--ink);
}
.brand:hover { background: transparent; }

nav { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
.button, nav a {
  display: inline-block;
  border: 2px solid var(--line);
  padding: 7px 11px;
  font: inherit;
  font-weight: 700;
  color: var(--ink);
  text-decoration: none;
  box-shadow: 3px 3px 0 var(--line);
}
.button { background: var(--yellow); }
.button.alt { background: var(--panel); }
.button:hover { background: var(--head); }
.button.small { padding: 4px 9px; font-size: 0.88em; }
nav a { background: var(--panel); }
nav a:hover { background: var(--head); }
nav a[aria-current="page"] {
  background: var(--ink);
  color: var(--yellow);
  box-shadow: none;
  transform: translate(2px, 2px);
}

.hero-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 16px;
  align-items: center;
}
.hero-art {
  display: flex;
  align-items: center;
  justify-content: center;
}
.hero-logo {
  width: 340px;
  max-width: 100%;
  height: auto;
  margin: -22px -18px;
  display: block;
}
.hero h1 { margin: 0 0 10px; font-size: clamp(22px, 3vw, 28px); line-height: 1.2; }
.hero p { margin: 0 0 12px; }
.actions { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 14px; }

.pool-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  margin: 0 0 14px;
}
.pool-grid .panel { margin: 0; }
.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin: 0 0 12px;
}
.section-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
h1, h2, h3 { margin: 0; }
h2 { font-size: 18px; }

.stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
.stats > div { padding: 10px; box-shadow: none; background: var(--paper); }
.stats strong {
  display: block;
  font-size: 18px;
  line-height: 1.15;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.stats span { display: block; margin-top: 3px; color: var(--muted); font-size: 0.82em; }

.pool-meta {
  margin-top: 10px;
  color: var(--muted);
  font-size: 0.85em;
}

.stamp {
  display: inline-block;
  border: 2px solid var(--line);
  padding: 1px 7px;
  font-weight: 700;
  font-size: 0.82em;
  color: var(--ink);
  background: var(--paper);
}
.stamp.bad { background: var(--red-bg); }
.stamp.warn { background: var(--warn-bg); }

.cards-4 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-top: 12px;
}
.card { padding: 12px 14px; box-shadow: none; background: var(--paper); }
.card h3 { font-size: 15px; margin: 0 0 6px; }
.card p { margin: 0; font-size: 0.92em; color: var(--ink); }

.cmd-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-top: 10px;
}
.cmd-block h3 { font-size: 14px; margin: 0 0 6px; color: var(--muted); }

code, pre { background: var(--code); border: 1px solid var(--line); }
code { padding: 1px 4px; font-size: 0.94em; }
a code { border: 0; background: transparent; padding: 0; }
pre { overflow-x: auto; padding: 10px 12px; margin: 0; }
pre code { border: 0; background: transparent; padding: 0; }

.doc-layout {
  display: grid;
  grid-template-columns: 270px minmax(0, 1fr);
  gap: 14px;
  align-items: start;
}
.hero-grid > *, .pool-grid > *, .doc-layout > *, .cmd-grid > *, .cards-4 > * { min-width: 0; }
.prose code { overflow-wrap: anywhere; }
.prose pre code { overflow-wrap: normal; }
.toc { position: sticky; top: 14px; }
.toc h2 { font-size: 15px; margin: 0 0 8px; }
.toc ul { list-style: none; padding: 0; margin: 0; }
.toc li { margin: 4px 0; font-size: 0.88em; }
.toc li.sub { padding-left: 14px; color: var(--muted); }

.prose h2 {
  font-size: 19px;
  margin: 24px 0 10px;
  padding-bottom: 4px;
  border-bottom: 2px solid var(--line);
}
.prose h2:first-child { margin-top: 0; }
.prose h3 { font-size: 16px; margin: 18px 0 8px; }
.prose p { margin: 0 0 12px; }
.prose ul, .prose ol { margin: 0 0 14px; padding-left: 22px; }
.prose li { margin: 5px 0; }
.prose pre { margin: 0 0 14px; }
.prose blockquote {
  margin: 0 0 14px;
  padding: 8px 12px;
  border-left: 4px solid var(--line);
  background: var(--paper);
}
.prose img {
  display: block;
  max-width: 100%;
  height: auto;
  margin: 14px auto;
  border: 2px solid var(--line);
  background: #fff;
  padding: 6px;
}
.prose table {
  width: 100%;
  border-collapse: collapse;
  margin: 0 0 14px;
}
.prose th, .prose td {
  border: 2px solid var(--line);
  padding: 7px 8px;
  text-align: left;
  vertical-align: top;
}
.prose th { background: var(--head); }
.prose td { background: var(--panel); }

@media (max-width: 940px) {
  .hero-grid, .pool-grid, .doc-layout { grid-template-columns: minmax(0, 1fr); }
  .hero-logo { width: 260px; margin: -12px auto; }
  .toc { position: static; }
}
@media (max-width: 640px) {
  .button, nav a { padding: 6px 9px; font-size: 0.92em; }
  .button.small { padding: 4px 8px; font-size: 0.85em; }
  .hero-logo { width: 220px; }
  .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .cards-4, .cmd-grid { grid-template-columns: minmax(0, 1fr); }
}
`

type PageData struct {
	PageTitle   string
	ActiveNav   string
	HasLogo     bool
	MainURL     string
	TestURL     string
	Pools       []PoolCardView
	Doc         DocPage
	DocSource   string
	NotFoundURL string
}

const layoutTmpl = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.PageTitle}}</title>
{{if .HasLogo}}<link rel="icon" type="image/png" href="/g2pool.png">{{end}}
<style>{{css}}</style>
</head>
<body>
<div class="wrap">
  <header class="masthead-box">
    <div class="masthead-top">
      <a class="brand" href="/">G2Pool</a>
      <nav aria-label="Primary">
        <a href="/"{{if eq .ActiveNav "home"}} aria-current="page"{{end}}>Overview</a>
        <a href="/guide"{{if eq .ActiveNav "guide"}} aria-current="page"{{end}}>Guide</a>
        <a href="/architecture"{{if eq .ActiveNav "architecture"}} aria-current="page"{{end}}>Architecture</a>
        <a href="{{.MainURL}}">Mainnet Alpha</a>
        <a href="{{.TestURL}}">Testnet Alpha</a>
        <a href="https://github.com/G2Pool/G2Pool">GitHub</a>
      </nav>
    </div>
  </header>
  {{block "content" .}}{{end}}
</div>
</body>
</html>`

const homeTmpl = `{{define "content"}}
<section class="panel hero">
  <div class="hero-grid">
    <div>
      <h1>Peer-to-peer mining pool for Grin</h1>
      <p>G2Pool is a non-custodial mining pool for Grin, inspired by <a href="https://github.com/SChernykh/p2pool">Monero P2Pool</a>. Miners run their own node and receive rewards directly in Grin coinbase outputs, with no pool operator, no registration, and no pool fee.</p>
      <p>Because Mimblewimble has no on-chain addresses, each miner pre-signs binary payout coupons ahead of time. Whenever any miner in the pool finds a Grin block, the coinbase payouts are assembled immediately with no coordination after the win. One binary embeds the Grin node, Grin wallet, sharechain node, Stratum server, and TUI.</p>
      <div class="actions">
        <a class="button" href="/guide">Operator Guide</a>
        <a class="button alt" href="/architecture">How G2Pool Works</a>
      </div>
    </div>
    {{if .HasLogo}}
    <div class="hero-art">
      <img class="hero-logo" src="/g2pool.png" alt="G2Pool" width="340" height="340">
    </div>
    {{end}}
  </div>
</section>

<section class="pool-grid" aria-label="Alpha pools">
  {{range .Pools}}
  <article class="panel">
    <div class="section-head">
      <div class="section-title">
        <h2>{{.Title}}</h2>
        {{if .StatusLabel}}<span class="stamp {{.StatusClass}}">{{.StatusLabel}}</span>{{end}}
      </div>
      <a class="button small" href="{{.PublicURL}}">Observer</a>
    </div>
    <div class="stats">
      <div><strong>{{.PoolGPS}}</strong><span>{{.NetworkShare}}</span></div>
      <div><strong>{{.ActiveMiners}}</strong><span>active miners</span></div>
      <div><strong>{{.BlocksFound}}</strong><span>{{.BlocksSub}}</span></div>
      <div><strong>{{.ShareHeight}}</strong><span>{{.TipAge}}</span></div>
      <div><strong>{{.CurrentEffort}}</strong><span>{{.EffortSub}}</span></div>
      <div><strong>{{.GrinHeight}}</strong><span>Grin height</span></div>
    </div>
    {{if .MetaLine}}<div class="pool-meta">{{.MetaLine}}</div>{{end}}
    {{if .Notice}}<div class="notice warn">{{.Notice}}</div>{{end}}
  </article>
  {{end}}
</section>

<section class="panel">
  <div class="section-head">
    <h2>How G2Pool works</h2>
    <a class="button small alt" href="/architecture">Full Architecture</a>
  </div>
  <div class="cards-4">
    <div class="card">
      <h3>10-second sharechain</h3>
      <p>Miners link their work into a fast shared chain of real Grin block candidates. Competing shares are still credited as uncles, and every miner gets paid proportionally over a rolling window.</p>
    </div>
    <div class="card">
      <h3>Pre-signed payout coupons</h3>
      <p>Because Mimblewimble hides amounts and has no on-chain addresses, miners pre-sign payout coupons ahead of time. When anyone finds a block, the coinbase pays every contributor directly on-chain with no coordinator.</p>
    </div>
    <div class="card">
      <h3>Works on stock Grin</h3>
      <p>Sharechain commitments live inside ordinary Grin blocks with no consensus changes. Any standard Grin node validates winning blocks normally.</p>
    </div>
    <div class="card">
      <h3>One self-contained binary</h3>
      <p>Each node bundles an embedded Grin node, Grin wallet, Stratum server, and terminal UI. Storage stays bounded automatically as old sharechain history is pruned.</p>
    </div>
  </div>
</section>

<section class="panel">
  <div class="section-head">
    <h2>Quick start</h2>
    <a class="button small alt" href="/guide">Operator Guide</a>
  </div>
  <p style="margin:0 0 10px;">Point your miner at <code>127.0.0.1:3420</code>, or pass <code>--stratum-listen 0.0.0.0:3420</code> for rigs on your LAN.</p>
  <div class="cmd-grid">
    <div class="cmd-block">
      <h3>Install and run</h3>
      <pre><code>cargo install --git https://github.com/G2Pool/G2Pool --locked
g2pool
g2pool --stratum-listen 0.0.0.0:3420</code></pre>
    </div>
    <div class="cmd-block">
      <h3>Status and wallet</h3>
      <pre><code>g2pool status
g2pool wallet mnemonic
g2pool wallet withdraw</code></pre>
    </div>
  </div>
</section>
{{end}}`

const docTmpl = `{{define "content"}}
<section class="panel">
  <div class="section-head" style="margin-bottom:0;">
    <h1>{{.Doc.Title}}</h1>
    <a class="button small alt" href="{{.DocSource}}">Markdown on GitHub</a>
  </div>
</section>

<div class="doc-layout">
  <aside class="panel toc" aria-label="Table of contents">
    <h2>Contents</h2>
    <ul>
      {{range .Doc.TOC}}
      <li{{if eq .Level 3}} class="sub"{{end}}><a href="#{{.ID}}">{{.Title}}</a></li>
      {{end}}
    </ul>
  </aside>
  <article class="panel prose">
    {{.Doc.Body}}
  </article>
</div>
{{end}}`

const notFoundTmpl = `{{define "content"}}
<section class="panel">
  <h1>404 Not Found</h1>
  <p style="margin:10px 0 14px;">No page exists at <code>{{.NotFoundURL}}</code>.</p>
  <a class="button" href="/">Overview</a>
</section>
{{end}}`

type Templates struct {
	home     *template.Template
	doc      *template.Template
	notFound *template.Template
}

func parseTemplates() (*Templates, error) {
	funcs := template.FuncMap{
		"css": func() template.CSS { return template.CSS(stylesheet) },
	}
	base, err := template.New("layout").Funcs(funcs).Parse(layoutTmpl)
	if err != nil {
		return nil, err
	}
	home, err := template.Must(base.Clone()).Parse(homeTmpl)
	if err != nil {
		return nil, err
	}
	doc, err := template.Must(base.Clone()).Parse(docTmpl)
	if err != nil {
		return nil, err
	}
	nf, err := template.Must(base.Clone()).Parse(notFoundTmpl)
	if err != nil {
		return nil, err
	}
	return &Templates{home: home, doc: doc, notFound: nf}, nil
}

func renderTemplate(t *template.Template, data PageData) ([]byte, error) {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
