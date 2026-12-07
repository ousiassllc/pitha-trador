package layout_test

import (
	"context"
	"encoding/json"
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/ousiassllc/pitha-trador/internal/version"
	"github.com/ousiassllc/pitha-trador/internal/web/layout"
	"github.com/ousiassllc/pitha-trador/internal/web/molecules"
	"github.com/ousiassllc/pitha-trador/internal/web/organisms"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	if err := c.Render(context.Background(), &sb); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return sb.String()
}

var htmxConfigRe = regexp.MustCompile(`<meta name="htmx-config" content="([^"]*)"`)

// Both shells must carry the whole error-feedback wiring (issues #110/#121):
// htmx swaps 4xx/5xx into `#toast-region` only via this config, and the
// generic-toast script clones `#toast-template`.
func TestShells_WireHTMXErrorToasts(t *testing.T) {
	for name, page := range map[string]templ.Component{
		"Shell":      layout.Shell("t", organisms.NavNone),
		"SetupShell": layout.SetupShell("t"),
	} {
		out := render(t, page)

		m := htmxConfigRe.FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("%s: no htmx-config meta in %s", name, out)
		}
		var cfg struct {
			ResponseHandling []struct {
				Code         string `json:"code"`
				Swap         bool   `json:"swap"`
				Error        bool   `json:"error"`
				Target       string `json:"target"`
				SwapOverride string `json:"swapOverride"`
			} `json:"responseHandling"`
		}
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &cfg); err != nil {
			t.Fatalf("%s: htmx-config is not valid JSON: %v", name, err)
		}
		var found bool
		for _, r := range cfg.ResponseHandling {
			if r.Code == "[45].." {
				found = r.Swap && r.Error && r.Target == "#toast-region" && r.SwapOverride == "innerHTML"
			}
		}
		if !found {
			t.Errorf("%s: htmx-config = %+v, want 4xx/5xx swapped (error) into #toast-region innerHTML", name, cfg)
		}

		for _, want := range []string{
			`id="toast-region" popover="manual"`,
			`id="toast-template"`,
			`/static/dist/js/htmx-errors/pitha-htmx-errors.js`,
			// pitha-modal closes every `<dialog data-modal>` on a backdrop
			// click, including the shared #confirm-dialog on every page.
			`/static/dist/js/modal/pitha-modal.js`,
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output lacks %q", name, want)
			}
		}
	}
}

// htmx's dynamic code execution (`hx-on*`, trigger filters, `js:` values and
// `<script>` in swapped HTML) is unused and must stay disabled in both
// shells, and its inline indicator `<style>` (blocked by the CSP) must not be
// injected; `selfRequestsOnly` must not be turned off, and the
// responseHandling wiring must survive.
func TestShells_DisableHTMXDynamicExecution(t *testing.T) {
	for name, page := range map[string]templ.Component{
		"Shell":      layout.Shell("t", organisms.NavNone),
		"SetupShell": layout.SetupShell("t"),
	} {
		m := htmxConfigRe.FindStringSubmatch(render(t, page))
		if m == nil {
			t.Fatalf("%s: no htmx-config meta", name)
		}
		var cfg map[string]any
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &cfg); err != nil {
			t.Fatalf("%s: htmx-config is not valid JSON: %v", name, err)
		}
		for _, key := range []string{"allowEval", "allowScriptTags", "includeIndicatorStyles"} {
			if v, ok := cfg[key]; !ok || v != false {
				t.Errorf("%s: htmx-config %s = %v (present=%v), want false", name, key, v, ok)
			}
		}
		if v, ok := cfg["selfRequestsOnly"]; ok && v != true {
			t.Errorf("%s: htmx-config selfRequestsOnly = %v, want true (or unset)", name, v)
		}
		if rh, ok := cfg["responseHandling"].([]any); !ok || len(rh) == 0 {
			t.Errorf("%s: htmx-config lost responseHandling: %v", name, cfg["responseHandling"])
		}
	}
}

// Every page shows the running build's version in the header and links it
// to Settings' アップデート section, but the header never carries the
// update-check button (a check that finds an installer restarts the app).
func TestShell_HeaderShowsVersionLinkedToSettingsUpdatePanel(t *testing.T) {
	original := version.Version
	version.Version = "v1.2.3"
	t.Cleanup(func() { version.Version = original })

	out := render(t, layout.Shell("t", organisms.NavNone))

	if !regexp.MustCompile(`<a[^>]*id="header-version"[^>]*href="/settings/maintenance#update-panel"[^>]*>v1\.2\.3</a>`).MatchString(out) {
		t.Errorf("Shell header has no version link to /settings/maintenance#update-panel; body=%s", out)
	}
	if strings.Contains(out, "/system/update-check") {
		t.Errorf("Shell must not carry the update-check button; body=%s", out)
	}
}

