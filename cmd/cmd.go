// Arce commands: effects as data, as in Elm's `Cmd msg`.
//
// `update` never performs side effects. It returns a `Cmd` that describes
// them, and the runtime executes it. On the server that means `net/http`
// and the system clock. In the browser it means `fetch`, timers and the
// History API, all run by arce.js.
//
// Because effects are data, the server can record their results during
// server-side rendering. The browser then replays those results instead of
// fetching again, and reaches exactly the model the server rendered.

package cmd

import (
	"strconv"
	"strings"

	lisette "github.com/ivov/lisette/prelude"
	"github.com/ricardocasares/arce/json"
)

func MakeCmdNone[Msg any]() Cmd[Msg] {
	return Cmd[Msg]{Tag: CmdNone}
}

func MakeCmdBatch[Msg any](arg0 []Cmd[Msg]) Cmd[Msg] {
	return Cmd[Msg]{Tag: CmdBatch, Batch: arg0}
}

func MakeCmdPerform[Msg any](arg0 Effect, arg1 func(string) lisette.Option[Msg]) Cmd[Msg] {
	return Cmd[Msg]{Tag: CmdPerform, Perform0: arg0, Perform1: arg1}
}

// A side effect, as plain data: a kind and its string arguments. Effects
// carry no functions, so the runtime can run them anywhere and send them
// over the wire. Build them with the functions below.
//
// | kind      | args                                   | result      |
// | --------- | -------------------------------------- | ----------- |
// | `msg`     |                                        | (immediate) |
// | `http`    | method, url, body, header pairs...     | status|body |
// | `now`     |                                        | Unix ms     |
// | `random`  |                                        | 0 ≤ n < 2⁵³ |
// | `after`   | milliseconds                           | empty       |
// | `push`    | url                                    | none        |
// | `replace` | url                                    | none        |
// | `load`    | url                                    | none        |
// | `back`    | steps                                  | none        |
// | `focus`   | element id                             | none        |
// | `blur`    | element id                             | none        |
// | `port`    | port name, data                        | none        |
type Effect struct {
	Kind string
	Args []string
}

type CmdTag uint8

const (
	CmdNone CmdTag = iota
	CmdBatch
	// Runs an effect, then decodes its result payload into an optional message.
	CmdPerform
)

// A command: zero or more effects, plus how to turn their results into
// messages.
//
// The variants hold no `Msg` directly, only functions that produce one.
// That keeps `Cmd` small however large an app's `Msg` type grows.
type Cmd[Msg any] struct {
	Tag      CmdTag
	Batch    []Cmd[Msg]
	Perform0 Effect
	Perform1 func(string) lisette.Option[Msg]
}

// Reports whether the server can run `effect` during server-side rendering.
// The server records the results of these effects and the browser replays
// them. All other effects only run in the browser.
func RunsOnServer(effect2 Effect) bool {
	return effect2.Kind == "http" || effect2.Kind == "now" || effect2.Kind == "random"
}

// Reports whether running `effect` produces a result.
func ReportsBack(effect2 Effect) bool {
	return RunsOnServer(effect2) || effect2.Kind == "after"
}

// A command that does nothing.
func None[Msg any]() Cmd[Msg] {
	return MakeCmdNone[Msg]()
}

// Runs several commands. Their order is preserved.
func Batch[Msg any](cmds []Cmd[Msg]) Cmd[Msg] {
	return MakeCmdBatch(cmds)
}

// Sends `msg` to `update` right after the current update finishes.
func Dispatch[Msg any](msg Msg) Cmd[Msg] {
	return MakeCmdPerform(effect("msg", []string{}), func(_ string) lisette.Option[Msg] {
		return lisette.MakeOptionSome[Msg](msg)
	})
}

