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
	"github.com/ricardocasares/arce/sub"
)

type Session[Model any, Msg any] struct {
	rt        Runtime[Model, Msg]
	listeners []func(html.Event) lisette.Option[Msg]
	subs      []lisette.Tuple2[string, func(string) lisette.Option[Msg]]
}

// This render's listeners, indexed by listener id.
// This render's subscriptions: source key and decoder.
func startClient[Model any, Msg any](app App[Model, Msg]) {
	journal := []lisette.Tuple2[int, string]{}
	sessions := []Session[Model, Msg]{}
	kernel.Listen(func(raw string) {
		parts := strings.SplitN(raw, "\u0000", 3)
		kind := parts[0]
		first := ""
		if len(parts) > 1 {
			first = parts[1]
		}
		rest := ""
		if len(parts) > 2 {
			rest = parts[2]
		}
		if kind == "j" {
			arg := journal
			ret, ok := json.ParseInt(first)
			if !ok {
				ret = -1
			}
			journal = append(arg, lisette.MakeTuple2[int, string](int(ret), rest))
		} else if kind == "boot" {
			if len(sessions) == 0 {
				arg2 := sessions
				sessions = append(arg2, boot(app, first, journal))
				journal = []lisette.Tuple2[int, string]{}
			}
		} else if len(sessions) != 0 {
			sessions[0].receive(kind, first, rest)
		}
	})
}

func boot[Model any, Msg any](app App[Model, Msg], href string, journal []lisette.Tuple2[int, string]) Session[Model, Msg] {
	rt := startRuntime(app, ParseUrl(href))
	for _, item := range journal {
		seq := item.First
		payload := item.Second
		rt.resolve(seq, payload)
	}
	session := Session[Model, Msg]{
		rt:        rt,
		listeners: []func(html.Event) lisette.Option[Msg]{},
		subs:      []lisette.Tuple2[string, func(string) lisette.Option[Msg]]{},
	}
	result := make([]int, len(journal))
	for i, entry := range journal {
		result[i] = entry.First
	}
	session.render(result)
	return session
}

func (s *Session[Model, Msg]) receive(kind, first, rest string) {
	if kind == "event" {
		id, ok := json.ParseInt(first)
		if !ok {
			return
		}
		if int(id) < 0 || int(id) >= len(s.listeners) {
			return
		}
		decode := s.listeners[int(id)]
		subject := decode(html.DecodeEvent(rest))
		if subject.Tag != lisette.OptionSome {
			return
		}
		msg := subject.SomeVal
		s.rt.dispatch(msg)
	} else if kind == "result" {
		seq, ok := json.ParseInt(first)
		if !ok {
			return
		}
		s.rt.resolve(int(seq), rest)
	} else if kind == "url" {
		callee := s.rt.app.onUrlChange
		msg := callee(ParseUrl(first))
		s.rt.dispatch(msg)
	} else if kind == "sub" {
		for _, item := range s.subs {
			key := item.First
			decode := item.Second
			if key == first {
				subject2 := decode(rest)
				if subject2.Tag == lisette.OptionSome {
					s.rt.dispatch(subject2.SomeVal)
				}
			}
		}
	}
	s.render([]int{})
}

// Sends the current view and subscriptions, and any new effects except
// those already settled by replay.
func (s *Session[Model, Msg]) render(replayed []int) {
	doc := s.rt.app.view(s.rt.model)
	listeners := []func(html.Event) lisette.Option[Msg]{}
	parts := []string{}
	arg2 := parts
	parts = append(arg2, "[[\"view\",", json.Quote(doc.Title), ",")
	writeNodes(doc.Body, &parts, &listeners)
	parts = append(parts, ",[")
	subs := []lisette.Tuple2[string, func(string) lisette.Option[Msg]]{}
	for _, item := range sub.Flatten(s.rt.app.subscriptions(s.rt.model)) {
		source := item.First
		decode := item.Second
		key := sub.Key(source)
		var tmp lisette.Tuple2[string, string]
		switch source.Tag {
		case sub.SourceEvery:
			tmp = lisette.MakeTuple2[string, string]("every", strconv.Itoa(source.Every))
		case sub.SourceWindow:
			tmp = lisette.MakeTuple2[string, string]("window", source.Window)
		default:
			tmp = lisette.MakeTuple2[string, string]("port", source.Port)
		}
		kind := tmp.First
		arg := tmp.Second
		var sep string
		if len(subs) == 0 {
			sep = "["
		} else {
			sep = ",["
		}
		arg3 := parts
		parts = append(arg3, sep, json.Quote(key), ",\"", kind, "\",", json.Quote(arg), "]")
		subs = append(subs, lisette.MakeTuple2[string, func(string) lisette.Option[Msg]](key, decode))
	}
	parts = append(parts, "]]")
	for _, item2 := range s.rt.takeIssued() {
		seq := item2.First
		effect := item2.Second
		if slices.Contains(replayed, seq) {
			continue
		}
		arg4 := parts
		parts = append(arg4, ",[\"fx\",", strconv.Itoa(seq), ",", json.Quote(effect.Kind))
		for _, arg := range effect.Args {
			arg5 := parts
			parts = append(arg5, ",", json.Quote(arg))
		}
		parts = append(parts, "]")
		if !cmd.ReportsBack(effect) {
			s.rt.forget(seq)
		}
	}
	parts = append(parts, "]")
	s.listeners = listeners
	s.subs = subs
	kernel.Send(strings.Join(parts, ""))
}

// Writes nodes in the wire format described at the top of this file,
// collecting listeners in view order.
func writeNodes[Msg any](nodes []html.Html[Msg], out *[]string, listeners *[]func(html.Event) lisette.Option[Msg]) {
	*out = append(*out, "[")
	for i, node := range nodes {
		if i > 0 {
			*out = append(*out, ",")
		}
		subject := html.NodeOf(node)
		if subject.Tag == html.VNodeText {
			arg := *out
			*out = append(arg, json.Quote(subject.Text))
		} else {
			attrs := subject.Attrs
			children := subject.Children
			arg2 := *out
			*out = append(arg2, "[", json.Quote(subject.ElementTag), ",[")
			for key, value2 := range html.DomAttrs(attrs) {
				j := key
				name := value2.First
				value := value2.Second
				var sep string
				if j > 0 {
					sep = ","
				} else {
					sep = ""
				}
				arg3 := *out
				*out = append(arg3, sep, json.Quote(name), ",", json.Quote(value))
			}
			*out = append(*out, "],")
			writeNodes(children, out, listeners)
			*out = append(*out, ",[")
			for key2, value3 := range html.Listeners(attrs) {
				j := key2
				event := value3.First
				decode := value3.Second
				var sep string
				if j > 0 {
					sep = ","
				} else {
					sep = ""
				}
				arg4 := *out
				*out = append(arg4, sep, json.Quote(event), ",", strconv.Itoa(len(*listeners)))
				*listeners = append(*listeners, decode)
			}
			*out = append(*out, "]]")
		}
	}
	*out = append(*out, "]")
}