// Every page shows the app logo (issue #238) in the header, linking to the
// app's start page, ahead of the nav without displacing the version /
// StatusDot / Kill Switch items that follow it.
func TestShell_HeaderShowsLogoBeforeNav(t *testing.T) {
	out := render(t, layout.Shell("t", organisms.NavNone))

	logoLink := regexp.MustCompile(`(?s)<a\b[^>]*\bid="header-logo"[^>]*>.*?</a>`).FindString(out)
	if logoLink == "" {
		t.Fatalf("Shell header has no #header-logo link; body=%s", out)
	}
	if !regexp.MustCompile(`\bhref="/"`).MatchString(logoLink) {
		t.Errorf("logo link must go to / (the Home screen, issue #896); link=%s", logoLink)
	}
	img := regexp.MustCompile(`<img\b[^>]*>`).FindString(logoLink)
	if !strings.Contains(img, `src="/static/img/logo-64.png"`) || !strings.Contains(img, `alt=""`) {
		t.Errorf("logo must be /static/img/logo-64.png with empty alt (the adjacent text names the app); img=%s", img)
	}
	if !strings.Contains(logoLink, "Pitha Trador") {
		t.Errorf("logo link must show the app name; link=%s", logoLink)
	}

	// Document order: logo, nav, then the justify-between items (version,
	// the StatusDot container, the Kill Switch panel) are all still there.
	last, lastName := -1, ""
	for _, marker := range []string{`id="header-logo"`, `<nav `, `id="header-version"`, `id="header-status"`, `<pitha-kill-switch-panel`} {
		at := strings.Index(out, marker)
		if at < 0 {
			t.Fatalf("Shell header lacks %s; body=%s", marker, out)
		}
		if at < last {
			t.Errorf("%s must come after %s in the header; body=%s", marker, lastName, out)
		}
		last, lastName = at, marker
	}
	if !regexp.MustCompile(`<nav\b[^>]*\baria-label="[^"]+"`).MatchString(out) {
		t.Errorf("header <nav> must carry an aria-label; body=%s", out)
	}
}

// The current page's nav link (and only it) carries aria-current="page"
// (issue #631); pages outside the nav (the error page) mark nothing.
func TestShell_NavMarksCurrentPage(t *testing.T) {
	anchor := regexp.MustCompile(`<a\b[^>]*\bhref="(/[a-z-]*)"[^>]*>`)
	tests := []struct {
		current organisms.NavItem
		want    string
	}{
		{organisms.NavHome, "/"},
		{organisms.NavScanner, "/scanner"},
		{organisms.NavOrderProposals, "/order-proposals"},
		{organisms.NavPerformance, "/performance"},
		{organisms.NavSettings, "/settings"},
		{organisms.NavNone, ""},
	}
	for _, tt := range tests {
		out := render(t, layout.Shell("t", tt.current))
		nav := regexp.MustCompile(`(?s)<nav\b.*?</nav>`).FindString(out)
		var marked []string
		for _, m := range anchor.FindAllStringSubmatch(nav, -1) {
			if strings.Contains(m[0], `aria-current="page"`) {
				marked = append(marked, m[1])
			}
		}
		switch {
		case tt.want == "" && len(marked) != 0:
			t.Errorf("current=%q: marked %v, want none", tt.current, marked)
		case tt.want != "" && (len(marked) != 1 || marked[0] != tt.want):
			t.Errorf("current=%q: marked %v, want only %s; nav=%s", tt.current, marked, tt.want, nav)
		}
	}
}

// The menu is ホーム／候補銘柄／AIの注文提案／成績／(区切り)／設定 (issue #895),
// every label in Japanese, with the divider in front of 設定 only.
func TestShell_NavIsTheFiveEntriesWithDividerBeforeSettings(t *testing.T) {
	out := render(t, layout.Shell("t", organisms.NavNone))
	nav := regexp.MustCompile(`(?s)<nav\b.*?</nav>`).FindString(out)
	var hrefs, labels []string
	for _, m := range regexp.MustCompile(`<a\b[^>]*\bhref="([^"]+)"[^>]*>([^<]*)</a>`).FindAllStringSubmatch(nav, -1) {
		hrefs, labels = append(hrefs, m[1]), append(labels, m[2])
	}
	if want := []string{"/", "/scanner", "/order-proposals", "/performance", "/settings"}; strings.Join(hrefs, " ") != strings.Join(want, " ") {
		t.Errorf("nav hrefs = %v, want %v", hrefs, want)
	}
	if want := []string{"ホーム", "候補銘柄", "AIの注文提案", "成績", "設定"}; strings.Join(labels, " ") != strings.Join(want, " ") {
		t.Errorf("nav labels = %v, want %v", labels, want)
	}
	divider := strings.Index(nav, `data-testid="nav-separator"`)
	if n := strings.Count(nav, `data-testid="nav-separator"`); n != 1 {
		t.Errorf("nav has %d dividers, want 1; nav=%s", n, nav)
	}
	if divider < strings.Index(nav, `href="/performance"`) || divider > strings.Index(nav, `href="/settings"`) {
		t.Errorf("the divider must sit between 成績 and 設定; nav=%s", nav)
	}
	if strings.Contains(nav, "管理") {
		t.Errorf("nav still has a standalone 管理 label; nav=%s", nav)
	}
}

