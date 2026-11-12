package app

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// ── The Short links page (the `links` home view) ───────────────────────────

const (
	sectionMine    = "mine"
	sectionShorten = "shorten"
	sectionAll     = "all"
)

// listLimit is how many rows a section lists (one host listing).
const listLimit = wire.DataMaxList

func (a *App) linksView(in *wire.ViewEventInput) (*wire.Surface, error) {
	actor := in.Context.Actor
	cfg, ready, err := a.loadConfig()
	if err != nil {
		return nil, err
	}
	if !ready {
		return &wire.Surface{
			Title: t("Short links", "Kısa bağlantılar"),
			Nodes: []wire.Node{text(t(
				"Short links are not set up yet: an administrator finishes the app's setup first.",
				"Kısa bağlantılar henüz kurulmadı: önce bir yönetici uygulamanın kurulumunu tamamlar."))},
		}, nil
	}
	section := sectionMine
	if s, ok := in.Data["section"].(string); ok && s != "" {
		section = s
	} else if s, ok := in.State["section"].(string); ok && s != "" {
		section = s
	}
	if !a.mayOpen(section, cfg, actor) {
		section = sectionMine
	}
	var toast wire.Text
	var errs map[string]wire.Text
	var made *Link
	switch {
	case in.Event == "action" && in.ActionID != "":
		rowID, _ := in.Data["row_id"].(string)
		toast, err = a.rowAction(in.ActionID, rowID, actor)
		if err != nil {
			return nil, err
		}
	case in.Event == "submit" && section == sectionShorten:
		values, _ := in.Data["values"].(map[string]any)
		made, errs, err = a.shortenAddress(cfg, actor, values, in.Context.Routes[RouteGo])
		if err != nil {
			return nil, err
		}
	}
	s, err := a.sectionSurface(section, cfg, actor, in.Context.Locale)
	if err != nil {
		return nil, err
	}
	s.Toast = toast
	s.Errors = errs
	if made != nil {
		s.Toast = t("Short link made: "+made.URL(), "Kısa bağlantı üretildi: "+made.URL())
		s.Nodes = append(s.Nodes, text(t("Short link: "+made.URL(), "Kısa bağlantı: "+made.URL())))
	}
	return s, nil
}

func (a *App) mayOpen(section string, cfg Config, actor *wire.Actor) bool {
	switch section {
	case sectionMine:
		return true
	case sectionShorten:
		return cfg.Outside && actor.Can(PermOutside)
	case sectionAll:
		return manages(actor)
	}
	return false
}

func (a *App) sectionSurface(section string, cfg Config, actor *wire.Actor, lang string) (*wire.Surface, error) {
	s := &wire.Surface{
		Title:   t("Short links", "Kısa bağlantılar"),
		Section: section,
		State:   map[string]any{"section": section},
	}
	s.Sections = append(s.Sections, wire.Section{ID: sectionMine, Label: t("My links", "Bağlantılarım")})
	if a.mayOpen(sectionShorten, cfg, actor) {
		s.Sections = append(s.Sections, wire.Section{ID: sectionShorten, Label: t("Shorten an address", "Adres kısalt")})
	}
	if a.mayOpen(sectionAll, cfg, actor) {
		s.Sections = append(s.Sections, wire.Section{ID: sectionAll, Label: t("Every link", "Tüm bağlantılar")})
	}
	switch section {
	case sectionShorten:
		s.Nodes = a.shortenForm(cfg, actor)
		s.Actions = []wire.SurfaceAction{{ID: "shorten", Label: t("Shorten", "Kısalt"), Primary: true}}
	case sectionAll:
		rows, err := a.every(listLimit)
		if err != nil {
			return nil, err
		}
		s.Nodes = []wire.Node{a.table("every-link", rows, actor, true)}
	default:
		var by int64
		if actor != nil {
			by = actor.ID
		}
		rows, err := a.mine(by, listLimit)
		if err != nil {
			return nil, err
		}
		s.Nodes = []wire.Node{
			text(t(
				"The short links you made: Get short link on a share, a file request or an upload, and the addresses you shortened here.",
				"Ürettiğiniz kısa bağlantılar: bir paylaşımda, dosya isteğinde ya da yüklemede Kısa bağlantı al ile ürettikleriniz ve burada kısalttığınız adresler.")),
			a.table("my-links", rows, actor, false),
		}
	}
	return s, nil
}

// table is a list of links, drawn by filex's own table.
func (a *App) table(id string, rows []row, actor *wire.Actor, withOwner bool) wire.Node {
	cols := []map[string]any{
		{"key": "short", "label": t("Short link", "Kısa bağlantı"), "width": 260},
		{"key": "target", "label": t("Goes to", "Gittiği yer"), "width": 320},
		{"key": "clicks", "label": t("Clicks", "Tıklanma"), "align": "right"},
		{"key": "created", "label": t("Made", "Üretildi"), "format": "datetime"},
		{"key": "expires", "label": t("Ends", "Bitiş"), "format": "datetime"},
		{"key": "state", "label": t("State", "Durum")},
	}
	if withOwner {
		cols = append(cols, map[string]any{"key": "by", "label": t("Made by", "Üreten"), "align": "right"})
	}
	now := a.now()
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		l := r.link
		target := l.Target
		if l.Kind != KindAddress {
			// A filex link is named by what it shares: its address carries
			// the link's token.
			target = l.Name
			if target == "" {
				target = l.Kind
			}
		}
		expires := "-"
		if l.Expires != nil {
			expires = l.Expires.UTC().Format(time.RFC3339)
		}
		state := t("Live", "Açık")
		switch {
		case l.Off:
			state = t("Switched off", "Kapatıldı")
		case !l.Live(now):
			state = t("Ended", "Bitti")
		}
		n := a.clicks(r.key)
		// Data, not words: a cell that is the same in every language is a
		// plain string.
		cells := map[string]any{
			"short":   l.URL(),
			"target":  target,
			"clicks":  strconv.FormatInt(n, 10),
			"created": l.Created.UTC().Format(time.RFC3339),
			"expires": expires,
			"state":   state,
		}
		if withOwner {
			cells["by"] = strconv.FormatInt(l.By, 10)
		}
		var actions []map[string]any
		if a.mayChange(l, actor) {
			if l.Off {
				actions = append(actions, map[string]any{"id": "on", "label": t("Switch on", "Aç")})
			} else {
				actions = append(actions, map[string]any{"id": "off", "label": t("Switch off", "Kapat")})
			}
			actions = append(actions, map[string]any{"id": "delete", "label": t("Delete", "Sil"), "danger": true})
		}
		out = append(out, map[string]any{"id": r.key, "cells": cells, "actions": actions, "sort": map[string]any{"clicks": n}})
	}
	return wire.Node{ID: id, Type: "list", Props: map[string]any{
		"columns": cols,
		"rows":    out,
		"empty":   t("No short links yet.", "Henüz kısa bağlantı yok."),
	}}
}

