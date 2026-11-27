// Arce: The Elm Architecture for Lisette, rendered on the server and
// resumed in the browser.
//
// An app is four pure functions over an immutable model:
//
//     init          : Url -> Step<Model, Msg>
//     update        : Msg, Model -> Step<Model, Msg>
//     view          : Model -> Document<Msg>
//     subscriptions : Model -> Sub<Msg>
//
// where a `Step` is the next model plus the commands to run, built with
// `arce.Next(model, cmd)`. The same program is compiled twice: as a native
// binary it serves HTML rendered from `view`, and as a WebAssembly module
// it resumes that page in the browser and keeps it in sync with the model.
//
// Apps use this package as a Go module, so its names appear in PascalCase
// (`arce.Run`, `arce.Next`). The API avoids tuples, `Result` and callbacks
// returning `Option`, which do not cross a Go module boundary in Lisette.

package arce

import (
	"strings"

	"github.com/ricardocasares/arce/cmd"
	"github.com/ricardocasares/arce/html"
	"github.com/ricardocasares/arce/json"
	"github.com/ricardocasares/arce/kernel"
	"github.com/ricardocasares/arce/sub"
)

// What `view` returns: the page title and the contents of the app root.
type Document[Msg any] struct {
	Title string
	Body  []html.Html[Msg]
}

// The result of `init` and `update`: the next model, and the commands to
// run. Elm writes this as a tuple, `( model, cmd )`.
type Step[Model any, Msg any] struct {
	model Model
	cmd   cmd.Cmd[Msg]
}

// The next model, and the commands to run.
func Next[Model any, Msg any](model Model, command cmd.Cmd[Msg]) Step[Model, Msg] {
	return Step[Model, Msg]{
		model: model,
		cmd:   command,
	}
}

type App[Model any, Msg any] struct {
	init          func(Url) Step[Model, Msg]
	update        func(Msg, Model) Step[Model, Msg]
	view          func(Model) Document[Msg]
	subscriptions func(Model) sub.Sub[Msg]
	onUrlChange   func(Url) Msg
}

// Runs an application, as in Elm's `Browser.application`: as an HTTP
// server natively, and as the client in the browser.
//
//   - `init` builds the first model from the requested URL.
//   - `update` computes the next model. It must be pure: describe effects with `cmd`.
//   - `view` renders the model. It must be pure.
//   - `subscriptions` lists what the app listens to, given the model.
//   - `on_url_change` turns a URL change (link, back button, `cmd.PushUrl`) into a message.
//   - `server` builds the server settings. It is a function so that it, and
//     whatever it sets up, such as API routes and their data, only runs on
//     the server and stays out of the browser bundle.
func Run[Model any, Msg any](init func(Url) Step[Model, Msg], update func(Msg, Model) Step[Model, Msg], view func(Model) Document[Msg], subscriptions func(Model) sub.Sub[Msg], onUrlChange func(Url) Msg, server func() Config) {
	app := App[Model, Msg]{
		init:          init,
		update:        update,
		view:          view,
		subscriptions: subscriptions,
		onUrlChange:   onUrlChange,
	}
	if kernel.IsBrowser() {
		startClient(app)
	} else {
		serve(app, server())
	}
}

// An HTTP request to the server.
type Request = kernel.Request

// An HTTP response from the server.
type Response = kernel.Response

// Server settings, built from `DefaultConfig()` with the `With…` functions:
//
//	arce.DefaultConfig()
//	  |> arce.WithHead("<link rel=\"stylesheet\" href=\"/style.css\">")
//	  |> arce.WithApi("/api/", handle_api)
type Config struct {
	addr         string
	public       string
	head         string
	lang         string
	apiPrefix    string
	api          func(Request) Response
	ssrTimeoutMs int
}

// Listens on `:$PORT` (default 8080), serves static files from `public/`,
// and has no API routes.
func DefaultConfig() Config {
	return Config{
		addr:      ":" + kernel.Env("PORT", "8080"),
		public:    kernel.Env("ARCE_PUBLIC", "public"),
		head:      "",
		lang:      "en",
		apiPrefix: "",
		api: func(_ Request) Response {
			return TextResponse(404, "not found")
		},
		ssrTimeoutMs: 2000,
	}
}

// The address to listen on, such as `:3000`.
func WithAddr(config Config, addr string) Config {
	config.addr = addr
	return config
}

// The directory of static files, relative to the project.
func WithPublic(config Config, public string) Config {
	config.public = public
	return config
}

// Extra markup for `<head>`, such as stylesheets and scripts.
func WithHead(config Config, head string) Config {
	config.head = head
	return config
}

// The page's `lang` attribute.
func WithLang(config Config, lang string) Config {
	config.lang = lang
	return config
}

// Sends requests whose path starts with `prefix` to `handler`. Commands
// that call these routes during server-side rendering run in-process.
func WithApi(config Config, prefix string, handler func(Request) Response) Config {
	config.apiPrefix = prefix
	config.api = handler
	return config
}

// How long server-side effects may take before the page is sent anyway.
// Unfinished effects run again in the browser.
func WithSsrTimeout(config Config, ms int) Config {
	config.ssrTimeoutMs = ms
	return config
}

func apiRoute(config Config, req Request) (Response, bool) {
	if config.apiPrefix == "" || !strings.HasPrefix(req.Path, config.apiPrefix) {
		var zero Response
		return zero, false
	}
	return config.api(req), true
}

// A JSON response.
func JsonResponse(status int, body json.Value) Response {
	return kernel.Response{
		Status:      status,
		ContentType: "application/json",
		Body:        json.Encode(body),
		Location:    "",
	}
}

// A plain-text response.
func TextResponse(status int, body string) Response {
	return kernel.Response{
		Status:      status,
		ContentType: "text/plain; charset=utf-8",
		Body:        body,
		Location:    "",
	}
}

// A redirect.
func Redirect(location string) Response {
	return kernel.Response{
		Status:      303,
		ContentType: "",
		Body:        "",
		Location:    location,
	}
}
