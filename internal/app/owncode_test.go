package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/plugintest"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"

	shortlink "github.com/brf-tech/filex-shortlink"
	"github.com/brf-tech/filex-shortlink/internal/app"
)

// filex-shortlink#1 (@jjaard): a code of one's own for "Get short link", and
// the options that change without setting the app up again.

func (r *rig) shortenAs(t *testing.T, actor wire.Actor, target wire.ShortenTarget, existing bool, code string) *wire.ShortenOutput {
	t.Helper()
	out, err := r.h.Shorten(&wire.ShortenInput{Target: target, Existing: existing, Code: code, Bases: bases, Actor: &actor})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var (
	// A person with "Choose a code by hand" and NOT "Shorten any address":
	// the share dialog's field needs only the former.
	chooser = wire.Actor{ID: 11, Role: "user", Permissions: []string{app.PermUse, app.PermAliases}}
	plain   = wire.Actor{ID: 12, Role: "user", Permissions: []string{app.PermUse}}
)

// The share dialog's field: offered (OwnCode on the Existing ask) to a person
// the settings and the permission allow, and what is typed is the code.
func TestShorten_ACodeOfOnesOwn(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.h.Host.SetSetting(app.SettingAliases, "true")
	r.h.Host.SetLinkLive("tokA", true)

	if out := r.shortenAs(t, plain, share("tokA"), true, ""); out.OwnCode || out.URL != "" {
		t.Fatalf("without the permission: %+v", out)
	}
	ask := r.shortenAs(t, chooser, share("tokA"), true, "")
	if !ask.OwnCode || ask.URL != "" || ask.Error != nil {
		t.Fatalf("the Existing ask does not offer the field: %+v", ask)
	}
	made := r.shortenAs(t, chooser, share("tokA"), false, "offer")
	if made.URL != "https://l.example.com/offer" || made.Error != nil {
		t.Fatalf("own code: %+v", made)
	}
	if out := r.visit(t, "offer", true); out.Redirect != "https://fm.example.com/s/tokA" {
		t.Fatalf("visit: %+v", out)
	}
	// One short address per link: asked again, with another code or none,
	// the one it has.
	if again := r.shortenAs(t, chooser, share("tokA"), false, "other"); again.URL != made.URL {
		t.Fatalf("asked again: %+v", again)
	}
	if ex := r.shortenAs(t, chooser, share("tokA"), true, ""); ex.URL != made.URL {
		t.Fatalf("existing: %+v", ex)
	}

	// Refusals are the app's sentences, in both languages.
	r.h.Host.SetLinkLive("tokB", true)
	for _, tc := range []struct {
		who  wire.Actor
		code string
		want string
	}{
		{chooser, "offer", "That code is taken."},
		{chooser, "a/b", "A code of at least 3"},
		{chooser, "ab", "A code of at least 3"},
		{chooser, "robots.txt", "A code of at least 3"},
		{plain, "mine", "You may not choose codes by hand."},
	} {
		out := r.shortenAs(t, tc.who, share("tokB"), false, tc.code)
		if out.URL != "" || !strings.HasPrefix(out.Error["en"], tc.want) || out.Error["tr"] == "" {
			t.Fatalf("code %q: %+v", tc.code, out)
		}
	}
	// Left empty, the rule's code, as before.
	if out := r.shortenAs(t, chooser, share("tokB"), false, ""); len(path(t, out.URL)) != 9 {
		t.Fatalf("no code typed: %+v", out)
	}
}

// Codes by hand OFF: nobody is offered the field, and a code sent anyway is
// refused, permission or not.
func TestShorten_NoCodeWhenTheSettingsSayNo(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.h.Host.SetLinkLive("tokA", true)
	if out := r.shortenAs(t, chooser, share("tokA"), true, ""); out.OwnCode {
		t.Fatal("offered with codes by hand unanswered on a new setup")
	}
	r.h.Host.SetSetting(app.SettingAliases, "false")
	if out := r.shortenAs(t, chooser, share("tokA"), false, "offer"); out.URL != "" || out.Error["en"] != "You may not choose codes by hand." {
		t.Fatalf("a code with codes by hand off: %+v", out)
	}
}

// The three options change in the settings: no new setup, no link lost.
// The lifetime is a NEW link's; a link keeps the end it was made with.
func TestSettings_ChangeWithoutSetupAndKeepEveryLink(t *testing.T) {
	r := newRig(t)
	r.configure(t, app.DefaultConfig())
	r.h.Host.SetLinkLive("old", true)
	r.h.Host.SetLinkLive("new", true)
	old := r.shorten(t, share("old"), false).URL

	r.h.Host.SetSetting(app.SettingLifetime, "30")
	r.h.Host.SetSetting(app.SettingOutside, "true")
	r.h.Host.SetSetting(app.SettingAliases, "true")
	fresh := r.shorten(t, share("new"), false).URL

	// Other addresses: the section and its code field follow the settings.
	r.h.Actor = wire.Actor{ID: 9, Role: "user", Permissions: []string{app.PermUse, app.PermOutside, app.PermAliases}}
	s := open(t, r.h, "shorten")
	if s.Section != "shorten" {
		t.Fatalf("outside on: section %s", s.Section)
	}
	plugintest.CheckSurface(t, shortlink.Manifest(), s)
	alias := false
	for _, f := range plugintest.FieldsOf(plugintest.Forms(s)[0]) {
		alias = alias || f.Key == "alias"
	}
	if !alias {
		t.Fatal("codes by hand on: no code field on the page")
	}
	r.h.Host.SetSetting(app.SettingOutside, "false")
	if s := open(t, r.h, "shorten"); s.Section != "mine" || hasSection(s, "shorten") {
		t.Fatalf("outside off: %s %v", s.Section, s.Sections)
	}

	// 31 days on: the link made before the change has no end; the one after
	// it ended at 30 days.
	r.now = r.now.Add(31 * 24 * time.Hour)
	if out := r.visit(t, path(t, old), true); out.Redirect == "" {
		t.Fatalf("the link made before the lifetime changed ended: %+v", out)
	}
	isMiss(t, r.visit(t, path(t, fresh), true), "made with a 30-day lifetime")

	// Shortening back to no end lengthens nothing either.
	r.h.Host.SetSetting(app.SettingLifetime, "0")
	isMiss(t, r.visit(t, path(t, fresh), true), "the lifetime setting changed back")
}

// An upgrade from 0.1.0 changes nothing by itself: the answers its wizard
// saved hold for every setting not answered yet, and an answer overrides.
func TestSettings_TheFirstSetupsAnswersHoldUntilAnswered(t *testing.T) {
	r := newRig(t)
	c := app.DefaultConfig()
	c.Aliases, c.Outside, c.LifetimeDays = true, true, 90
	r.configure(t, c)
	r.h.Host.SetLinkLive("tokA", true)
	r.h.Host.SetLinkLive("tokB", true)

	if out := r.shortenAs(t, chooser, share("tokA"), true, ""); !out.OwnCode {
		t.Fatal("the 0.1.0 wizard allowed codes by hand: the field is offered")
	}
	r.h.Actor = wire.Actor{ID: 9, Role: "user", Permissions: []string{app.PermUse, app.PermOutside}}
	if s := open(t, r.h, "shorten"); s.Section != "shorten" {
		t.Fatal("the 0.1.0 wizard allowed other addresses: the section is there")
	}
	r.shorten(t, share("tokA"), false)
	r.now = r.now.Add(91 * 24 * time.Hour)
	if r.shortenAs(t, plain, share("tokA"), true, "").URL != "" {
		t.Fatal("the 0.1.0 lifetime (90 days) did not hold")
	}

	r.h.Host.SetSetting(app.SettingAliases, "false")
	r.h.Host.SetSetting(app.SettingOutside, "false")
	r.h.Host.SetSetting(app.SettingLifetime, "0")
	if out := r.shortenAs(t, chooser, share("tokB"), true, ""); out.OwnCode {
		t.Fatal("the setting said no, the 0.1.0 answer still held")
	}
	if s := open(t, r.h, "shorten"); s.Section != "mine" {
		t.Fatal("other addresses off in the settings, the section still there")
	}
	made := r.shorten(t, share("tokB"), false).URL
	r.now = r.now.Add(400 * 24 * time.Hour)
	if out := r.visit(t, path(t, made), true); out.Redirect == "" {
		t.Fatal("no end in the settings, the 0.1.0 lifetime still applied")
	}
	// A value the manifest does not offer leaves the answer underneath.
	if got := c.WithSettings(map[string]string{app.SettingLifetime: "7"}).LifetimeDays; got != 90 {
		t.Fatalf("an unknown lifetime replaced the answer: %d", got)
	}
}

// The settings the manifest declares are the three WithSettings reads, with
// no default (an unanswered setting must be ABSENT for the 0.1.0 answer to
// hold) and every offered value one WithSettings takes.
func TestSettings_TheManifestDeclaresWhatTheAppReads(t *testing.T) {
	m := shortlink.Manifest()
	got := map[string]wire.Field{}
	for _, f := range m.Settings {
		got[f.Key] = f
	}
	if len(got) != 3 {
		t.Fatalf("settings %v", got)
	}
	for _, key := range []string{app.SettingAliases, app.SettingOutside, app.SettingLifetime} {
		f, ok := got[key]
		if !ok {
			t.Fatalf("no %q setting", key)
		}
		if f.Default != nil || f.Required || f.Secret {
			t.Fatalf("%s: a default, required or secret setting: %+v", key, f)
		}
		if f.I18n == nil || f.I18n.Label["tr"] == "" || f.I18n.Help["tr"] == "" {
			t.Fatalf("%s: not in both languages", key)
		}
		if len(f.Options) == 0 {
			t.Fatalf("%s: no options (a bool without them is a switch, which cannot say unanswered)", key)
		}
		for _, o := range f.Options {
			base := app.Config{LifetimeDays: -1}
			after := base.WithSettings(map[string]string{key: o.Value})
			if after == base && !(key != app.SettingLifetime && o.Value == "false") {
				t.Fatalf("%s: the option %q changes nothing", key, o.Value)
			}
		}
	}
}
