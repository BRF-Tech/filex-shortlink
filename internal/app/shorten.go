package app

import (
	"errors"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// mintTries is how many codes are drawn before giving up: at the keyspace
// floor (45 bits) and a hundred thousand links, a draw is taken with a
// chance of about 3 in a billion, so a second try is already rare.
const mintTries = 8

var (
	errNotSetUp = errors.New("not set up")
	errNoBase   = errors.New("no address")
)

// shorten is the link-shortener role: filex's "a short address for this
// link". One filex link has one short address: asked again, the app answers
// the one it made.
func (a *App) shorten(in *wire.ShortenInput) (*wire.ShortenOutput, error) {
	cfg, ok, err := a.loadConfig()
	if err != nil {
		return nil, err
	}
	if !ok {
		return &wire.ShortenOutput{Error: t(
			"Short links are not set up yet: an administrator finishes the app's setup first.",
			"Kısa bağlantılar henüz kurulmadı: önce bir yönetici uygulamanın kurulumunu tamamlar.")}, nil
	}
	if in.Target.Link != "" {
		if l, found, err := a.forFilexLink(in.Target.Link); err != nil {
			return nil, err
		} else if found {
			return &wire.ShortenOutput{URL: l.URL()}, nil
		}
	}
	if in.Existing {
		return &wire.ShortenOutput{}, nil
	}
	if err := checkAddress(in.Target.URL); err != nil {
		return &wire.ShortenOutput{Error: t(
			"This link cannot be shortened: it is not an http or https address.",
			"Bu bağlantı kısaltılamaz: http ya da https adresi değil.")}, nil
	}
	var by int64
	if in.Actor != nil {
		by = in.Actor.ID
	}
	l, err := a.mint(cfg, in.Bases, Link{
		Kind: in.Target.Kind, Target: in.Target.URL, FilexLink: in.Target.Link, Name: in.Target.Name, By: by,
	}, "")
	switch {
	case errors.Is(err, errNoBase):
		return &wire.ShortenOutput{Error: t(
			"Short links have no address yet: an administrator gives the app one in its setup.",
			"Kısa bağlantıların henüz adresi yok: bir yönetici kurulumda uygulamaya bir adres verir.")}, nil
	case err != nil:
		return nil, err
	}
	return &wire.ShortenOutput{URL: l.URL()}, nil
}

// forFilexLink is the live short address a filex link already has.
func (a *App) forFilexLink(filex string) (Link, bool, error) {
	key, _, found, err := a.host.DataGet(wire.DataTenant, filexKey(filex))
	if err != nil || !found {
		return Link{}, false, err
	}
	l, _, found, err := a.get(key)
	if err != nil || !found || !l.Live(a.now()) {
		return Link{}, false, err
	}
	return l, true, nil
}

// mint makes a short link on the default base: a random code of the setup's
// rule, or alias when the person chose one (already checked by the caller).
func (a *App) mint(cfg Config, bases []wire.RouteBase, l Link, alias string) (Link, error) {
	base, ok := defaultBase(bases)
	if !ok {
		return Link{}, errNoBase
	}
	alpha, err := cfg.AlphabetOf()
	if err != nil {
		return Link{}, err
	}
	now := a.now()
	l.Base, l.BaseURL = base.ID, base.URL
	l.Created, l.Expires = now, cfg.Expiry(now)
	if alias != "" {
		canon, err := shortcode.CheckAlias(alias, cfg.CaseSensitive)
		if err != nil {
			return Link{}, err
		}
		l.Code, l.Alias = canon, true
		if _, err := a.put(l, canon); err != nil {
			return Link{}, err
		}
		return l, nil
	}
	for i := 0; i < mintTries; i++ {
		code, err := alpha.Generate(cfg.Length)
		if err != nil {
			return Link{}, err
		}
		canon, ok := shortcode.Canonical(code, cfg.CaseSensitive)
		if !ok || shortcode.ReservedCode(canon) {
			continue
		}
		l.Code = code
		if _, err := a.put(l, canon); errors.Is(err, errTaken) {
			continue
		} else if err != nil {
			return Link{}, err
		}
		return l, nil
	}
	return Link{}, errors.New("no free code after several draws: the alphabet and length leave too few codes")
}

// defaultBase is the base the administrator marked as the default, else the
// first.
func defaultBase(bases []wire.RouteBase) (wire.RouteBase, bool) {
	for _, b := range bases {
		if b.Default {
			return b, true
		}
	}
	if len(bases) > 0 {
		return bases[0], true
	}
	return wire.RouteBase{}, false
}
