package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/plugintest"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"

	shortlink "github.com/brf-tech/filex-shortlink"
	"github.com/brf-tech/filex-shortlink/internal/app"
)

func step(s *wire.Surface) string {
	st, _ := s.State["step"].(string)
	return st
}

func check(t *testing.T, s *wire.Surface) {
	t.Helper()
	plugintest.CheckSurface(t, shortlink.Manifest(), s)
	plugintest.CheckLanguages(t, shortlink.Manifest(), s)
}

func press(t *testing.T, h *plugintest.Harness, s *wire.Surface, button string, values map[string]any) *wire.Surface {
	t.Helper()
	out, err := h.Press(app.ViewSetup, s, button, values)
	if err != nil {
		t.Fatalf("%s on %s: %v", button, step(s), err)
	}
	return out
}

func texts(s *wire.Surface) string {
	b, _ := json.Marshal(s.Nodes)
	return string(b)
}

// The defaults walk to the end, every step drawable and in both languages,
// and the last one saves the rule.
func TestSetup_TheDefaultsWalkToTheEnd(t *testing.T) {
	r := newRig(t)
	s, err := r.h.Open(app.ViewSetup)
	if err != nil {
		t.Fatal(err)
	}
	plugintest.Golden(t, "setup-alphabet", s)
	var seen []string
	for i := 0; i < 12 && !s.Done; i++ {
		check(t, s)
		seen = append(seen, step(s))
		s = press(t, r.h, s, "next", nil)
	}
	if !s.Done {
		t.Fatalf("not done after %v", seen)
	}
	// The code rule only: codes by hand, other addresses and the lifetime
	// are settings since 0.2.0 (filex-shortlink#1).
	want := "alphabet case length strength summary"
	if got := strings.Join(seen, " "); got != want {
		t.Fatalf("steps %q, want %q", got, want)
	}
	raw, _, found, _ := r.h.Host.DataGet(wire.DataApp, "config")
	if !found {
		t.Fatal("the rule was not saved")
	}
	var c app.Config
	_ = json.Unmarshal([]byte(raw), &c)
	if !c.Done || c.Alphabet != shortcode.PresetAlnum || !c.CaseSensitive || c.Length != 9 || c.Outside || c.Aliases || c.LifetimeDays != 0 {
		t.Fatalf("saved %+v", c)
	}
	if !strings.Contains(texts(s), "the app's settings") || !strings.Contains(texts(s), "uygulamanın ayarlarıdır") {
		t.Fatalf("the last page does not say where the options went: %s", texts(s))
	}
	r.h.Host.SetLinkLive("tokA", true)
	if out := r.shorten(t, share("tokA"), false); out.URL == "" {
		t.Fatalf("the saved rule does not shorten: %+v", out)
	}
}

// A rule under the floor stops at the strength step: Next is off, the step
// says why and the shortest length that passes, and Back goes to the length.
func TestSetup_AWeakRuleCannotGoOn(t *testing.T) {
	r := newRig(t)
	s, _ := r.h.Open(app.ViewSetup)
	s = press(t, r.h, s, "next", map[string]any{"alphabet": shortcode.PresetDigits})
	if step(s) != "length" {
		t.Fatalf("digits have no letters: the case step is skipped, got %s", step(s))
	}
	s = press(t, r.h, s, "next", map[string]any{"length": 6, "expected_links": 1000})
	if step(s) != "strength" {
		t.Fatalf("step %s", step(s))
	}
	check(t, s)
	plugintest.Golden(t, "setup-strength-weak", s)
	if !strings.Contains(texts(s), "at least 14 symbols") || !strings.Contains(texts(s), "en az 14 sembol") {
		t.Fatalf("the step does not name the shortest length: %s", texts(s))
	}
	if _, err := r.h.Press(app.ViewSetup, s, "next", nil); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Next on a weak rule: %v", err)
	}
	back := press(t, r.h, s, "back", nil)
	if step(back) != "length" {
		t.Fatalf("back to %s", step(back))
	}
	s = press(t, r.h, back, "next", map[string]any{"length": 14, "expected_links": 1000})
	if step(s) != "strength" || strings.Contains(texts(s), "under the floor") {
		t.Fatalf("14 digits: %s %s", step(s), texts(s))
	}
	if next := press(t, r.h, s, "next", nil); step(next) != "summary" {
		t.Fatalf("after strength: %s", step(next))
	}
}

func TestSetup_CustomAlphabetErrorsAreShown(t *testing.T) {
	r := newRig(t)
	s, _ := r.h.Open(app.ViewSetup)
	bad := press(t, r.h, s, "next", map[string]any{"alphabet": shortcode.PresetCustom, "custom": "ab/"})
	if step(bad) != "alphabet" || bad.Errors["custom"]["en"] == "" || bad.Errors["custom"]["tr"] == "" {
		t.Fatalf("a slash in the set: %s %+v", step(bad), bad.Errors)
	}
	s = press(t, r.h, bad, "next", map[string]any{"alphabet": shortcode.PresetCustom, "custom": "aAbB"})
	if step(s) != "case" {
		t.Fatalf("a set with letters asks about case: %s", step(s))
	}
	clash := press(t, r.h, s, "next", map[string]any{"case_sensitive": false})
	if step(clash) != "case" || clash.Errors["case_sensitive"]["en"] == "" {
		t.Fatalf("a and A without case: %s %+v", step(clash), clash.Errors)
	}
	if !strings.Contains(clash.Errors["case_sensitive"]["tr"], "büyük/küçük") {
		t.Fatalf("Turkish error %q", clash.Errors["case_sensitive"]["tr"])
	}
}

func TestSetup_BackWalksTheSteps(t *testing.T) {
	r := newRig(t)
	s, _ := r.h.Open(app.ViewSetup)
	s = press(t, r.h, s, "next", nil)
	s = press(t, r.h, s, "next", map[string]any{"case_sensitive": false})
	if step(s) != "length" {
		t.Fatalf("step %s", step(s))
	}
	s = press(t, r.h, s, "back", nil)
	if step(s) != "case" {
		t.Fatalf("back: %s", step(s))
	}
	// The answer given before is still the answer.
	for _, f := range plugintest.FieldsOf(plugintest.Forms(s)[0]) {
		if f.Key == "case_sensitive" && f.Default != false {
			t.Fatalf("the case answer was lost: %v", f.Default)
		}
	}
	s = press(t, r.h, s, "back", nil)
	if step(s) != "alphabet" {
		t.Fatalf("back: %s", step(s))
	}
	for _, a := range s.Actions {
		if a.ID == "back" {
			t.Fatal("the first step has a Back button")
		}
	}
}
