//go:build !wasm && !tinygo.wasm

package kernel

// Building and serving the browser bundle.
//
// `lis run` produces only the native server, but the browser half of an app
// is the same program compiled to WebAssembly. The server therefore builds
// it at startup from the Go source Lisette emitted into target/, and caches
// the result by a hash of that source, so a restart with no code changes
// reuses it.
//
// The bundle comes from the first of these that exists:
//
//   1. $ARCE_CLIENT, a prebuilt app.wasm
//   2. a build from the emitted source, when the binary sits in a project
//   3. <public>/_arce/app.wasm, written by `<binary> build-client`
//
// arce.js, the browser kernel, is embedded in this package.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

//go:generate bun build arce.js --minify --outfile arce.min.js

//go:embed arce.min.js
var kernelJS []byte

// asset is a file served from memory, with a gzipped copy.
type asset struct {
	body  []byte
	gz    []byte
	etag  string
	ctype string
}

func newAsset(body []byte, ctype string) asset {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(body)
	zw.Close()
	sum := sha256.Sum256(body)
	return asset{body: body, gz: buf.Bytes(), etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: ctype}
}

func (a asset) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", a.ctype)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", a.etag)
	w.Header().Set("Vary", "Accept-Encoding")
	if r.Header.Get("If-None-Match") == a.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if acceptsGzip(r) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(a.gz)
		return
	}
	w.Write(a.body)
}

// bundle is the browser bundle, built in the background at startup.
type bundle struct {
	ready chan struct{}
	js    asset
	wasm  asset
	err   error
}

func startBundle(public string) *bundle {
	b := &bundle{ready: make(chan struct{}), js: newAsset(kernelJS, "text/javascript; charset=utf-8")}
	go func() {
		defer close(b.ready)
		start := time.Now()
		wasm, how, err := loadClient(public)
		if err != nil {
			b.err = err
			log.Printf("arce: no browser bundle: %v", err)
			return
		}
		b.wasm = newAsset(wasm, "application/wasm")
		log.Printf("arce: browser bundle ready, %s (%s gzipped wasm + %s gzipped js, %s)",
			how, kb(len(b.wasm.gz)), kb(len(b.js.gz)), time.Since(start).Round(time.Millisecond))
	}()
	return b
}

// serve answers /_arce/ requests. It reports false for other paths.
func (b *bundle) serve(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/_arce/arce.js":
		b.js.serve(w, r)
	case "/_arce/app.wasm":
		select {
		case <-b.ready:
		case <-r.Context().Done():
			return true
		}
		if b.err != nil {
			http.Error(w, "arce: the browser bundle failed to build: "+b.err.Error(), http.StatusInternalServerError)
			return true
		}
		b.wasm.serve(w, r)
	default:
		return false
	}
	return true
}

func kb(n int) string { return fmt.Sprintf("%.1f KB", float64(n)/1000) }

// loadClient finds or builds app.wasm, and says how it got it.
func loadClient(public string) ([]byte, string, error) {
	if path := os.Getenv("ARCE_CLIENT"); path != "" {
		data, err := os.ReadFile(path)
		return data, "from $ARCE_CLIENT", err
	}
	if target, ok := sourceDir(); ok {
		return buildClient(target)
	}
	data, err := os.ReadFile(filepath.Join(public, "_arce", "app.wasm"))
	if err != nil {
		return nil, "", errors.New("no emitted source next to this binary and no prebuilt " +
			filepath.Join(public, "_arce", "app.wasm") + "; run `<binary> build-client` where the source is")
	}
	return data, "prebuilt", nil
}

// sourceDir finds the Go module Lisette emitted: the binary lives at
// <project>/target/.lisette/bin/<name>, and the module is <project>/target.
func sourceDir() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	bin := filepath.Dir(exe)
	target := filepath.Dir(filepath.Dir(bin))
	if filepath.Base(bin) != "bin" || filepath.Base(filepath.Dir(bin)) != ".lisette" {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(target, "go.mod")); err != nil {
		return "", false
	}
	return target, true
}

// projectDir is the directory that holds target/, when there is one.
func projectDir() (string, bool) {
	target, ok := sourceDir()
	if !ok {
		return "", false
	}
	return filepath.Dir(target), true
}

// resolvePublic makes a relative public directory relative to the project,
// so `lis run` works from any working directory.
func resolvePublic(public string) string {
	if filepath.IsAbs(public) {
		return public
	}
	if _, err := os.Stat(public); err == nil {
		return public
	}
	if root, ok := projectDir(); ok {
		return filepath.Join(root, public)
	}
	return public
}

