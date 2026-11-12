// Package app is what filex calls: the setup wizard (`setup` view), the
// Short links page (`links` home view), the link-shortener role (`shorten`)
// and the visits to the short addresses (`route`). It is assembled over a
// Host so the tests can hand it plugintest's fake filex and the module the
// real one (cmd/plugin).
//
// Everything the app keeps is in its own data (permission `data`): its setup
// in the app scope, every link in the tenant scope filex decides for each
// call, so one tenant's links are never another tenant's.
//
// ⚠ The route and shorten exports run on WARM instances: filex keeps a few
// instances of the module started and hands each visit to a free one. Nothing
// about a visit or a person is kept in a package variable.
package app

import (
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// The views the manifest declares.
const (
	ViewSetup = "setup"
	ViewLinks = "links"
)

// RouteGo is the route the short addresses are served on (routes in
// filex-app.json; link_shortener.route names it).
const RouteGo = "go"

// The app's own user permissions (user_permissions in filex-app.json).
const (
	PermUse     = "use"
	PermOutside = "outside"
	PermAliases = "aliases"
	// PermManage: every short link of the tenant, anybody's, may be seen,
	// switched off and deleted (default: administrators; filex hands an
	// administrator every permission of the app).
	PermManage = "manage"
)

// Host is what the app needs of filex: its own data, and whether one of
// filex's links is still open. plugintest.Host has the same methods.
type Host interface {
	DataGet(scope, key string) (string, int64, bool, error)
	DataPut(scope, key, value string, opt pluginkit.DataPutOptions) (int64, error)
	DataDelete(scope, key string, ifRev int64) (bool, error)
	DataList(scope, prefix, after string, limit int) ([]pluginkit.DataEntry, string, error)
	DataIncr(scope, key string, by int64) (int64, error)
	LinkLive(link string) (bool, error)
}

// SDKHost is the real filex (pluginkit's host functions; inside wasm only).
type SDKHost struct{}

func (SDKHost) DataGet(scope, key string) (string, int64, bool, error) {
	return pluginkit.DataGet(scope, key)
}

func (SDKHost) DataPut(scope, key, value string, opt pluginkit.DataPutOptions) (int64, error) {
	return pluginkit.DataPut(scope, key, value, opt)
}

func (SDKHost) DataDelete(scope, key string, ifRev int64) (bool, error) {
	return pluginkit.DataDelete(scope, key, ifRev)
}

func (SDKHost) DataList(scope, prefix, after string, limit int) ([]pluginkit.DataEntry, string, error) {
	return pluginkit.DataList(scope, prefix, after, limit)
}

func (SDKHost) DataIncr(scope, key string, by int64) (int64, error) {
	return pluginkit.DataIncr(scope, key, by)
}

func (SDKHost) LinkLive(link string) (bool, error) { return pluginkit.LinkLive(link) }

// App answers filex's calls.
type App struct {
	host     Host
	manifest wire.Manifest
	// now is the clock links are dated and expired by (a test may set it).
	now func() time.Time
}

// New assembles the app.
func New(h Host, m wire.Manifest) *App {
	return &App{host: h, manifest: m, now: func() time.Time { return time.Now().UTC() }}
}

// SetClock replaces the clock (tests).
func (a *App) SetClock(now func() time.Time) { a.now = now }

// Plugin is what the module registers with pluginkit.Run.
func (a *App) Plugin() *pluginkit.Plugin {
	return &pluginkit.Plugin{
		Manifest: a.manifest,
		Views: map[string]pluginkit.ViewFunc{
			ViewSetup: a.setupView,
			ViewLinks: a.linksView,
		},
		Route:   a.route,
		Shorten: a.shorten,
		Reset:   func(*wire.ResetInput) error { return nil },
	}
}

// t is a text in the app's two languages.
func t(en, tr string) wire.Text { return wire.Text{"en": en, "tr": tr} }

// manages reports a person holding the app's own `manage` permission: the
// app decides by its permission, never by a role name.
func manages(a *wire.Actor) bool { return a.Can(PermManage) }
