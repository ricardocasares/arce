// Arce subscriptions: listening to the outside world, as in Elm's `Sub msg`.
//
// `subscriptions` is a function of the model. After every update the
// runtime compares the new set with the previous one, starts what is new
// and stops what is gone. Subscriptions only run in the browser.

package sub

import (
	"strconv"

	lisette "github.com/ivov/lisette/prelude"
	"github.com/ricardocasares/arce/html"
	"github.com/ricardocasares/arce/json"
)

func MakeSourceEvery(arg0 int) Source {
	return Source{Tag: SourceEvery, Every: arg0}
}

func MakeSourceWindow(arg0 string) Source {
	return Source{Tag: SourceWindow, Window: arg0}
}

func MakeSourcePort(arg0 string) Source {
	return Source{Tag: SourcePort, Port: arg0}
}

func MakeSubNone[Msg any]() Sub[Msg] {
	return Sub[Msg]{Tag: SubNone}
}

func MakeSubBatch[Msg any](arg0 []Sub[Msg]) Sub[Msg] {
	return Sub[Msg]{Tag: SubBatch, Batch: arg0}
}

func MakeSubListen[Msg any](arg0 Source, arg1 func(string) lisette.Option[Msg]) Sub[Msg] {
	return Sub[Msg]{Tag: SubListen, Listen0: arg0, Listen1: arg1}
}

type SourceTag uint8

const (
	// A timer firing every given number of milliseconds.
	SourceEvery SourceTag = iota
	// A DOM event on `window`, e.g. `"keydown"` or `"resize"`.
	SourceWindow
	// Messages JavaScript sends with `Arce.ports.send(name, data)`.
	SourcePort
)

// Something that produces events over time.
type Source struct {
	Tag    SourceTag
	Every  int
	Window string
	Port   string
}

type SubTag uint8

const (
	SubNone SubTag = iota
	SubBatch
	SubListen
)

// A subscription: sources, plus how to turn their payloads into messages.
type Sub[Msg any] struct {
	Tag     SubTag
	Batch   []Sub[Msg]
	Listen0 Source
	Listen1 func(string) lisette.Option[Msg]
}

// The identity of a source. The runtime keeps one listener per key, however
// many subscriptions share it.
func Key(source Source) string {
	switch source.Tag {
	case SourceEvery:
		return "every:" + strconv.Itoa(source.Every)
	case SourceWindow:
		return "window:" + source.Window
	default:
		return "port:" + source.Port
	}
}

// No subscriptions.
func None[Msg any]() Sub[Msg] {
	return MakeSubNone[Msg]()
}

// Several subscriptions at once.
func Batch[Msg any](subs []Sub[Msg]) Sub[Msg] {
	return MakeSubBatch(subs)
}

// Transforms the messages a subscription produces, as in Elm's `Sub.map`.
func Map[A any, B any](sub Sub[A], f func(A) B) Sub[B] {
	switch sub.Tag {
	case SubNone:
		return MakeSubNone[B]()
	case SubBatch:
		result := make([]Sub[B], len(sub.Batch))
		for i, s := range sub.Batch {
			result[i] = Map(s, f)
		}
		return MakeSubBatch(result)
	default:
		decode := sub.Listen1
		return MakeSubListen(sub.Listen0, func(payload string) lisette.Option[B] {
			return lisette.OptionMap(decode(payload), f)
		})
	}
}

// Fires every `ms` milliseconds with the current time in Unix milliseconds.
func Every[Msg any](ms int, tagger func(int64) Msg) Sub[Msg] {
	return MakeSubListen(MakeSourceEvery(ms), func(payload string) lisette.Option[Msg] {
		return lisette.OptionMap(lisette.OptionFromCommaOk[int64](json.ParseInt(payload)), tagger)
	})
}

// Listens for a DOM event on `window`.
func OnWindow[Msg any](event string, tagger func(html.Event) Msg) Sub[Msg] {
	return MakeSubListen(MakeSourceWindow(event), func(payload string) lisette.Option[Msg] {
		return lisette.MakeOptionSome[Msg](tagger(html.DecodeEvent(payload)))
	})
}

// Listens for key presses anywhere on the page, with `event.key`.
func OnKeyDown[Msg any](tagger func(string) Msg) Sub[Msg] {
	return OnWindow("keydown", func(e html.Event) Msg {
		return tagger(e.Key)
	})
}

// Fires when `key` is pressed anywhere on the page, e.g. `" "` or `"Escape"`.
func OnKey[Msg any](key string, msg Msg) Sub[Msg] {
	return MakeSubListen(MakeSourceWindow("keydown"), func(payload string) lisette.Option[Msg] {
		if html.DecodeEvent(payload).Key == key {
			return lisette.MakeOptionSome[Msg](msg)
		}
		return lisette.MakeOptionNone[Msg]()
	})
}

// Receives data JavaScript sends with `Arce.ports.send(name, data)`.
func Port[Msg any](name string, tagger func(string) Msg) Sub[Msg] {
	return MakeSubListen(MakeSourcePort(name), func(payload string) lisette.Option[Msg] {
		return lisette.MakeOptionSome[Msg](tagger(payload))
	})
}

// Flattens a subscription tree into its leaves, in order.
func Flatten[Msg any](sub Sub[Msg]) []lisette.Tuple2[Source, func(string) lisette.Option[Msg]] {
	switch sub.Tag {
	case SubNone:
		return []lisette.Tuple2[Source, func(string) lisette.Option[Msg]]{}
	case SubListen:
		source := sub.Listen0
		decode := sub.Listen1
		return []lisette.Tuple2[Source, func(string) lisette.Option[Msg]]{lisette.MakeTuple2[Source, func(string) lisette.Option[Msg]](source, decode)}
	default:
		subs := sub.Batch
		out := []lisette.Tuple2[Source, func(string) lisette.Option[Msg]]{}
		for _, s := range subs {
			out = append(out, Flatten(s)...)
		}
		return out
	}
}
