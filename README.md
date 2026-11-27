# Arce

The Elm Architecture for [Lisette](https://github.com/ivov/lisette): one
program, rendered on the server and resumed in the browser.

```lisette
fn update(msg: Msg, model: Model) -> (Model, cmd.Cmd<Msg>) {
  match msg {
    Msg.Increment => (Model { count: model.count + 1, ..model }, cmd.none()),
    Msg.Roll => (model, cmd.random_int(1, 6, Msg.Rolled)),
    Msg.Rolled(n) => (Model { rolled: Some(n), ..model }, cmd.none()),
  }
}

fn view(model: Model) -> html.Html<Msg> {
  html.div([], [
    html.button([html.on_click(Msg.Increment)], [html.text("+")]),
    html.text(strconv.Itoa(model.count)),
  ])
}
```

The same Lisette code compiles twice. As a native Go binary it serves
HTML rendered from `view`. As a small WebAssembly module it picks that page
up in the browser and keeps it in sync with the model.

## Quick start

```bash
lis run     # serves http://localhost:8080
lis test    # unit tests
```

There is no separate build step. At startup the server compiles its own
browser half from the Go source Lisette emitted into `target/`, and caches
it by a hash of that source, so it only rebuilds when the code changes.
Requests for the bundle wait for the build; pages are served right away.

| Tool                            | Needed for                                              |
| ------------------------------- | ------------------------------------------------------- |
| `lis`, Go                       | everything                                              |
| [TinyGo](https://tinygo.org)    | a small bundle. Without it, standard Go is used (~1 MB) |
| `wasm-opt` (Binaryen), optional | a few percent smaller                                   |

`PORT` changes the port. `ARCE_COMPILER=go` or `ARCE_COMPILER=tinygo` forces
a compiler.

### Deploying

```bash
lis build
target/.lisette/bin/arce build-client   # writes public/_arce/
```

Ship the binary and `public/`. A binary that isn't next to its source serves
the prebuilt bundle from `public/_arce/`. `ARCE_CLIENT=/path/app.wasm`
overrides both.

## What carries over from Elm

| Elm                                   | Arce                                                        |
| ------------------------------------- | ----------------------------------------------------------- |
| `init`, `update`, `view`, `subscriptions` | the same four functions, in `arce.App`                  |
| Immutable model                       | Lisette bindings are immutable by default                   |
| Exhaustive `case` on `Msg`            | exhaustive `match`; a missing case is a compile error       |
| `Html msg`, `Html.map`                | `html.Html<Msg>`, `html.map`                                |
| `Cmd msg`, `Cmd.map`, `Cmd.batch`     | `cmd.Cmd<Msg>`, `cmd.map`, `cmd.batch`                      |
| `Sub msg`, `Sub.map`, `Time.every`    | `sub.Sub<Msg>`, `sub.map`, `sub.every`                      |
| `Http.get` + `Json.Decode`            | `cmd.get_json` + `arce/json` decoders (`field`, `map3`, …)  |
| `Random.generate`, `Time.now`         | `cmd.random_int`, `cmd.now`: effects, so `update` stays pure |
| `Browser.application`, `Nav.pushUrl`  | `on_url_change`, `cmd.push_url`; links are intercepted      |
| Ports                                 | `cmd.port` / `sub.port` ↔ `Arce.ports.subscribe` / `send`   |
| No runtime exceptions                 | no `nil`, no `unwrap`; decoders return `Result`             |

`update` and `view` never perform effects. They return descriptions of them,
`cmd.Cmd` and `html.Html`, and the runtime carries them out. The rest of the
design depends on that.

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
   the ones it can (`http`, `now`, `random`) in rounds, until nothing is
   pending or `ssr_timeout_ms` passes. Requests to the app's own API routes
   run in-process. Every result is recorded in a **journal** embedded in the
   page.
2. **The browser replays, not refetches.** It runs the same `init` and feeds
   it the journaled results in the recorded order. Because `init` and `update`
   are pure, it reaches exactly the model the server rendered, with no second
   round of requests and no model serialisation. Effects the server didn't
   finish, and browser-only ones such as `focus` or `push_url`, run normally.
3. **Hydration checks itself.** arce.js compares the server's DOM with the
   first view node by node and keeps it when they match. If they differ, for
   example because a browser extension changed the page, it repairs the DOM
   and logs a warning.

Before the bundle loads, the page is plain server-rendered HTML and links are
ordinary page loads.

## Architecture

```
src/arce/            the framework, in Lisette
  app.lis            App, Document, Config, run
  runtime.lis        the deterministic update loop, shared by both sides
  server.lis         SSR, effect journaling, API routes
  client.lis         the browser driver and wire protocol
  url.lis            Url, segments(), param()
  html/              typed virtual DOM: elements, attributes, events, rendering
  cmd/               commands: HTTP, time, random, navigation, focus, ports
  sub/               subscriptions: every, window events, ports
  json/              JSON values, parser, Elm-style decoders
kernel/              the only hand-written Go, split by build tags:
  server.go          net/http, static files, server-side effects
  client.go          builds, caches and serves the browser bundle
  browser.go         the wasm memory bridge to arce.js
  arce.js            the browser kernel: vdom diff/patch, hydration, events,
                     effects, subscriptions, ports (~3 KB gzipped). Embedded
                     minified as arce.min.js; run `go generate` after editing
src/main.lis         the demo app: routing and page composition
src/pages/…          demo pages, each an Elm-style component
src/api/             the demo's JSON API (server only)
public/              static files
```

As in Elm, the app's logic lives in compiled code, and a small JavaScript
kernel owns the DOM. After each update, wasm sends arce.js one compact
description of the new view. arce.js diffs it against the previous one,
patches the DOM, and sends events back as message ids. Lisette never imports
`syscall/js`.

## Bundle size

As reported by the server at startup (TinyGo 0.44, `wasm-opt -Oz`, `gzip -9`):

| App                                   | wasm       | arce.js | total gzipped |
| ------------------------------------- | ---------- | ------- | ------------- |
| Counter (SSR, hydration, routing)     | 11.2 KB    | 3.0 KB  | **14.2 KB**   |
| Demo (4 pages, HTTP+JSON, subs, ports)| 32.7 KB    | 3.0 KB  | **35.8 KB**   |

For reference, Elm's figures with `--optimize` plus minification are about
[6 KB for the counter](https://discourse.elm-lang.org/t/code-splitting-and-dynamic-importing/2025)
and about [29–30 KB for elm-spa-example](https://discourse.elm-lang.org/t/comparing-uglifyjs-and-google-closure-compiler/2883/3),
a considerably larger app. **Arce is not yet at parity:** its fixed cost is
about 2.4× Elm's, and per-feature code grows faster. The table below shows
what got it this far. For comparison, the same build with standard Go
produces about 940 KB.

| Technique                                                   | Why it matters                              |
| ----------------------------------------------------------- | ------------------------------------------- |
| TinyGo `wasm-unknown`, no WASI, no libc                     | no `malloc` shim, no hashmap or RNG seed    |
| No `fmt`, `reflect`, `encoding/json` or `strconv` parsing   | `strconv.Atoi` alone pulls in ~6 KB of reflection |
| JSON numbers kept as text                                    | float parsing and formatting are pay-per-use |
| `Html` and `Attr` as one-word handles                       | view literals store pointers, not structs   |
| Effects as compact `{kind, args}` records                    | `cmd.map` copies two words                  |
| vdom diff in JavaScript                                     | the browser build has no HTML renderer      |
| Server config built by a function                           | API routes and stores drop out of the bundle |

What still separates Arce from Elm:

- **Monomorphization.** Go compiles a copy of each generic function per
  type, so `cmd.map`, `html.map` and every JSON decoder are duplicated for
  each component. Elm's runtime shares one copy.
- **Lisette enums are flat structs.** A large `Msg` type makes every copy of
  a message larger.
- **Wasm compresses about 2:1, JavaScript about 3–4:1.**

Keep app code small too:

- **Avoid f-strings in browser code.** `f"..."` compiles to `fmt.Sprintf`
  and adds about 10 KB. Use `+` and `strconv.Itoa`, like Elm's
  `String.fromInt`.
- **Prefer `Slice` to `Map` for small collections.** A `Map` links TinyGo's
  hashmap runtime.

## Guarantees and limits

- **Determinism is the contract.** `init`, `update`, `view` and
  `subscriptions` must be pure: read time and randomness through
  `cmd.now`/`cmd.random_int`, not `time.Now()`. Lisette cannot enforce this,
  but hydration detects and repairs violations.
- **Children are diffed by position.** There is no keyed diffing yet, so
  reordering a long list re-patches it.
- **Only `GET` renders pages.** Other methods go to `Config.api`.
- **Event data is limited.** Handlers see `kind`, `value`, `checked` and
  `key`. For anything else, use a port.
- Set `window.ARCE_DEBUG = true` to trace every message across the wasm
  boundary.