// Transforms the messages a command produces, as in Elm's `Cmd.map`.
func Map[A any, B any](cmd Cmd[A], f func(A) B) Cmd[B] {
	switch cmd.Tag {
	case CmdNone:
		return MakeCmdNone[B]()
	case CmdBatch:
		result := make([]Cmd[B], len(cmd.Batch))
		for i, c := range cmd.Batch {
			result[i] = Map(c, f)
		}
		return MakeCmdBatch(result)
	default:
		decode := cmd.Perform1
		return MakeCmdPerform(cmd.Perform0, func(payload string) lisette.Option[B] {
			return lisette.OptionMap(decode(payload), f)
		})
	}
}

func effect(kind string, args []string) Effect {
	return Effect{
		Kind: kind,
		Args: args,
	}
}

func fire[Msg any](kind string, args []string) Cmd[Msg] {
	return MakeCmdPerform(effect(kind, args), func(_ string) lisette.Option[Msg] {
		return lisette.MakeOptionNone[Msg]()
	})
}

// Why an HTTP request failed, as in Elm's `Http.Error`.
//
// `status` is 0 when the request never completed (DNS, connection or CORS
// failure), and the HTTP status otherwise. `message` says what went wrong:
// the network error, the response body of a non-2xx answer, or why the
// body could not be decoded. `bad_body` is true in that last case.
type HttpError struct {
	Status  int
	Message string
	BadBody bool
}

// One HTTP header.
type Header struct {
	Name  string
	Value string
}

// A request with full control over method, headers and body.
type HttpRequest struct {
	Method  string
	Url     string
	Headers []Header
	Body    string
}

// Sends `req`. A 2xx response body goes to `on_ok`; any failure goes to
// `on_err`. Elm passes one `Result` instead; two functions keep the API
// usable from Lisette apps, where `Result` does not cross package bounds.
func Request[Msg any](req HttpRequest, onOk func(string) Msg, onErr func(HttpError) Msg) Cmd[Msg] {
	args := []string{req.Method, req.Url, req.Body}
	for _, header := range req.Headers {
		args = append(args, header.Name, header.Value)
	}
	return MakeCmdPerform(effect("http", args), func(payload string) lisette.Option[Msg] {
		subject := decodeHttp(payload)
		if subject.Tag == lisette.ResultOk {
			return lisette.MakeOptionSome[Msg](onOk(subject.OkVal))
		}
		return lisette.MakeOptionSome[Msg](onErr(subject.ErrVal))
	})
}

// `GET url`, expecting a text body.
func Get[Msg any](url string, onOk func(string) Msg, onErr func(HttpError) Msg) Cmd[Msg] {
	return Request(HttpRequest{
		Method:  "GET",
		Url:     url,
		Headers: []Header{},
		Body:    "",
	}, onOk, onErr)
}

// `GET url`, decoding the JSON body with `decoder`.
func GetJson[T any, Msg any](url string, decoder json.Decoder[T], onOk func(T) Msg, onErr func(HttpError) Msg) Cmd[Msg] {
	return Get(url, func(body string) Msg {
		return expectJson(body, decoder, onOk, onErr)
	}, onErr)
}

// `POST url` with a JSON body, decoding the JSON response with `decoder`.
func PostJson[T any, Msg any](url string, body json.Value, decoder json.Decoder[T], onOk func(T) Msg, onErr func(HttpError) Msg) Cmd[Msg] {
	req := HttpRequest{
		Method: "POST",
		Url:    url,
		Headers: []Header{{
			Name:  "Content-Type",
			Value: "application/json",
		}},
		Body: json.Encode(body),
	}
	return Request(req, func(text string) Msg {
		return expectJson(text, decoder, onOk, onErr)
	}, onErr)
}

func expectJson[T any, Msg any](body string, decoder json.Decoder[T], onOk func(T) Msg, onErr func(HttpError) Msg) Msg {
	subject := json.DecodeResult(decoder, body)
	if subject.Tag == lisette.ResultOk {
		return onOk(subject.OkVal)
	}
	return onErr(HttpError{
		Status:  200,
		Message: subject.ErrVal,
		BadBody: true,
	})
}

