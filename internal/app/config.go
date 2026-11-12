package app

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// configKey is the setup, in the app scope: one rule for every tenant (the
// administrator of the instance sets the app up).
const configKey = "config"

// Config is what the setup wizard decided. It holds until the app is set up
// again (Reconfigure erases it with every link).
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

// The lifetimes the wizard offers.
var lifetimes = []int{0, 30, 90, 365}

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

// loadConfig reads the setup; ok is false until the wizard finished.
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
