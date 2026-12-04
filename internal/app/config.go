package app

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// configKey is the setup, in the app scope: one rule for every tenant (the
// administrator of the instance sets the app up).
const configKey = "config"

// Config is what the setup wizard decided: the code rule. It holds until the
// app is set up again (Reconfigure erases it with every link).
//
// Aliases, Outside and LifetimeDays are the app's SETTINGS since 0.2.0
// (filex-shortlink#1): the administrator changes them in the app's settings
// at any time, without setting the app up again and without losing a link
// (WithSettings). The wizard of 0.1.0 asked them too; what it saved is still
// read here, and holds for a setting the administrator has not answered yet,
// so an upgrade changes nothing by itself.
type Config struct {
	// Alphabet is a shortcode preset; Custom its symbols when the preset is
	// shortcode.PresetCustom.
	Alphabet      string `json:"alphabet"`
	Custom        string `json:"custom,omitempty"`
	CaseSensitive bool   `json:"case_sensitive"`
	Length        int    `json:"length"`
	// ExpectedLinks is the administrator's answer to "how many links will be
	// live at once", which the guessing estimate is made for.
	ExpectedLinks int `json:"expected_links"`
	// Aliases: a code may be chosen by hand (permission `aliases`).
	Aliases bool `json:"aliases"`
	// Outside: an address outside filex may be shortened (permission
	// `outside`).
	Outside bool `json:"outside"`
	// LifetimeDays is how long a new short link lives; 0 for no end.
	LifetimeDays int `json:"lifetime_days"`
	// Done: the wizard finished. A half-answered setup is not a rule.
	Done bool `json:"done"`
}

// The lifetimes offered (the lifetime_days setting).
var lifetimes = []int{0, 30, 90, 365}

// The app's settings (`settings` in filex-app.json): the three options that
// change without a new setup. None has a default, on purpose: a setting the
// administrator has not answered is ABSENT, and the answer the 0.1.0 wizard
// saved holds for it (a filex setting with a default would always be
// present, and an upgrade would switch an option the wizard turned on off).
const (
	SettingAliases  = "aliases"
	SettingOutside  = "outside"
	SettingLifetime = "lifetime_days"
)

// WithSettings is the config with the administrator's settings over it: the
// options in force for this call. A setting that is absent, or holds a value
// the manifest does not offer, leaves the config's own answer.
//
// ⚠ Read on every call (filex hands the settings to each one): a change
// holds from the next call on. The lifetime is a NEW link's: a link keeps
// the end it was made with (Link.Expires), so changing it ends no link and
// lengthens none.
func (c Config) WithSettings(s map[string]string) Config {
	if v, ok := settingBool(s[SettingAliases]); ok {
		c.Aliases = v
	}
	if v, ok := settingBool(s[SettingOutside]); ok {
		c.Outside = v
	}
	if n, err := strconv.Atoi(s[SettingLifetime]); err == nil {
		for _, d := range lifetimes {
			if d == n {
				c.LifetimeDays = n
			}
		}
	}
	return c
}

// settingBool reads a bool setting as filex stores it ("true" / "false").
func settingBool(v string) (bool, bool) {
	switch v {
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	}
	return false, false
}

// DefaultConfig is the wizard's starting point: letters and digits with
// case, nine symbols (53.6 bits).
func DefaultConfig() Config {
	return Config{
		Alphabet:      shortcode.PresetAlnum,
		CaseSensitive: true,
		Length:        9,
		ExpectedLinks: shortcode.ModelLiveLinks,
	}
}

// AlphabetOf builds the config's alphabet.
func (c Config) AlphabetOf() (shortcode.Alphabet, error) {
	return shortcode.NewAlphabet(c.Alphabet, c.Custom, c.CaseSensitive)
}

// Check refuses a rule under the keyspace floor or with an alphabet that
// cannot be built.
func (c Config) Check() error {
	a, err := c.AlphabetOf()
	if err != nil {
		return err
	}
	if err := a.CheckRule(c.Length); err != nil {
		return err
	}
	ok := false
	for _, d := range lifetimes {
		ok = ok || d == c.LifetimeDays
	}
	if !ok {
		return errors.New("lifetime_days must be one the wizard offers")
	}
	return nil
}

// Expiry is when a link made at now ends, nil for never.
func (c Config) Expiry(now time.Time) *time.Time {
	if c.LifetimeDays <= 0 {
		return nil
	}
	e := now.Add(time.Duration(c.LifetimeDays) * 24 * time.Hour)
	return &e
}

// config is the setup with the call's settings over it (WithSettings): what
// every call but the wizard works with.
func (a *App) config(settings map[string]string) (Config, bool, error) {
	c, ok, err := a.loadConfig()
	return c.WithSettings(settings), ok, err
}

// loadConfig reads the setup as the wizard saved it; ok is false until the
// wizard finished.
func (a *App) loadConfig() (Config, bool, error) {
	raw, _, found, err := a.host.DataGet(wire.DataApp, configKey)
	if err != nil {
		return Config{}, false, err
	}
	if !found {
		return Config{}, false, nil
	}
	var c Config
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return Config{}, false, err
	}
	if !c.Done || c.Check() != nil {
		return c, false, nil
	}
	return c, true, nil
}

func (a *App) saveConfig(c Config) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = a.host.DataPut(wire.DataApp, configKey, string(b), pluginkit.DataPutOptions{})
	return err
}
