package app_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/plugintest"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"

	shortlink "github.com/brf-tech/filex-shortlink"
	"github.com/brf-tech/filex-shortlink/internal/app"
)

// The app against plugintest's fake filex: its data with the real host's
// rules (the tenant scope it cannot leave, conditional writes, a visit that
// only reads and counts) and its answers checked the way filex checks them.

type rig struct {
	h   *plugintest.Harness
	now time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{now: time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)}
	m := shortlink.Manifest()
	r.h = plugintest.NewFor(m, func(host *plugintest.Host) *pluginkit.Plugin {
		a := app.New(host, m)
		a.SetClock(func() time.Time { return r.now })
		return a.Plugin()
	})
	return r
}

var bases = []wire.RouteBase{{ID: 1, URL: "https://fm.example.com/l"}, {ID: 2, URL: "https://l.example.com", Default: true}}

// configure saves a finished setup directly (the wizard has its own tests).
func (r *rig) configure(t *testing.T, c app.Config) {
	t.Helper()
	c.Done = true
	if err := c.Check(); err != nil {
		t.Fatalf("test config refused: %v", err)
	}
	b, _ := json.Marshal(c)
	r.h.Host.EnterScreen()
	if _, err := r.h.Host.DataPut(wire.DataApp, "config", string(b), pluginkit.DataPutOptions{}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) shorten(t *testing.T, target wire.ShortenTarget, existing bool) *wire.ShortenOutput {
	t.Helper()
	out, err := r.h.Shorten(&wire.ShortenInput{Target: target, Existing: existing, Bases: bases})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func share(link string) wire.ShortenTarget {
	return wire.ShortenTarget{Kind: wire.ShortenShare, URL: "https://fm.example.com/s/" + link, Link: link, Name: "contract.pdf"}
}

// path is what a visit to a short address hands `route`: what follows the base.
func path(t *testing.T, short string) string {
	t.Helper()
	for _, b := range bases {
		if p, ok := strings.CutPrefix(short, b.URL+"/"); ok {
			return p
		}
	}
	t.Fatalf("%s is on no base", short)
	return ""
}

func (r *rig) visit(t *testing.T, p string, countable bool) *wire.RouteOutput {
	t.Helper()
	out, err := r.h.Route(&wire.RouteInput{Route: "go", Base: bases[1], Path: p, Countable: countable})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (r *rig) clicks(t *testing.T, short string) int {
	t.Helper()
	code, _ := shortcode.DecodeSegment(path(t, short))
	raw, _, found, err := r.h.Host.DataGet(wire.DataTenant, "n/"+shortcode.Key(code))
	if err != nil || !found {
		return 0
	}
	var n int
	_ = json.Unmarshal([]byte(raw), &n)
	return n
}

func isMiss(t *testing.T, out *wire.RouteOutput, why string) {
	t.Helper()
	b, _ := json.Marshal(out)
	if string(b) != `{"miss":true}` {
		t.Fatalf("%s: %s, want the one miss", why, b)
	}
}

// ── shorten ────────────────────────────────────────────────────────────────

func TestShorten_OneShortAddressPerLink(t *testing.T) {
	r := newRig(t)
	if out := r.shorten(t, share("tokA"), false); out.URL != "" || out.Error["en"] == "" || out.Error["tr"] == "" {
		t.Fatalf("before setup: %+v", out)
	}
	r.configure(t, app.DefaultConfig())
	if out := r.shorten(t, share("tokA"), true); out.URL != "" || out.Error != nil {
		t.Fatalf("existing, none yet: %+v", out)
	}
	before := len(r.h.Host.DataKeys(wire.DataTenant))
	r.shorten(t, share("tokB"), true)
	if len(r.h.Host.DataKeys(wire.DataTenant)) != before {
		t.Fatal("asking for an existing short address made something")
	}
	first := r.shorten(t, share("tokA"), false)
	if !strings.HasPrefix(first.URL, "https://l.example.com/") {
		t.Fatalf("not on the default base: %s", first.URL)
	}
	if code := path(t, first.URL); len(code) != 9 {
		t.Fatalf("code %q: the default rule is 9 symbols", code)
	}
	if again := r.shorten(t, share("tokA"), false); again.URL != first.URL {
		t.Fatalf("asked again: %s, then %s", first.URL, again.URL)
	}
	if ex := r.shorten(t, share("tokA"), true); ex.URL != first.URL {
		t.Fatalf("existing: %s", ex.URL)
	}
	if other := r.shorten(t, share("tokC"), false); other.URL == first.URL {
		t.Fatal("another link got the same code")
	}
}

func TestShorten_RefusesWhatIsNoWebAddress(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	out := r.shorten(t, wire.ShortenTarget{Kind: wire.ShortenUpload, URL: "javascript:alert(1)"}, false)
	if out.URL != "" || out.Error["en"] == "" {
		t.Fatalf("%+v", out)
	}
}

// One tenant's code is never found at another tenant's address: the host
// decides the tenant scope, and the app looks only there.
func TestTenants_DoNotSeeEachOthersCodes(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.h.Host.SetLinkLive("tokA", true)
	r.h.Host.Tenant = 1
	short := r.shorten(t, share("tokA"), false).URL
	r.h.Host.Tenant = 2
	isMiss(t, r.visit(t, path(t, short), true), "another tenant")
	if out := r.shorten(t, share("tokA"), true); out.URL != "" {
		t.Fatalf("tenant 2 sees tenant 1's short address: %s", out.URL)
	}
	r.h.Host.Tenant = 1
	if out := r.visit(t, path(t, short), true); out.Redirect != "https://fm.example.com/s/tokA" {
		t.Fatalf("own tenant: %+v", out)
	}
}

// ── route ──────────────────────────────────────────────────────────────────

func TestRoute_RedirectsAndCountsPeopleOnly(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.h.Host.SetLinkLive("tokA", true)
	short := r.shorten(t, share("tokA"), false).URL
	p := path(t, short)
	if out := r.visit(t, p, false); out.Redirect != "https://fm.example.com/s/tokA" {
		t.Fatalf("a preview bot's visit: %+v", out)
	}
	if n := r.clicks(t, short); n != 0 {
		t.Fatalf("a visit filex did not count was counted: %d", n)
	}
	r.visit(t, p, true)
	r.visit(t, p, true)
	if n := r.clicks(t, short); n != 2 {
		t.Fatalf("clicks %d, want 2", n)
	}
}

func TestRoute_PreviewSaysWhereItGoes(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.h.Host.SetLinkLive("tokSecret", true)
	short := r.shorten(t, share("tokSecret"), false).URL
	for _, p := range []string{path(t, short) + "+", path(t, short) + "%2B", path(t, short) + "%2b"} {
		out := r.visit(t, p, true)
		if out.Page == nil || out.Redirect != "" {
			t.Fatalf("%s: %+v", p, out)
		}
		b, _ := json.Marshal(out.Page.Text)
		if strings.Contains(string(b), "tokSecret") || !strings.Contains(string(b), "contract.pdf") {
			t.Fatalf("the preview names %s", b)
		}
		plugintest.CheckLanguages(t, shortlink.Manifest(), &wire.Surface{Title: out.Page.Title, Nodes: []wire.Node{{Type: "text", Props: map[string]any{"text": out.Page.LinkLabel}}}})
	}
	if n := r.clicks(t, short); n != 0 {
		t.Fatalf("a preview counted %d clicks", n)
	}
}

// Every way a code leads nowhere is the same miss.
func TestRoute_EveryMissIsTheSame(t *testing.T) {
	r := newRig(t)
	c := app.DefaultConfig()
	c.LifetimeDays = 30
	r.configure(t, c)
	r.h.Host.SetLinkLive("live", true)
	r.h.Host.SetLinkLive("ended", true)
	r.h.Host.SetLinkLive("off", true)
	live := r.shorten(t, share("live"), false).URL
	ended := r.shorten(t, share("ended"), false).URL
	off := r.shorten(t, share("off"), false).URL

	isMiss(t, r.visit(t, "zzzzzzzzz", true), "never made")
	isMiss(t, r.visit(t, "a/b", true), "two segments")
	isMiss(t, r.visit(t, "%zz", true), "not an escape")
	isMiss(t, r.visit(t, "", true), "empty")

	r.h.Host.SetLinkLive("ended", false)
	isMiss(t, r.visit(t, path(t, ended), true), "its filex link ended")

	key := keyOf(t, off)
	r.h.Host.EnterScreen()
	if _, err := r.h.View(app.ViewLinks, actionEvent(r.h, "off", key)); err != nil {
		t.Fatal(err)
	}
	isMiss(t, r.visit(t, path(t, off), true), "switched off")

	if out := r.visit(t, path(t, live), true); out.Redirect == "" {
		t.Fatalf("live: %+v", out)
	}
	r.now = r.now.Add(31 * 24 * time.Hour)
	isMiss(t, r.visit(t, path(t, live), true), "expired")
}

func keyOf(t *testing.T, short string) string {
	t.Helper()
	code, _ := shortcode.DecodeSegment(path(t, short))
	c, _ := shortcode.Canonical(code, true)
	return shortcode.Key(c)
}

func actionEvent(h *plugintest.Harness, action, row string) *wire.ViewEventInput {
	ev := h.Event("action")
	ev.ActionID = action
	ev.Data = map[string]any{"row_id": row}
	return ev
}

func TestRoute_EmojiCodesTravelPercentEncoded(t *testing.T) {
	r := newRig(t)
	c := app.DefaultConfig()
	c.Alphabet, c.Length = shortcode.PresetEmoji, 5
	r.configure(t, c)
	r.h.Host.SetLinkLive("tokE", true)
	short := r.shorten(t, share("tokE"), false).URL
	for _, ch := range short {
		if ch > 0x7e {
			t.Fatalf("the short address is not ASCII: %s", short)
		}
	}
	p := path(t, short)
	if out := r.visit(t, p, true); out.Redirect == "" {
		t.Fatalf("escaped: %+v", out)
	}
	if out := r.visit(t, strings.ToLower(p), true); out.Redirect == "" {
		t.Fatalf("lower-case escapes: %+v", out)
	}
	// A chat added U+FE0F after each emoji, then encoded the address again.
	code, _ := shortcode.DecodeSegment(p)
	var withVS strings.Builder
	for _, ch := range code {
		withVS.WriteRune(ch)
		withVS.WriteRune(0xFE0F)
	}
	if out := r.visit(t, url.PathEscape(withVS.String()), true); out.Redirect == "" {
		t.Fatalf("with selectors: %+v", out)
	}
}

func TestRoute_CaseInsensitiveRule(t *testing.T) {
	r := newRig(t)
	c := app.DefaultConfig()
	c.CaseSensitive, c.Length = false, 10
	r.configure(t, c)
	r.h.Host.SetLinkLive("tokI", true)
	short := r.shorten(t, share("tokI"), false).URL
	p := path(t, short)
	if p != strings.ToLower(p) {
		t.Fatalf("a case-insensitive rule drew %q", p)
	}
	if out := r.visit(t, strings.ToUpper(p), true); out.Redirect == "" {
		t.Fatalf("upper case: %+v", out)
	}
}

// ── the Short links page ───────────────────────────────────────────────────

func TestLinks_ShortenAnAddressNeedsSetupAndPermission(t *testing.T) {
	r := newRig(t)
	c := app.DefaultConfig()
	c.Outside, c.Aliases = true, true
	r.configure(t, c)

	// Without the permission: no section, and a submit lands on My links.
	r.h.Actor = wire.Actor{ID: 7, Role: "user", Permissions: []string{"use"}}
	s := open(t, r.h, "shorten")
	if s.Section != "mine" || hasSection(s, "shorten") {
		t.Fatalf("offered without the permission: %s %v", s.Section, s.Sections)
	}
	plugintest.CheckSurface(t, shortlink.Manifest(), s)
	plugintest.CheckLanguages(t, shortlink.Manifest(), s)

	r.h.Actor = wire.Actor{ID: 8, Role: "user", Permissions: []string{"use", "outside"}}
	s = open(t, r.h, "shorten")
	if s.Section != "shorten" {
		t.Fatalf("section %s", s.Section)
	}
	for _, f := range plugintest.FieldsOf(plugintest.Forms(s)[0]) {
		if f.Key == "alias" {
			t.Fatal("an alias offered without the aliases permission")
		}
	}
	// No address for the route yet: a sentence, not a link.
	none := pressShorten(t, r.h, s, map[string]any{"address": "https://example.org/x"})
	if !strings.Contains(none.Errors["address"]["en"], "no address yet") || none.Errors["address"]["tr"] == "" {
		t.Fatalf("without bases: %+v", none.Errors)
	}
	// filex hands every screen the route's addresses (CallContext.Routes).
	r.h.Routes = map[string][]wire.RouteBase{app.RouteGo: bases}
	bad := pressShorten(t, r.h, s, map[string]any{"address": "javascript:alert(1)"})
	if bad.Errors["address"]["en"] == "" {
		t.Fatalf("a javascript: address accepted: %+v", bad.Errors)
	}
	ok := pressShorten(t, r.h, s, map[string]any{"address": "https://example.org/a/long/page?x=1"})
	if ok.Toast["en"] == "" || len(ok.Errors) > 0 {
		t.Fatalf("not made: %+v", ok)
	}
	short := strings.TrimPrefix(ok.Toast["en"], "Short link made: ")
	if !strings.HasPrefix(short, "https://l.example.com/") {
		t.Fatalf("not on the default base: %s", short)
	}
	if out := r.visit(t, path(t, short), true); out.Redirect != "https://example.org/a/long/page?x=1" {
		t.Fatalf("visit: %+v", out)
	}
	mine := open(t, r.h, "mine")
	if rows := listRows(mine); len(rows) != 1 {
		t.Fatalf("my links: %d rows", len(rows))
	}
	plugintest.CheckSurface(t, shortlink.Manifest(), mine)

	// An alias, with the permission.
	r.h.Actor = wire.Actor{ID: 9, Role: "user", Permissions: []string{"use", "outside", "aliases"}}
	s = open(t, r.h, "shorten")
	made := pressShorten(t, r.h, s, map[string]any{"address": "https://example.org/offer", "alias": "Offer-2026"})
	if len(made.Errors) > 0 {
		t.Fatalf("alias: %+v", made.Errors)
	}
	if out := r.visit(t, "Offer-2026", true); out.Redirect != "https://example.org/offer" {
		t.Fatalf("alias visit: %+v", out)
	}
	taken := pressShorten(t, r.h, s, map[string]any{"address": "https://example.org/other", "alias": "Offer-2026"})
	if taken.Errors["alias"]["en"] == "" {
		t.Fatal("a taken alias was given out again")
	}
}

// Every link of the tenant is for the people holding the app's own
// `manage` permission (administrators by default), decided by the
// permission and never by a role name.
func TestLinks_EveryLinkNeedsManage(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.shorten(t, share("tokA"), false)
	r.h.Actor = wire.Actor{ID: 7, Role: "user", Permissions: []string{"use"}}
	if s := open(t, r.h, "all"); s.Section != "mine" || hasSection(s, "all") {
		t.Fatal("every link shown to a user")
	}
	if rows := listRows(open(t, r.h, "mine")); len(rows) != 0 {
		t.Fatalf("a user sees %d links of somebody else", len(rows))
	}
	// A role alone opens nothing: an administrator holds the permission
	// because filex hands it every one.
	r.h.Actor = wire.Actor{ID: 3, Role: "admin"}
	if s := open(t, r.h, "all"); s.Section != "mine" {
		t.Fatal("every link opened by a role name, without the permission")
	}
	r.h.Actor = wire.Actor{ID: 3, Role: "user", Permissions: []string{"use", "manage"}}
	s := open(t, r.h, "all")
	if s.Section != "all" || len(listRows(s)) != 1 {
		t.Fatalf("admin: %s %d", s.Section, len(listRows(s)))
	}
	plugintest.CheckSurface(t, shortlink.Manifest(), s)
	plugintest.CheckLanguages(t, shortlink.Manifest(), s)
}

// press2 presses the Shorten button of the page's form.
func pressShorten(t *testing.T, h *plugintest.Harness, s *wire.Surface, values map[string]any) *wire.Surface {
	t.Helper()
	out, err := h.Press(app.ViewLinks, s, "shorten", values)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func open(t *testing.T, h *plugintest.Harness, section string) *wire.Surface {
	t.Helper()
	ev := h.Event("open")
	ev.Data = map[string]any{"section": section}
	s, err := h.View(app.ViewLinks, ev)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func hasSection(s *wire.Surface, id string) bool {
	for _, sec := range s.Sections {
		if sec.ID == id {
			return true
		}
	}
	return false
}

func listRows(s *wire.Surface) []any {
	for _, n := range s.Nodes {
		if n.Type == "list" {
			b, _ := json.Marshal(n.Props["rows"])
			var rows []any
			_ = json.Unmarshal(b, &rows)
			return rows
		}
	}
	return nil
}

// ── reset ──────────────────────────────────────────────────────────────────

func TestReset_EmptiesTheData(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.shorten(t, share("tokA"), false)
	if len(r.h.Host.DataKeys(wire.DataTenant)) == 0 || len(r.h.Host.DataKeys(wire.DataApp)) == 0 {
		t.Fatal("nothing to erase")
	}
	if err := r.h.Reset(false); err != nil {
		t.Fatal(err)
	}
	if len(r.h.Host.DataKeys(wire.DataTenant))+len(r.h.Host.DataKeys(wire.DataApp)) != 0 {
		t.Fatal("data left after reset")
	}
	if out := r.shorten(t, share("tokA"), false); out.URL != "" {
		t.Fatal("shortening after reset, before a new setup")
	}
}
