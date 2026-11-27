//go:build !wasm && !tinygo.wasm

package kernel

import (
	"compress/gzip"
	"context"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// IsBrowser reports whether the program runs inside the browser.
func IsBrowser() bool { return false }

// Listen registers the handler for messages from arce.js. Browser only.
func Listen(handler func(string)) {}

// Send posts a message to arce.js. Browser only.
func Send(msg string) {}

// Log writes a line to the server log.
func Log(msg string) { log.Println(msg) }

// Now returns the current time in Unix milliseconds.
func Now() int64 { return time.Now().UnixMilli() }

// Random returns a non-negative random integer below 2^53, so it survives
// a round trip through a JavaScript number.
func Random() int64 { return rand.Int64N(1 << 53) }

// Env reads an environment variable, returning fallback when unset.
func Env(name string, fallback string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return fallback
}

// Serve listens on addr. The browser bundle is served under /_arce/ (see
// client.go). Files under public are served as static assets, using a
// precompressed .gz sibling when the client accepts gzip. Every other
// request goes to handler.
//
// Run as `<binary> build-client`, it writes the browser bundle to
// <public>/_arce for deployment, and exits.
func Serve(addr string, public string, handler func(Request) Response) string {
	public = resolvePublic(public)
	if len(os.Args) > 1 && os.Args[1] == "build-client" {
		if err := exportClient(public); err != nil {
			log.Fatalf("arce: %v", err)
		}
		os.Exit(0)
	}
	root, _ := filepath.Abs(public)
	client := startBundle(public)
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if client.serve(w, r) {
			return
		}
		if r.URL.Path != "/" && serveStatic(w, r, root) {
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		res := handler(Request{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.RawQuery,
			Body:   string(body),
			Host:   r.Host,
		})
		if res.Location != "" {
			http.Redirect(w, r, res.Location, statusOr(res.Status, http.StatusFound))
		} else {
			if res.ContentType != "" {
				w.Header().Set("Content-Type", res.ContentType)
			}
			writeMaybeGzip(w, r, statusOr(res.Status, http.StatusOK), res.Body)
		}
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Microsecond))
	})
	log.Printf("arce: listening on http://%s", displayAddr(addr))
	return http.ListenAndServe(addr, mux).Error()
}

func statusOr(status, fallback int) int {
	if status == 0 {
		return fallback
	}
	return status
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
}

func serveStatic(w http.ResponseWriter, r *http.Request, root string) bool {
	clean := filepath.Join(root, filepath.FromSlash(filepath.Clean("/"+r.URL.Path)))
	if !strings.HasPrefix(clean, root+string(filepath.Separator)) {
		return false
	}
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() {
		return false
	}
	if acceptsGzip(r) {
		if gz, err := os.Stat(clean + ".gz"); err == nil && !gz.IsDir() {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Vary", "Accept-Encoding")
			if ct := contentType(clean); ct != "" {
				w.Header().Set("Content-Type", ct)
			}
			http.ServeFile(w, r, clean+".gz")
			return true
		}
	}
	http.ServeFile(w, r, clean)
	return true
}

func contentType(path string) string {
	switch filepath.Ext(path) {
	case ".wasm":
		return "application/wasm"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	}
	return ""
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

func writeMaybeGzip(w http.ResponseWriter, r *http.Request, status int, body string) {
	if len(body) < 1024 || !acceptsGzip(r) {
		w.WriteHeader(status)
		io.WriteString(w, body)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Vary", "Accept-Encoding")
	w.WriteHeader(status)
	gz := gzip.NewWriter(w)
	io.WriteString(gz, body)
	gz.Close()
}

// FetchAll runs requests concurrently and waits at most timeoutMs for them.
// Results come back in request order. Relative URLs resolve against base.
func FetchAll(base string, reqs []FetchRequest, timeoutMs int) []FetchResult {
	results := make([]FetchResult, len(reqs))
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	baseURL, _ := url.Parse(base)
	var wg sync.WaitGroup
	for i, req := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = fetch(ctx, baseURL, req)
		}()
	}
	wg.Wait()
	return results
}

func fetch(ctx context.Context, base *url.URL, req FetchRequest) FetchResult {
	target, err := url.Parse(req.Url)
	if err != nil {
		return FetchResult{Done: true, Status: 0, Body: err.Error()}
	}
	if base != nil {
		target = base.ResolveReference(target)
	}
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	hr, err := http.NewRequestWithContext(ctx, req.Method, target.String(), body)
	if err != nil {
		return FetchResult{Done: true, Status: 0, Body: err.Error()}
	}
	for i := 0; i+1 < len(req.Headers); i += 2 {
		hr.Header.Add(req.Headers[i], req.Headers[i+1])
	}
	res, err := http.DefaultClient.Do(hr)
	if err != nil {
		if ctx.Err() != nil {
			return FetchResult{Done: false}
		}
		return FetchResult{Done: true, Status: 0, Body: err.Error()}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		if ctx.Err() != nil {
			return FetchResult{Done: false}
		}
		return FetchResult{Done: true, Status: 0, Body: err.Error()}
	}
	return FetchResult{Done: true, Status: res.StatusCode, Body: string(data)}
}