// The banners that stacked under the header on every page are one badge
// container (issue #896): a collapsed-while-empty live region
// that links to Home.
func TestShell_HeaderHasTheAttentionBadgeInsteadOfBanners(t *testing.T) {
	out := render(t, layout.Shell("t", organisms.NavNone))
	tag := regexp.MustCompile(`(?s)<div\b[^>]*\bid="attention-badge"[^>]*>`).FindString(out)
	if tag == "" {
		t.Fatalf("no #attention-badge in header; body=%s", out)
	}
	for _, c := range []string{"empty:hidden", `hx-get="/home/attention-badge"`} {
		if !strings.Contains(tag, c) {
			t.Errorf("#attention-badge lacks %s: %s", c, tag)
		}
	}
	for _, id := range []string{"config-banner", "update-banner", "marketdata-banner", "daily-halt-banner", "health-alert-banner"} {
		if strings.Contains(out, `id="`+id+`"`) {
			t.Errorf("#%s must no longer be stacked in the header", id)
		}
	}
}

// The Home page is the one page whose header shows no badge: it lists the
// alerts in full itself.
func TestShell_HomeHeaderHasNoBadgeAndMarksHome(t *testing.T) {
	out := render(t, layout.Shell("t", organisms.NavHome))
	if strings.Contains(out, "attention-badge") {
		t.Errorf("the Home header must not carry the badge; body=%s", out)
	}
	if !regexp.MustCompile(`<a[^>]*href="/"[^>]*aria-current="page"[^>]*>ホーム</a>`).MatchString(out) {
		t.Errorf("ホーム is not marked current on Home; body=%s", out)
	}
}

// Both shells apply the saved Light / Dark choice before the stylesheet paints
// (a classic blocking script: a module would flash the wrong theme) and load
// the switch's script; only Shell, which has the Header, carries the switch
// (issue #978).
func TestShells_ApplyTheSavedThemeBeforePaint(t *testing.T) {
	for name, page := range map[string]templ.Component{
		"Shell":      layout.Shell("t", organisms.NavNone),
		"SetupShell": layout.SetupShell("t"),
	} {
		out := render(t, page)
		init := strings.Index(out, `<script src="/static/vendor/theme-init.js"></script>`)
		css := strings.Index(out, `href="/static/dist/css/app.css"`)
		if init < 0 || css < 0 || init > css {
			t.Errorf("%s: theme-init.js (at %d) must be a classic <script> before app.css (at %d)", name, init, css)
		}
		if !strings.Contains(out, `/static/dist/js/theme-toggle/pitha-theme-toggle.js`) {
			t.Errorf("%s: output lacks the theme-toggle script", name)
		}
	}

	if out := render(t, layout.Shell("t", organisms.NavNone)); !strings.Contains(out, `data-testid="theme-toggle"`) {
		t.Errorf("Shell header has no theme switch; body=%s", out)
	}
	if out := render(t, layout.SetupShell("t")); strings.Contains(out, `data-testid="theme-toggle"`) {
		t.Errorf("SetupShell has no Header, so it must not render the theme switch; body=%s", out)
	}
}

// Printing is ink on bone with no chrome (brand-guide §8 / O9): the header (nav,
// version, theme switch, status), the Kill Switch panel and the toast region
// carry `print:hidden`, in both shells where they exist; the in-page tab bar
// is chrome too.
func TestShells_HideChromeWhenPrinting(t *testing.T) {
	shell := render(t, layout.Shell("t", organisms.NavNone))
	for name, re := range map[string]*regexp.Regexp{
		"header":                  regexp.MustCompile(`<header\b[^>]*\bclass="[^"]*\bprint:hidden\b`),
		"#toast-region":           regexp.MustCompile(`<div\b[^>]*\bid="toast-region"[^>]*\bclass="[^"]*\bprint:hidden\b`),
		"pitha-kill-switch-panel": regexp.MustCompile(`<pitha-kill-switch-panel\b[^>]*\bclass="print:hidden"`),
	} {
		if !re.MatchString(shell) {
			t.Errorf("Shell: %s lacks print:hidden; body=%s", name, shell)
		}
	}
	tabNav := render(t, molecules.TabNav("t", []molecules.Tab{{Label: "a", Href: "/a", Current: true}}))
	if !regexp.MustCompile(`<nav\b[^>]*\bclass="[^"]*\bprint:hidden\b`).MatchString(tabNav) {
		t.Errorf("TabNav lacks print:hidden; body=%s", tabNav)
	}
	setup := render(t, layout.SetupShell("t"))
	if !regexp.MustCompile(`<div\b[^>]*\bid="toast-region"[^>]*\bclass="[^"]*\bprint:hidden\b`).MatchString(setup) {
		t.Errorf("SetupShell: #toast-region lacks print:hidden; body=%s", setup)
	}
}
