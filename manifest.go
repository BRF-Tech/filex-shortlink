// Package shortlink is the root of Short links, a filex app that gives filex
// links (and, when its setup allows it, any web address) a short address of
// the administrator's choosing and counts its clicks. It holds the manifest
// the module describes and nothing else: the answers filex asks for are in
// internal/app and the wasm entry point in cmd/plugin.
package shortlink

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// manifest.embed.json is filex-app.json without its `wasm` block, written by
// `go generate` (tools/manifest). The module cannot carry its own hash, so it
// embeds the manifest without it; everything else is what filex compares
// with the manifest the administrator approved. Edit filex-app.json, never
// this copy.
//
//go:generate go run ./tools/manifest embed
//go:embed manifest.embed.json
var manifestJSON []byte

// ManifestJSON is the embedded manifest as it is.
func ManifestJSON() []byte { return manifestJSON }

// Manifest is what the `describe` export answers. A manifest that does not
// parse is a build mistake, so it panics.
func Manifest() wire.Manifest {
	m, err := ParseManifest(manifestJSON)
	if err != nil {
		panic(err)
	}
	return m
}

// ParseManifest reads a filex-app.json strictly: a field filex does not know
// is an error here for the reason filex refuses it at install.
func ParseManifest(b []byte) (wire.Manifest, error) {
	var m wire.Manifest
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return wire.Manifest{}, fmt.Errorf("filex-app.json: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return wire.Manifest{}, errors.New("filex-app.json: trailing data after the manifest")
	}
	if m.Name == "" || m.Version == "" {
		return wire.Manifest{}, errors.New("filex-app.json: name and version are required")
	}
	if m.ManifestVersion == 0 {
		m.ManifestVersion = wire.ProtocolVersion
	}
	return m, nil
}
