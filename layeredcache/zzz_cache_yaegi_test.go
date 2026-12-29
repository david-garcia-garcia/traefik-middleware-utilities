package layeredcache

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/traefik/yaegi/interp"
	"github.com/traefik/yaegi/stdlib"
)

// TestYaegi_LayeredCache proves both layers run interpreted against a compiled fake. Traefik is not started.
func TestYaegi_LayeredCache(t *testing.T) {
	fake, addr := startFakeRedis(t)
	fake.put("remote", "from-redis")
	goPath := t.TempDir()
	for _, pkg := range []string{"layeredcache", "lru", "simpleredis"} {
		copyPackage(t, goPath, pkg)
	}
	writeFile(t, filepath.Join(goPath, "src", "cacheprobe", "probe.go"), []byte(cacheprobeSrc))

	// Interpreter with stdlib only (no unsafe), as Traefik loads a plugin.
	interpreter := interp.New(interp.Options{GoPath: goPath})
	if err := interpreter.Use(stdlib.Symbols); err != nil {
		t.Fatalf("use stdlib: %v", err)
	}
	if _, err := interpreter.Eval(`import "cacheprobe"`); err != nil {
		t.Fatalf("import cacheprobe: %v", err)
	}
	evaluated, err := interpreter.Eval(fmt.Sprintf(`cacheprobe.Check(%q)`, addr))
	if err != nil {
		t.Fatalf("eval Check: %v", err)
	}
	if got := evaluated.Interface().(string); got != "ok" {
		t.Fatalf("yaegi layered cache: %q, want ok", got)
	}
	// remote is read once and then served locally; the deleted key is read once.
	if fake.getCount() != 2 {
		t.Fatalf("GETs = %d, want 2", fake.getCount())
	}
}

// copyPackage copies the non-test sources of a sibling package into the GOPATH tree.
func copyPackage(t *testing.T, goPath, pkg string) {
	t.Helper()
	sources, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		body, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(goPath, "src", "github.com", "david-garcia-garcia", "traefik-middleware-utilities", pkg, filepath.Base(source)), body)
	}
}

// writeFile writes body to path, creating its directory.
func writeFile(t *testing.T, path string, body []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
}

// cacheprobeSrc is the interpreted caller.
const cacheprobeSrc = `package cacheprobe

import (
	"context"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// Check returns "ok" or the first thing that is wrong.
func Check(addr string) string {
	client, err := simpleredis.New(simpleredis.Config{Host: addr})
	if err != nil {
		return "client:" + err.Error()
	}
	defer client.Close()
	cache, err := layeredcache.New(layeredcache.Config{
		Redis:           client,
		LocalMaxEntries: 10,
		LocalTTL:        time.Minute,
		RedisTTL:        time.Hour,
	})
	if err != nil {
		return "new:" + err.Error()
	}
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		value, found, err := cache.Get(ctx, "remote")
		if err != nil {
			return "get:" + err.Error()
		}
		if !found || string(value) != "from-redis" {
			return "remote:" + string(value)
		}
	}
	if err := cache.Set(ctx, "k", []byte("v")); err != nil {
		return "set:" + err.Error()
	}
	value, found, err := cache.Get(ctx, "k")
	if err != nil || !found || string(value) != "v" {
		return "k:" + string(value)
	}
	if err := cache.Delete(ctx, "k"); err != nil {
		return "delete:" + err.Error()
	}
	if _, found, err := cache.Get(ctx, "k"); err != nil || found {
		return "k-not-deleted"
	}
	return "ok"
}
`
