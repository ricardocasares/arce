// Package kernel is the only hand-written Go in Arce. Everything that
// depends on the platform lives here, behind build tags:
//
//   - server.go:  the HTTP server and server-side effects (net/http).
//   - browser.go: the memory bridge between the wasm module and arce.js.
//
// The Lisette code calls the same API on both platforms. Each build links
// only its own half, which keeps net/http out of the browser bundle.
package kernel

// Request is an incoming HTTP request, as seen by the Lisette server.
type Request struct {
	Method string
	Path   string
	Query  string
	Body   string
	Host   string
}

// Response is what the Lisette server answers with.
type Response struct {
	Status      int
	ContentType string
	Body        string
	Location    string
}

// FetchRequest is an HTTP effect the server runs on behalf of the app.
type FetchRequest struct {
	Method  string
	Url     string
	Body    string
	Headers []string // flattened name/value pairs
}

// FetchResult reports how a FetchRequest ended. Done is false when the
// request did not finish within the deadline; the browser runs it again.
// Status 0 means a network error, with the message in Body.
type FetchResult struct {
	Done   bool
	Status int
	Body   string
}