// A one-line description of an HTTP failure.
func DescribeError(e HttpError) string {
	if e.Status == 0 {
		return "network error: " + e.Message
	} else if e.BadBody {
		return "unexpected response: " + e.Message
	}
	return "the server answered " + strconv.Itoa(e.Status)
}

// Encodes an HTTP result payload as `status|body`. Status 0 means a
// network error, with the message as the body.
func EncodeHttp(status int, body string) string {
	return strconv.Itoa(status) + "|" + body
}

func decodeHttp(payload string) lisette.Result[string, HttpError] {
	bar := strings.Index(payload, "|")
	if bar == -1 {
		return lisette.MakeResultErr[string, HttpError](HttpError{
			Status:  0,
			Message: "malformed response",
			BadBody: false,
		})
	}
	bytes := []byte(payload)
	ret, ok := json.ParseInt(string(bytes[:bar:bar]))
	if !ok {
		ret = 0
	}
	status := int(ret)
	len2 := len(bytes)
	body := string(bytes[bar+1 : len2 : len2])
	if status >= 200 && status <= 299 {
		return lisette.MakeResultOk[string, HttpError](body)
	}
	return lisette.MakeResultErr[string, HttpError](HttpError{
		Status:  status,
		Message: body,
		BadBody: false,
	})
}

// Reads the current time in Unix milliseconds.
func Now[Msg any](tagger func(int64) Msg) Cmd[Msg] {
	return MakeCmdPerform(effect("now", []string{}), func(payload string) lisette.Option[Msg] {
		return lisette.OptionMap(lisette.OptionFromCommaOk[int64](json.ParseInt(payload)), tagger)
	})
}

// Picks a random integer in `low..=high`.
func RandomInt[Msg any](low, high int, tagger func(int) Msg) Cmd[Msg] {
	return MakeCmdPerform(effect("random", []string{}), func(payload string) lisette.Option[Msg] {
		seed, ok := json.ParseInt(payload)
		if !ok {
			return lisette.MakeOptionNone[Msg]()
		}
		span := int64(high - low + 1)
		if span <= 0 {
			return lisette.MakeOptionSome[Msg](tagger(low))
		}
		offset := int(seed % span)
		return lisette.MakeOptionSome[Msg](tagger(low + offset))
	})
}

// Sends `msg` after `ms` milliseconds. Browser only.
func After[Msg any](ms int, msg Msg) Cmd[Msg] {
	return MakeCmdPerform(effect("after", []string{strconv.Itoa(ms)}), func(_ string) lisette.Option[Msg] {
		return lisette.MakeOptionSome[Msg](msg)
	})
}

// Adds a history entry. The app then receives `on_url_change`.
func PushUrl[Msg any](url string) Cmd[Msg] {
	return fire[Msg]("push", []string{url})
}

// Replaces the current history entry. The app then receives `on_url_change`.
func ReplaceUrl[Msg any](url string) Cmd[Msg] {
	return fire[Msg]("replace", []string{url})
}

// Navigates away with a full page load.
func Load[Msg any](url string) Cmd[Msg] {
	return fire[Msg]("load", []string{url})
}

// Goes back `steps` entries in history.
func Back[Msg any](steps int) Cmd[Msg] {
	return fire[Msg]("back", []string{strconv.Itoa(steps)})
}

// Focuses the element with the given id.
func Focus[Msg any](id string) Cmd[Msg] {
	return fire[Msg]("focus", []string{id})
}

// Removes focus from the element with the given id.
func Blur[Msg any](id string) Cmd[Msg] {
	return fire[Msg]("blur", []string{id})
}

// Sends `data` to JavaScript code subscribed with
// `Arce.ports.subscribe(name, fn)`.
func Port[Msg any](name, data string) Cmd[Msg] {
	return fire[Msg]("port", []string{name, data})
}
