package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The release stamps the module's hash into this repository's
// filex-app.json, whose address carries `{tag}`: the pattern must find its
// one place there.
func TestTheHashHasOnePlaceInTheManifest(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(wasmSHA.FindAllIndex(src, -1)); n != 1 {
		t.Errorf("wasm.sha256: %d places in %s, want 1", n, manifestFile)
	}
}

// Stamping leaves the address whole and every other byte where it was.
func TestStampingKeepsTheAddress(t *testing.T) {
	const doc = `{
  "name": "x",
  "wasm": {
    "url": "https://example.com/releases/download/{tag}/plugin.wasm",
    "sha256": "1111111111111111111111111111111111111111111111111111111111111111"
  }
}
`
	wasm := strings.Repeat("b", 64)
	out := string(wasmSHA.ReplaceAll([]byte(doc), []byte("${1}"+wasm+"${3}")))
	want := strings.Replace(doc, strings.Repeat("1", 64), wasm, 1)
	if out != want {
		t.Fatalf("stamp-wasm wrote\n%s\nwant\n%s", out, want)
	}
}

func TestWithoutWasm(t *testing.T) {
	out, err := withoutWasm([]byte(`{"a": 1, "wasm": {"url": "x"}, "b": [2]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != "{\n  \"a\": 1,\n  \"b\": [2]\n}\n" {
		t.Fatalf("got %q", got)
	}
}
