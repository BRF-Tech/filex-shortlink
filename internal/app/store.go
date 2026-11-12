package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// ── The links, in the tenant scope ─────────────────────────────────────────
//
//	c/<key>                       the link (Link, JSON); key = shortcode.Key(canonical code)
//	s/<filex link>                the key of the short address a filex link (share, file request) has
//	u/<person>/<newest first>/<key>  the person's links, newest first
//	n/<key>                       the click counter (data_incr)
//
// The tenant scope is filex's to decide: the person's on a call made for a
// person, the address's on a visit. So a code one tenant made is never found
// by a visit to another tenant's address.

// The kinds of link: filex's three, and an address outside filex.
const KindAddress = "address"

// Link is one short link.
type Link struct {
	Code    string `json:"code"`
	Base    int64  `json:"base"`
	BaseURL string `json:"base_url"`
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	// FilexLink is the filex link's id (wire.ShortenTarget.Link) for a share
	// or a file request: the short address stops answering when it ends.
	FilexLink string     `json:"filex_link,omitempty"`
	Name      string     `json:"name,omitempty"`
	By        int64      `json:"by"`
	Created   time.Time  `json:"created"`
	Expires   *time.Time `json:"expires,omitempty"`
	Off       bool       `json:"off,omitempty"`
	Alias     bool       `json:"alias,omitempty"`
}

// URL is the short address as it is copied and mailed: the code
// percent-encoded, so no client cuts it at an emoji.
func (l Link) URL() string {
	return strings.TrimRight(l.BaseURL, "/") + "/" + shortcode.EscapePath(l.Code)
}

// Live reports whether the link answers at now (its own state; a filex
// link's end is asked separately).
func (l Link) Live(now time.Time) bool {
	return !l.Off && (l.Expires == nil || now.Before(*l.Expires))
}

func codeKey(canonical string) string { return shortcode.Key(canonical) }

func linkKey(key string) string    { return "c/" + key }
func counterKey(key string) string { return "n/" + key }
func filexKey(filex string) string { return "s/" + filex }
func ownerPrefix(by int64) string  { return "u/" + strconv.FormatInt(by, 10) + "/" }
func ownerKey(l Link, key string) string {
	// Newest first: the time counted down from the largest value, padded.
	inv := math.MaxInt64 - l.Created.UnixNano()
	return ownerPrefix(l.By) + fmt.Sprintf("%019d", inv) + "/" + key
}

var errTaken = errors.New("the code is taken")

// put stores a new link under its code, claiming the code (a code another
// call claimed first is errTaken), then its indexes.
func (a *App) put(l Link, canonical string) (string, error) {
	key := codeKey(canonical)
	b, err := json.Marshal(l)
	if err != nil {
		return "", err
	}
	if _, err := a.host.DataPut(wire.DataTenant, linkKey(key), string(b), pluginkit.DataPutOptions{IfAbsent: true}); err != nil {
		if pluginkit.IsBusy(err) {
			return "", errTaken
		}
		return "", err
	}
	if l.FilexLink != "" {
		if _, err := a.host.DataPut(wire.DataTenant, filexKey(l.FilexLink), key, pluginkit.DataPutOptions{}); err != nil {
			return "", err
		}
	}
	if _, err := a.host.DataPut(wire.DataTenant, ownerKey(l, key), "", pluginkit.DataPutOptions{}); err != nil {
		return "", err
	}
	return key, nil
}

// get reads a link by its key.
func (a *App) get(key string) (Link, int64, bool, error) {
	raw, rev, found, err := a.host.DataGet(wire.DataTenant, linkKey(key))
	if err != nil || !found {
		return Link{}, 0, false, err
	}
	var l Link
	if err := json.Unmarshal([]byte(raw), &l); err != nil {
		return Link{}, 0, false, err
	}
	return l, rev, true, nil
}

// clicks is a link's click count.
func (a *App) clicks(key string) int64 {
	raw, _, found, err := a.host.DataGet(wire.DataTenant, counterKey(key))
	if err != nil || !found {
		return 0
	}
	n, _ := strconv.ParseInt(raw, 10, 64)
	return n
}

// setOff switches a link off (or on again).
func (a *App) setOff(key string, off bool) error {
	l, rev, found, err := a.get(key)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	l.Off = off
	b, _ := json.Marshal(l)
	_, err = a.host.DataPut(wire.DataTenant, linkKey(key), string(b), pluginkit.DataPutOptions{IfRev: rev})
	return err
}

// remove deletes a link with its indexes and its count.
func (a *App) remove(key string) error {
	l, _, found, err := a.get(key)
	if err != nil || !found {
		return err
	}
	if _, err := a.host.DataDelete(wire.DataTenant, linkKey(key), 0); err != nil {
		return err
	}
	if l.FilexLink != "" {
		if cur, _, ok, _ := a.host.DataGet(wire.DataTenant, filexKey(l.FilexLink)); ok && cur == key {
			_, _ = a.host.DataDelete(wire.DataTenant, filexKey(l.FilexLink), 0)
		}
	}
	_, _ = a.host.DataDelete(wire.DataTenant, ownerKey(l, key), 0)
	_, _ = a.host.DataDelete(wire.DataTenant, counterKey(key), 0)
	return nil
}

// row is a link and its key, for a list.
type row struct {
	key  string
	link Link
}

// mine lists a person's links, newest first.
func (a *App) mine(by int64, limit int) ([]row, error) {
	items, _, err := a.host.DataList(wire.DataTenant, ownerPrefix(by), "", limit)
	if err != nil {
		return nil, err
	}
	var out []row
	for _, it := range items {
		key := it.Key[strings.LastIndexByte(it.Key, '/')+1:]
		l, _, found, err := a.get(key)
		if err != nil {
			return nil, err
		}
		if found {
			out = append(out, row{key, l})
		}
	}
	return out, nil
}

// every lists the links of the tenant, by key.
func (a *App) every(limit int) ([]row, error) {
	items, _, err := a.host.DataList(wire.DataTenant, "c/", "", limit)
	if err != nil {
		return nil, err
	}
	var out []row
	for _, it := range items {
		var l Link
		if json.Unmarshal([]byte(it.Value), &l) == nil {
			out = append(out, row{strings.TrimPrefix(it.Key, "c/"), l})
		}
	}
	return out, nil
}

// checkAddress refuses what a short link may not send anybody to: anything
// but an absolute http(s) address, one with a user name or password in it,
// or one longer than filex lets a redirect be.
func checkAddress(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return errors.New("length")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("scheme")
	}
	if u.User != nil {
		return errors.New("userinfo")
	}
	return nil
}
