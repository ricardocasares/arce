# Arce

The Elm Architecture for [Lisette](https://github.com/ivov/lisette): one
program, rendered on the server and resumed in the browser.

```bash
lis new myapp && cd myapp
lis add github.com/ricardocasares/arce
lis run                                   # http://localhost:8080
```

There's no build step. On startup the server compiles its own browser half
from the code Lisette emitted, caches it, and serves it.

## A counter

```lisette
import "go:strconv"

import "go:github.com/ricardocasares/arce"
import "go:github.com/ricardocasares/arce/cmd"
import "go:github.com/ricardocasares/arce/html"
import "go:github.com/ricardocasares/arce/sub"

enum Msg {
  Increment,
  Decrement,
  UrlChanged(arce.Url),
}

fn init(_url: arce.Url) -> arce.Step<int, Msg> {
  arce.Next(0, cmd.None())
}

fn update(msg: Msg, count: int) -> arce.Step<int, Msg> {
  match msg {
    Msg.Increment => arce.Next(count + 1, cmd.None()),
    Msg.Decrement => arce.Next(count - 1, cmd.None()),
    Msg.UrlChanged(_) => arce.Next(count, cmd.None()),
  }
}

fn view(count: int) -> arce.Document<Msg> {
  let body: Slice<html.Html<Msg>> = [
    html.Button([html.OnClick(Msg.Decrement)], [html.Text("-")]),
    html.Span([], [html.Text(strconv.Itoa(count))]),
    html.Button([html.OnClick(Msg.Increment)], [html.Text("+")]),
  ]
  arce.Document { Title: "Counter", Body: body }
}

fn main() {
  arce.Run(init, update, view, |_n: int| sub.None(), Msg.UrlChanged, arce.DefaultConfig)
}
```

[`examples/demo`](examples/demo) is a fuller app with routing, an HTTP and
JSON API, subscriptions, ports and nested components.

## Requirements

| Tool                            | Needed for                                                 |
| ------------------------------- | ---------------------------------------------------------- |
| `lis` 0.13+, Go                 | everything                                                 |
| [TinyGo](https://tinygo.org)    | a small browser bundle. Without it, standard Go is used (~1 MB) |
| `wasm-opt` (Binaryen), optional | a few percent smaller                                      |

`PORT` changes the port. `ARCE_COMPILER=go` or `ARCE_COMPILER=tinygo`
forces a compiler.

## What carries over from Elm

| Elm                                       | Arce                                                           |
| ----------------------------------------- | -------------------------------------------------------------- |
| `init`, `update`, `view`, `subscriptions` | the same four functions, passed to `arce.Run`                  |
| `( model, cmd )`                          | `arce.Next(model, cmd)`, an `arce.Step<Model, Msg>`           |
| Immutable model, exhaustive `case`        | Lisette's immutable bindings and exhaustive `match`            |
| `Html msg`, `Html.map`                    | `html.Html<Msg>`, `html.Map`                                   |
| `Cmd msg`, `Cmd.map`, `Cmd.batch`         | `cmd.Cmd<Msg>`, `cmd.Map`, `cmd.Batch`                         |
| `Sub msg`, `Sub.map`, `Time.every`        | `sub.Sub<Msg>`, `sub.Map`, `sub.Every`                         |
| `Http.get` + `Json.Decode`                | `cmd.GetJson(url, decoder, Msg.Loaded, Msg.Failed)` + `json.Field`, `json.Map3`, … |
| `Random.generate`, `Time.now`             | `cmd.RandomInt`, `cmd.Now`: effects, so `update` stays pure    |
| `Browser.application`, `Nav.pushUrl`      | `on_url_change` argument, `cmd.PushUrl`; links are intercepted |
| Ports                                     | `cmd.Port` / `sub.Port` ↔ `Arce.ports.subscribe` / `send` in JS |
| No runtime exceptions                     | no `nil`, no `unwrap`; failures arrive as messages             |

`update` and `view` never perform effects. They return descriptions of
them, and the runtime carries them out. The rest of the design depends on
that.

### Why the API looks the way it does

Lisette shares libraries as Go modules. Across that boundary, names become
PascalCase, and `Result`, tuples and callbacks returning `Option` aren't
representable. So:

- `init` and `update` return `arce.Next(model, cmd)` rather than a tuple.
- HTTP takes a success and a failure message, as in
  `cmd.GetJson(url, decoder, Msg.Loaded, Msg.LoadFailed)`, instead of one
  `Result`. Your `Msg` match stays exhaustive.
- Event and key filters take plain functions, such as
  `html.OnIf(event, accept, tagger)` and `sub.OnKey(" ", Msg.Toggle)`.
- `json.Decode` returns an `Option`, and `json.DecodeError` gives the reason.

Your own app code is ordinary Lisette, with tuples, `Result` and `match`.
Inside a `Document` literal, give the body a type, as in
`let body: Slice<html.Html<Msg>> = [...]`, because Lisette doesn't infer
type arguments through generic struct fields from Go modules.

## Server settings and API routes

```lisette
fn server() -> arce.Config {
  let mut store = new_store()
  arce.DefaultConfig()
    |> arce.WithHead("<link rel=\"stylesheet\" href=\"/style.css\">")
    |> arce.WithApi("/api/", |req: arce.Request| handle(&store, req))
}

fn main() {
  arce.Run(init, update, view, subscriptions, Msg.UrlChanged, server)
}
```

`server` only runs on the server, so API handlers and their data stay out
of the browser bundle. Static files are served from `public/`.

## How server rendering works

```
 server (native Go)                         browser (wasm + arce.js)
 ──────────────────                         ────────────────────────
 init(url) ─► model, cmds                   init(url) ─► model, cmds
 run server-safe effects (HTTP, now,        replay the journal: same results,
 random), record results in a journal  ──►  same order, so the same model
 view(model) ─► HTML + journal              view(model) ─► adopt the server DOM
```

1. **The server runs the effects.** `init` returns commands. The server runs
   the ones it can (HTTP, `Now`, `RandomInt`) in rounds, until nothing is
   pending or the timeout passes. Requests to your own API routes run
   in-process. Every result is recorded in a **journal** in the page.
2. **The browser replays, not refetches.** It runs the same `init` and feeds
   it the journaled results in order. Because `init` and `update` are pure,
   it reaches exactly the server's model, with no second round of requests
   and no model serialization. Effects the server didn't finish, and
   browser-only ones such as `Focus` or `PushUrl`, run normally.
3. **Hydration checks itself.** The browser kernel compares the server's
   DOM with the first view node by node, keeps it when they match, and
   repairs it (logging a warning) when they don't.

Before the bundle loads, the page is plain server-rendered HTML and links are
ordinary page loads.

## Deploying

```bash
lis build
target/.lisette/bin/myapp build-client    # writes public/_arce/
```

Ship the binary and `public/`. A binary that isn't next to its source
serves the prebuilt bundle from `public/_arce/`. `ARCE_CLIENT=/path/app.wasm`
overrides both.

## Bundle size

As reported by the server at startup (TinyGo 0.44, `wasm-opt -Oz`, gzip):

| App                                    | wasm    | arce.js | total gzipped |
| -------------------------------------- | ------- | ------- | ------------- |
| Counter (SSR, hydration, routing)      | 11.3 KB | 3.0 KB  | **14.3 KB**   |
| Demo (4 pages, HTTP+JSON, subs, ports) | 32.7 KB | 3.0 KB  | **35.7 KB**   |

For reference, Elm's figures with `--optimize` plus minification are about
[6 KB for a counter](https://discourse.elm-lang.org/t/code-splitting-and-dynamic-importing/2025)
and about [29–30 KB for elm-spa-example](https://discourse.elm-lang.org/t/comparing-uglifyjs-and-google-closure-compiler/2883/3),
a larger app. **Arce is not yet at parity.** What still separates them:

- **Monomorphization.** Go compiles a copy of each generic function per
  type, so `cmd.Map`, `html.Map` and JSON decoders are duplicated per
  component.
- **Lisette enums are flat structs.** A large `Msg` makes every copy of a
  message larger.
- **Wasm compresses about 2:1, JavaScript about 3–4:1.**

Keep app code small too:

- **Avoid f-strings in view code.** They compile to `fmt.Sprintf`, which
  adds about 10 KB. Use `+` and `strconv.Itoa`.
- **Prefer `Slice` to `Map` for small collections.** A `Map` links TinyGo's
  hashmap runtime.

## Guarantees and limits

- **Determinism is the contract.** `init`, `update`, `view` and
  `subscriptions` must be pure: read time and randomness through `cmd.Now` and
  `cmd.RandomInt`. Lisette can't enforce this, but hydration detects and
  repairs violations.
- **Children are diffed by position.** There is no keyed diffing yet.
- **Only `GET` renders pages.** API routes handle the rest.
- **Event data is limited.** Handlers see `Kind`, `Value`, `Checked` and
  `Key`. For anything else, use a port.
- Set `window.ARCE_DEBUG = true` to trace every message across the wasm
  boundary.

## Repository

```
src/                 the library, in Lisette (github.com/ricardocasares/arce)
  app.lis            Run, Next, Document, Config and responses
  runtime.lis        the deterministic update loop, shared by both sides
  server.lis         SSR, effect journaling, API routes
  client.lis         the browser driver and wire protocol
  url.lis            Url, Segments(), Param()
  html/ cmd/ sub/ json/
kernel/              github.com/ricardocasares/arce/kernel, the only hand-written Go
  server.go          net/http, static files, server-side effects
  client.go          builds, caches and serves the browser bundle
  browser.go         the wasm memory bridge to arce.js
  arce.js            the browser kernel (~3 KB gzipped), embedded minified
examples/demo/       an app using the published library
scripts/release.sh   publishes the emitted Go module as vX.Y.Z on `dist`
```

Releasing: bump `version` in `lisette.toml`, commit, and run
`scripts/release.sh`. The kernel is released separately with
`git tag kernel/vX.Y.Z`. After editing `kernel/arce.js`, run
`go generate ./kernel` to refresh `arce.min.js`.
