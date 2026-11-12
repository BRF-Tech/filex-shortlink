package app

import (
	"strings"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

var miss = &wire.RouteOutput{Miss: true}

// route answers one visit to a short address: the link it stands for, a page
// saying where it goes (the code followed by `+`), or a miss.
//
// ⚠ Every way a code can lead nowhere is the same miss - never made, deleted,
// switched off, expired, its filex link ended, the app not set up - and filex
// draws one page for all of them and counts it against the visitor. Telling
// them apart would tell a guesser which codes once existed.
func (a *App) route(in *wire.RouteInput) (*wire.RouteOutput, error) {
	cfg, ok, err := a.loadConfig()
	if err != nil || !ok {
		return miss, nil
	}
	seg, preview := splitPreview(in.Path)
	if seg == "" || strings.Contains(seg, "/") {
		return miss, nil
	}
	code, ok := shortcode.DecodeSegment(seg)
	if !ok {
		return miss, nil
	}
	canon, ok := shortcode.Canonical(code, cfg.CaseSensitive)
	if !ok {
		return miss, nil
	}
	key := codeKey(canon)
	l, _, found, err := a.get(key)
	if err != nil || !found || !l.Live(a.now()) {
		return miss, nil
	}
	if l.FilexLink != "" {
		live, err := a.host.LinkLive(l.FilexLink)
		if err != nil || !live {
			return miss, nil
		}
	}
	if preview {
		return &wire.RouteOutput{Page: previewPage(l)}, nil
	}
	if in.Countable {
		// A count that does not land is a count lost, never a visit refused.
		_, _ = a.host.DataIncr(wire.DataTenant, counterKey(key), 1)
	}
	return &wire.RouteOutput{Redirect: l.Target}, nil
}

// splitPreview takes a trailing `+` (or its escape, %2B) off the code: the
// visitor asks where the link goes instead of going there.
func splitPreview(path string) (string, bool) {
	switch {
	case strings.HasSuffix(path, "+"):
		return strings.TrimSuffix(path, "+"), true
	case len(path) >= 3 && strings.EqualFold(path[len(path)-3:], "%2B"):
		return path[:len(path)-3], true
	}
	return path, false
}

// previewPage says where a short link goes. A filex link is named by what it
// shares, never by its address: the address carries the link's token, and
// the page is for anybody who has the short link.
func previewPage(l Link) *wire.RoutePage {
	p := &wire.RoutePage{
		Title:     t("Where this short link goes", "Bu kısa bağlantı nereye gidiyor"),
		Link:      l.Target,
		LinkLabel: t("Go to the address", "Adrese git"),
	}
	switch l.Kind {
	case KindAddress:
		p.Text = t(l.Target, l.Target)
	case wire.ShortenFileRequest:
		p.Text = t("A file request on filex: "+l.Name, "filex'te bir dosya isteği: "+l.Name)
		p.LinkLabel = t("Open the file request", "Dosya isteğini aç")
	default:
		p.Text = t("A link on filex: "+l.Name, "filex'te bir bağlantı: "+l.Name)
		p.LinkLabel = t("Open the link", "Bağlantıyı aç")
	}
	if l.Name == "" && l.Kind != KindAddress {
		p.Text = t("A link on filex.", "filex'te bir bağlantı.")
	}
	return p
}
