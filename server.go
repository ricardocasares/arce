package arce

import (
	"slices"
	"strconv"
	"strings"

	lisette "github.com/ivov/lisette/prelude"
	"github.com/ricardocasares/arce/cmd"
	"github.com/ricardocasares/arce/html"
	"github.com/ricardocasares/arce/json"
	"github.com/ricardocasares/arce/kernel"
)

// Rounds of effects SSR will follow before sending the page anyway.
const MaxRounds int = 16

func serve[Model any, Msg any](app App[Model, Msg], config Config) {
	cb := func(req Request) kernel.Response {
		return handle(app, config, req)
	}
	failure := kernel.Serve(config.addr, config.public, func(arg0 kernel.Request) kernel.Response {
		return cb(arg0)
	})
	kernel.Log(failure)
}

func handle[Model any, Msg any](app App[Model, Msg], config Config, req Request) Response {
	if res, ok := apiRoute(config, req); ok {
		return res
	}
	if req.Method != "GET" && req.Method != "HEAD" {
		return TextResponse(405, "method not allowed")
	}
	return renderPage(app, config, req)
}

// Renders the page for a request: runs `init`, follows server-side effects
// until they settle or time out, then renders `view`.
func renderPage[Model any, Msg any](app App[Model, Msg], config Config, req Request) Response {
	var href string
	if req.Query == "" {
		href = req.Path
	} else {
		href = req.Path + "?" + req.Query
	}
	rt := startRuntime(app, ParseUrl(href))
	journal := settle(&rt, config, req.Host)
	doc := app.view(rt.model)
	body := html.RenderAll(html.Normalize(doc.Body))
	entries := make([]string, len(journal))
	for i, entry := range journal {
		entries[i] = "[" + strconv.Itoa(entry.First) + "," + json.Quote(entry.Second) + "]"
	}
	page := []string{
		"<!doctype html><html lang=\"",
		html.EscapeAttr(config.lang),
		"\"><head>",
		"<meta charset=\"utf-8\">",
		"<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">",
		"<title>",
		html.EscapeText(doc.Title),
		"</title>",
		"<link rel=\"preload\" href=\"/_arce/app.wasm\" as=\"fetch\" type=\"application/wasm\" crossorigin>",
		config.head,
		"</head><body>",
		"<div id=\"arce\">",
		body,
		"</div>",
		"<script id=\"arce-journal\" type=\"application/json\">[",
		strings.Join(entries, ","),
		"]</script>",
		"<script src=\"/_arce/arce.js\" defer></script>",
		"</body></html>",
	}
	return kernel.Response{
		Status:      200,
		ContentType: "text/html; charset=utf-8",
		Body:        strings.Join(page, ""),
		Location:    "",
	}
}

// Runs server-side effects in rounds. Each round starts every pending
// effect at once, then delivers results in sequence order, which keeps the
// journal deterministic. Returns the journal: `(seq, payload)` in delivery
// order.
func settle[Model any, Msg any](rt *Runtime[Model, Msg], config Config, host string) []lisette.Tuple2[int, string] {
	journal := []lisette.Tuple2[int, string]{}
	deadline := kernel.Now() + int64(config.ssrTimeoutMs)
	rounds := 0
	for {
		var runnable []lisette.Tuple2[int, cmd.Effect]
		for _, entry := range rt.takeIssued() {
			if cmd.RunsOnServer(entry.Second) {
				runnable = append(runnable, entry)
			}
		}
		remaining := deadline - kernel.Now()
		if len(runnable) == 0 || rounds >= MaxRounds || remaining <= 0 {
			break
		}
		rounds++
		results := make(map[int]string)
		remoteSeqs := []int{}
		remote := []kernel.FetchRequest{}
		for _, item := range runnable {
			seq := item.First
			effect := item.Second
			if effect.Kind == "now" {
				results[seq] = strconv.FormatInt(kernel.Now(), 10)
			} else if effect.Kind == "random" {
				results[seq] = strconv.FormatInt(kernel.Random(), 10)
			} else {
				if len(effect.Args) >= 3 {
					method := effect.Args[0]
					url := effect.Args[1]
					body := effect.Args[2]
					headers := effect.Args[3:]
					if payload, ok := callApi(config, method, url, body, host); ok {
						results[seq] = payload
					} else {
						remoteSeqs = append(remoteSeqs, seq)
						remote = append(remote, kernel.FetchRequest{
							Method:  method,
							Url:     url,
							Body:    body,
							Headers: slices.Clone(headers),
						})
					}
				}
			}
		}
		if len(remote) != 0 {
			fetched := kernel.FetchAll("http://"+host, remote, int(remaining))
			for i, seq := range remoteSeqs {
				if i >= 0 && i < len(fetched) {
					res := fetched[i]
					if res.Done {
						results[seq] = cmd.EncodeHttp(res.Status, res.Body)
					}
				}
			}
		}
		for _, item2 := range runnable {
			seq := item2.First
			if payload, ok := results[seq]; ok {
				journal = append(journal, lisette.MakeTuple2[int, string](seq, payload))
				rt.resolve(seq, payload)
			}
		}
	}
	return journal
}

// Serves a same-origin request from the app's own API routes, in-process.
func callApi(config Config, method, url, body, host string) (string, bool) {
	if !strings.HasPrefix(url, "/") || strings.HasPrefix(url, "//") {
		return "", false
	}
	target := ParseUrl(url)
	req := kernel.Request{
		Method: method,
		Path:   target.Path,
		Query:  target.Query,
		Body:   body,
		Host:   host,
	}
	res, ok := apiRoute(config, req)
	if !ok {
		return "", false
	}
	var status int
	if res.Status == 0 {
		status = 200
	} else {
		status = res.Status
	}
	return cmd.EncodeHttp(status, res.Body), true
}