// buildClient compiles the emitted source to WebAssembly, or reuses the
// cached build for the same source.
func buildClient(target string) ([]byte, string, error) {
	compiler := os.Getenv("ARCE_COMPILER")
	if compiler == "" {
		compiler = "go"
		if _, err := exec.LookPath("tinygo"); err == nil {
			compiler = "tinygo"
		}
	}
	key, err := sourceHash(target, compiler)
	if err != nil {
		return nil, "", err
	}
	cacheDir := filepath.Join(target, ".lisette", "arce")
	cached := filepath.Join(cacheDir, key+".wasm")
	if data, err := os.ReadFile(cached); err == nil {
		return data, "cached " + compiler + " build", nil
	}

	log.Printf("arce: building the browser bundle with %s…", compiler)
	if compiler == "go" {
		log.Printf("arce: install TinyGo for a bundle about a hundred times smaller")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, "", err
	}
	tmp := filepath.Join(cacheDir, "build.wasm")
	if err := compile(target, compiler, tmp); err != nil {
		return nil, "", err
	}
	optimize(tmp, compiler)
	data, err := os.ReadFile(tmp)
	if err != nil {
		return nil, "", err
	}
	// Keep only this build in the cache.
	if old, err := filepath.Glob(filepath.Join(cacheDir, "*.wasm")); err == nil {
		for _, f := range old {
			if f != tmp {
				os.Remove(f)
			}
		}
	}
	if err := os.Rename(tmp, cached); err != nil {
		return nil, "", err
	}
	return data, "built with " + compiler, nil
}

func compile(target, compiler, out string) error {
	var cmd *exec.Cmd
	switch compiler {
	case "tinygo":
		// wasm-unknown:     no WASI and no libc; the module imports only arce.js.
		// -gc=conservative: a real collector (the target defaults to leaking).
		// -scheduler=none:  the browser side never blocks; arce.js runs all effects.
		// -panic=trap:      no panic-printing machinery in the bundle.
		cmd = exec.Command("tinygo", "build", "-target=wasm-unknown", "-gc=conservative",
			"-scheduler=none", "-panic=trap", "-no-debug", "-opt=z", "-o", out, ".")
	case "go":
		cmd = exec.Command("go", "build", "-buildmode=c-shared", "-trimpath", "-ldflags=-s -w", "-o", out, ".")
		cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	default:
		return fmt.Errorf("unknown $ARCE_COMPILER %q: use tinygo or go", compiler)
	}
	cmd.Dir = target
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s build failed: %v\n%s", compiler, err, output)
	}
	return nil
}

// optimize runs Binaryen when it is installed. It is optional: it saves a
// few percent.
func optimize(path, compiler string) {
	features := []string{"--enable-bulk-memory", "--enable-sign-ext", "--enable-nontrapping-float-to-int"}
	if compiler == "tinygo" {
		if _, err := exec.LookPath("wasm-metadce"); err == nil {
			// TinyGo exports a few libc helpers nothing calls. Keep only what
			// arce.js uses.
			roots := filepath.Join(filepath.Dir(path), "roots.json")
			var graph []string
			for _, name := range []string{"memory", "_initialize", "arce_start", "arce_buf", "arce_recv"} {
				graph = append(graph, fmt.Sprintf(`{"name":%q,"export":%q,"root":true}`, name, name))
			}
			if os.WriteFile(roots, []byte("["+strings.Join(graph, ",")+"]"), 0o644) == nil {
				args := append([]string{"-f", roots, path, "-o", path}, features...)
				exec.Command("wasm-metadce", args...).Run()
				os.Remove(roots)
			}
		}
	}
	if _, err := exec.LookPath("wasm-opt"); err == nil {
		args := append([]string{"-Oz", "--converge", "--strip-producers", "--strip-target-features", path, "-o", path}, features...)
		exec.Command("wasm-opt", args...).Run()
	}
}

// sourceHash identifies a build: every emitted file, plus the compiler.
func sourceHash(target, compiler string) (string, error) {
	var files []string
	err := filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".lisette" {
			return filepath.SkipDir
		}
		name := d.Name()
		if !d.IsDir() && (strings.HasSuffix(name, ".go") || name == "go.mod" || name == "go.sum") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00", compiler)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}
		rel, _ := filepath.Rel(target, f)
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// exportClient writes the bundle to <public>/_arce for deployment without
// the source.
func exportClient(public string) error {
	target, ok := sourceDir()
	if !ok {
		return errors.New("build-client must run from the project's own binary, under target/.lisette/bin")
	}
	wasm, how, err := buildClient(target)
	if err != nil {
		return err
	}
	dir := filepath.Join(public, "_arce")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	js := newAsset(kernelJS, "")
	app := newAsset(wasm, "")
	for name, data := range map[string][]byte{
		"app.wasm": app.body, "app.wasm.gz": app.gz, "arce.js": js.body, "arce.js.gz": js.gz,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	log.Printf("arce: wrote %s (%s; %s gzipped wasm + %s gzipped js)", dir, how, kb(len(app.gz)), kb(len(js.gz)))
	return nil
}
