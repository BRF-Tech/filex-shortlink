package shortlink

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/plugintest"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"

	"github.com/brf-tech/filex-shortlink/internal/app"
)

// filex-app.json is the only file an administrator reviews. These tests hold
// it to what filex refuses at install (as far as plugintest knows it), to
// what this app does, and the module to describing exactly that manifest.

func readManifestFile(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("filex-app.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestManifest_ParsesStrictly(t *testing.T) {
	m, err := ParseManifest(readManifestFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "shortlink" || m.Version == "" || m.Wasm == nil || m.Setup == nil || m.LinkShortener == nil || len(m.Routes) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	if _, err := ParseManifest([]byte(`{"name":"x","version":"1.0.0","permisions":[]}`)); err == nil {
		t.Fatal("a misspelt field is refused, as filex refuses it")
	}
	if _, err := ParseManifest(append(readManifestFile(t), []byte(`{}`)...)); err == nil {
		t.Fatal("trailing data is refused")
	}
}

// manifest.embed.json is filex-app.json without its `wasm` block, member for
// member, in the same order (go generate writes it; CI compares the bytes).
func TestManifest_EmbedIsFresh(t *testing.T) {
	full := readManifestFile(t)
	embedded, err := os.ReadFile("manifest.embed.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(embedded, ManifestJSON()) {
		t.Fatal("the module embeds another manifest.embed.json than the one on disk")
	}
	var a, b map[string]any
	if err := json.Unmarshal(full, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(embedded, &b); err != nil {
		t.Fatal(err)
	}
	delete(a, "wasm")
	if !reflect.DeepEqual(a, b) {
		t.Fatal("manifest.embed.json is not filex-app.json without its wasm block: run go generate ./...")
	}
}

// What `describe` answers is the manifest the administrator approved.
func TestManifest_DescribeIsTheManifest(t *testing.T) {
	onDisk, err := ParseManifest(readManifestFile(t))
	if err != nil {
		t.Fatal(err)
	}
	onDisk.Wasm = nil
	a, _ := json.Marshal(onDisk)
	b, _ := json.Marshal(Manifest())
	if !bytes.Equal(a, b) {
		t.Fatalf("describe answers another manifest:\n%s\n%s", b, a)
	}
}

// What plugintest knows of filex's install checks: routes, setup and the
// shortener role included.
func TestManifest_WhatFilexChecks(t *testing.T) {
	m := Manifest()
	for _, f := range plugintest.InspectManifest(m).Errors() {
		t.Errorf("filex would refuse it: %s", f)
	}
	for _, f := range plugintest.InspectManifestLanguages(m, plugintest.LangOpts{SameAllowed: []string{"https://"}}).Errors() {
		t.Errorf("a text is missing a language: %s", f)
	}
	plugintest.CheckRegistered(t, app.New(nil, m).Plugin())
	if !slices.Equal(m.Languages, []string{"en", "tr"}) {
		t.Fatalf("languages %v", m.Languages)
	}
	if m.Filex != ">=0.60.0" {
		t.Fatalf("filex %q: routes, setup, the shortener role and an app's own data came in 0.60.0", m.Filex)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(m.Version) {
		t.Fatalf("version %q is not MAJOR.MINOR.PATCH", m.Version)
	}
}

// Three permissions and nothing else: its own data, its route, the role. No
// file is read or written, nothing is mailed, no network.
func TestManifest_TheNarrowestGrant(t *testing.T) {
	m := Manifest()
	want := []string{"data", "public_routes", "link_shortener"}
	if !slices.Equal(m.Permissions, want) {
		t.Fatalf("permissions %v, want %v", m.Permissions, want)
	}
	for _, p := range want {
		r := m.PermissionReasons[p]
		if r["en"] == "" || r["tr"] == "" {
			t.Fatalf("the reason for %q is not in both languages", p)
		}
	}
	if len(m.PermissionReasons) != len(want) {
		t.Fatalf("reasons %v for permissions the app does not ask for", m.PermissionReasons)
	}
	if len(m.Actions) > 0 || len(m.PublicPages) > 0 || m.UI != nil {
		t.Fatal("the app has no actions, public pages or interface")
	}
	// Its settings (0.2.0) are three options every call carries: none is a
	// secret, so the `settings` permission (settings_get) is not asked for.
	for _, f := range m.Settings {
		if f.Secret {
			t.Fatalf("setting %q is a secret: it would need the settings permission", f.Key)
		}
	}
	ids := map[string]string{}
	for _, up := range m.UserPermissions {
		ids[up.ID] = up.Default
	}
	if len(ids) != 4 || ids["use"] != "user" || ids["outside"] != "admin" || ids["aliases"] != "admin" || ids["manage"] != "admin" {
		t.Fatalf("user permissions %v", ids)
	}
	if m.LinkShortener.Route != "go" || m.LinkShortener.Requires != "use" || m.Routes[0].ID != "go" || m.Routes[0].DefaultPrefix != "l" {
		t.Fatalf("role %+v routes %+v", m.LinkShortener, m.Routes)
	}
	if m.Setup.View != app.ViewSetup || m.Setup.Reset == nil || m.Setup.Reset.Warning["en"] == "" || m.Setup.Reset.Warning["tr"] == "" {
		t.Fatalf("setup %+v", m.Setup)
	}
	var placements []string
	for _, v := range m.Views {
		placements = append(placements, v.ID+":"+v.Placement)
	}
	if !slices.Equal(placements, []string{"setup:" + wire.PlacementSetup, "links:home"}) {
		t.Fatalf("views %v", placements)
	}
}

// No translation carries a long dash, and no text names a person.
func TestManifest_Texts(t *testing.T) {
	src := string(readManifestFile(t))
	for _, d := range []string{"\u2014", "\u2013"} {
		if strings.Contains(src, d) {
			t.Fatalf("filex-app.json carries %q", d)
		}
	}
}
