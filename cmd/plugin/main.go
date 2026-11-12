// The Short links wasm module. Build (scripts/build.sh does it, after the
// tests):
//
//	GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -ldflags="-s -w" -buildmode=c-shared -o dist/plugin.wasm ./cmd/plugin
//
// A c-shared wasip1 module is a reactor: filex calls its exports and main()
// never runs, so the app registers from init().
package main

import (
	shortlink "github.com/brf-tech/filex-shortlink"
	"github.com/brf-tech/filex-shortlink/internal/app"
	"github.com/brf-tech/filex/backend/pkg/pluginkit"
)

func main() {}

func init() {
	pluginkit.Run(app.New(app.SDKHost{}, shortlink.Manifest()).Plugin())
}