// mayChange: the link's maker, or a person holding `manage`.
func (a *App) mayChange(l Link, actor *wire.Actor) bool {
	return actor != nil && (actor.ID == l.By || manages(actor))
}

func (a *App) rowAction(action, key string, actor *wire.Actor) (wire.Text, error) {
	l, _, found, err := a.get(key)
	if err != nil {
		return nil, err
	}
	if !found || !a.mayChange(l, actor) {
		return t("That short link is not yours to change.", "Bu kısa bağlantıyı değiştiremezsiniz."), nil
	}
	switch action {
	case "off":
		if err := a.setOff(key, true); err != nil {
			return nil, err
		}
		return t("Switched off: the short link answers \"not available\" now.", "Kapatıldı: kısa bağlantı artık \"kullanılamıyor\" cevabı veriyor."), nil
	case "on":
		if err := a.setOff(key, false); err != nil {
			return nil, err
		}
		return t("Switched on.", "Açıldı."), nil
	case "delete":
		if err := a.remove(key); err != nil {
			return nil, err
		}
		return t("Deleted.", "Silindi."), nil
	}
	return nil, nil
}

func (a *App) shortenForm(cfg Config, actor *wire.Actor) []wire.Node {
	fields := []wire.Field{{
		Key: "address", Type: "string", Label: "Address", Required: true, Placeholder: "https://",
		I18n: &wire.FieldI18n{Label: t("Address", "Adres"), Placeholder: t("https://", "https://")},
	}}
	if cfg.Aliases && actor.Can(PermAliases) {
		fields = append(fields, wire.Field{
			Key: "alias", Type: "string", Label: "Code of your own (optional)",
			Help: "A word is easy to remember and easy to guess.",
			I18n: &wire.FieldI18n{
				Label: t("Code of your own (optional)", "Kendi kodunuz (isteğe bağlı)"),
				Help:  t("A word is easy to remember and easy to guess.", "Bir kelimeyi hatırlamak da tahmin etmek de kolaydır."),
			},
		})
	}
	return []wire.Node{
		text(t("Shorten an http or https address outside filex.", "filex dışındaki bir http ya da https adresini kısaltın.")),
		form(fields...),
	}
}

// shortenAddress makes a short link to an address outside filex, for a person
// the setup and the permission allow it.
func (a *App) shortenAddress(cfg Config, actor *wire.Actor, values map[string]any, bases []wire.RouteBase) (*Link, map[string]wire.Text, error) {
	if !cfg.Outside || !actor.Can(PermOutside) {
		return nil, map[string]wire.Text{"address": t(
			"You may not shorten addresses outside filex.",
			"filex dışındaki adresleri kısaltma izniniz yok.")}, nil
	}
	address, _ := asString(values["address"])
	address = strings.TrimSpace(address)
	if err := checkAddress(address); err != nil {
		return nil, map[string]wire.Text{"address": t(
			"An http or https address, with no user name or password in it, at most 2048 characters.",
			"Kullanıcı adı ya da parola içermeyen, en çok 2048 karakterlik bir http ya da https adresi.")}, nil
	}
	alias, _ := asString(values["alias"])
	alias = strings.TrimSpace(alias)
	if alias != "" {
		if !cfg.Aliases || !actor.Can(PermAliases) {
			return nil, map[string]wire.Text{"alias": t("You may not choose codes by hand.", "Kodu elle seçme izniniz yok.")}, nil
		}
		if _, err := shortcode.CheckAlias(alias, cfg.CaseSensitive); err != nil {
			return nil, map[string]wire.Text{"alias": t(
				"A code of at least 3 letters, digits or - . _ ~, and not a name every website uses (robots.txt).",
				"En az 3 harf, rakam ya da - . _ ~ işaretinden oluşan ve her web sitesinin kullandığı bir ad (robots.txt) olmayan bir kod.")}, nil
		}
	}
	l, err := a.mint(cfg, bases, Link{Kind: KindAddress, Target: address, By: actor.ID}, alias)
	switch {
	case errors.Is(err, errNoBase):
		return nil, map[string]wire.Text{"address": t(
			"Short links have no address yet: an administrator gives the app one in its setup.",
			"Kısa bağlantıların henüz adresi yok: bir yönetici kurulumda uygulamaya bir adres verir.")}, nil
	case errors.Is(err, errTaken):
		return nil, map[string]wire.Text{"alias": t("That code is taken.", "Bu kod alınmış.")}, nil
	case err != nil:
		return nil, nil, err
	}
	return &l, nil, nil
}
