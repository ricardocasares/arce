// Arce HTML: a typed virtual DOM in the style of Elm's `Html msg`.
//
// A view is plain data. `Html<Msg>` can only produce messages of type
// `Msg`, so the compiler checks that every event an element can fire
// is handled by `update`.

package html

import (
	"strings"

	lisette "github.com/ivov/lisette/prelude"
)

func MakeVNodeElement[Msg any](arg0 string, arg1 []Attr[Msg], arg2 []Html[Msg]) VNode[Msg] {
	return VNode[Msg]{Tag: VNodeElement, ElementTag: arg0, Attrs: arg1, Children: arg2}
}

func MakeVNodeText[Msg any](arg0 string) VNode[Msg] {
	return VNode[Msg]{Tag: VNodeText, Text: arg0}
}

func MakeAttrKindPlain() AttrKind {
	return AttrKind{Tag: AttrKindPlain}
}

func MakeAttrKindStyle() AttrKind {
	return AttrKind{Tag: AttrKindStyle}
}

func MakeAttrKindListener() AttrKind {
	return AttrKind{Tag: AttrKindListener}
}

func MakeAttrKindSkip() AttrKind {
	return AttrKind{Tag: AttrKindSkip}
}

// A node in the virtual DOM: a one-word handle to an immutable `VNode`.
//
// Views build many nodes. Passing them by handle rather than by value
// means a child list is an array of pointers, which keeps the code the
// compiler generates for a view, and so the browser bundle, small.
type Html[Msg any] struct {
	node *VNode[Msg]
}

type VNodeTag uint8

const (
	VNodeElement VNodeTag = iota
	VNodeText
)

// What an `Html` handle points to.
type VNode[Msg any] struct {
	Tag        VNodeTag
	ElementTag string
	Attrs      []Attr[Msg]
	Children   []Html[Msg]
	Text       string
}

// Reads the node behind a handle, for pattern matching.
func NodeOf[Msg any](html Html[Msg]) VNode[Msg] {
	return *html.node
}

// Wraps a node in a handle.
func FromNode[Msg any](node VNode[Msg]) Html[Msg] {
	boxed := node
	return Html[Msg]{node: &boxed}
}

// An attribute, inline style or event listener on an element: a one-word
// handle, like `Html`. Build one with the functions in elements.lis.
type Attr[Msg any] struct {
	data *AttrData[Msg]
}

type AttrData[Msg any] struct {
	kind   AttrKind
	name   string
	value  string
	decode func(Event) lisette.Option[Msg]
}

// The attribute value, the style value, or a listener's flags.
// For listeners, reads the event. Other kinds never call it.
func makeAttr[Msg any](kind AttrKind, name, value string, decode func(Event) lisette.Option[Msg]) Attr[Msg] {
	data := AttrData[Msg]{
		kind:   kind,
		name:   name,
		value:  value,
		decode: decode,
	}
	return Attr[Msg]{data: &data}
}

type AttrKindTag uint8

const (
	AttrKindPlain AttrKindTag = iota
	AttrKindStyle
	AttrKindListener
	AttrKindSkip
)

type AttrKind struct {
	Tag AttrKindTag
}

// The parts of a DOM event that handlers can read.
type Event struct {
	Kind    string
	Value   string
	Checked bool
	Key     string
}

// The event type, e.g. `"click"` or `"keydown"`.
// `event.target.value`, for inputs, selects and textareas.
// `event.target.checked`, for checkboxes and radios.
// `event.key`, for keyboard events.
// Decodes an event from the wire format arce.js sends:
// `kind \0 checked \0 key \0 value`. The value comes last because it is
// the only field that can contain arbitrary text.
func DecodeEvent(payload string) Event {
	parts := strings.Split(payload, "\u0000")
	kind := ""
	if len(parts) > 0 {
		kind = parts[0]
	}
	ret := ""
	if len(parts) > 1 {
		ret = parts[1]
	}
	checked := ret == "1"
	key := ""
	if len(parts) > 2 {
		key = parts[2]
	}
	var value string
	if len(parts) > 3 {
		len2 := len(parts)
		value = strings.Join(parts[3:len2:len2], "\u0000")
	} else {
		value = ""
	}
	return Event{
		Kind:    kind,
		Value:   value,
		Checked: checked,
		Key:     key,
	}
}

// Transforms the messages a view produces, as in Elm's `Html.map`.
func Map[A2 any, B any](html Html[A2], f func(A2) B) Html[B] {
	subject := NodeOf(html)
	if subject.Tag == VNodeText {
		return FromNode(MakeVNodeText[B](subject.Text))
	}
	children := subject.Children
	field := subject.ElementTag
	result := make([]Attr[B], len(subject.Attrs))
	for i, a := range subject.Attrs {
		result[i] = MapAttr(a, f)
	}
	result2 := make([]Html[B], len(children))
	for i2, c := range children {
		result2[i2] = Map(c, f)
	}
	return FromNode(VNode[B]{
		Tag:        VNodeElement,
		ElementTag: field,
		Attrs:      result,
		Children:   result2,
	})
}

// Transforms the message an attribute produces.
func MapAttr[A2 any, B any](attr Attr[A2], f func(A2) B) Attr[B] {
	a := *attr.data
	decode := a.decode
	var mapped func(Event) lisette.Option[B]
	if a.kind.Tag == AttrKindListener {
		mapped = func(e Event) lisette.Option[B] {
			return lisette.OptionMap(decode(e), f)
		}
	} else {
		mapped = func(arg0 Event) lisette.Option[B] {
			return lisette.OptionFromCommaOk[B](ignore[B](arg0))
		}
	}
	return makeAttr(a.kind, a.name, a.value, mapped)
}

func ignore[Msg any](_ Event) (Msg, bool) {
	var zero Msg
	return zero, false
}

// Merges adjacent text nodes and drops empty ones, recursively.
//
// The HTML parser does the same to server-rendered markup, so the virtual
// DOM must match it exactly for hydration and path-based patches to line up.
func Normalize[Msg any](nodes []Html[Msg]) []Html[Msg] {
	out := []Html[Msg]{}
	pending := ""
	for _, html := range nodes {
		subject := NodeOf(html)
		if subject.Tag == VNodeText {
			pending += subject.Text
		} else {
			tag := subject.ElementTag
			attrs := subject.Attrs
			children := subject.Children
			if pending != "" {
				out = append(out, FromNode(MakeVNodeText[Msg](pending)))
				pending = ""
			}
			out = append(out, FromNode(VNode[Msg]{
				Tag:        VNodeElement,
				ElementTag: tag,
				Attrs:      attrs,
				Children:   Normalize(children),
			}))
		}
	}
	if pending != "" {
		out = append(out, FromNode(MakeVNodeText[Msg](pending)))
	}
	return out
}

// Flattens an element's attributes into the DOM attributes they produce.
//
// `class` values are joined with spaces, `style` entries are combined into
// one `style` attribute, and event listeners become `data-on-<event>`
// markers. arce.js reads those markers to delegate events, and their value
// holds the flags: `p` for prevent default and `s` for stop propagation.
func DomAttrs[Msg any](attrs []Attr[Msg]) []lisette.Tuple2[string, string] {
	out := []lisette.Tuple2[string, string]{}
	add := func(name, value, sep string) struct{} {
		for i := range len(out) {
			if out[i].First == name {
				existing := out[i].Second
				var merged string
				if existing == "" || sep == "" {
					merged = value
				} else {
					merged = existing + sep + value
				}
				out[i] = lisette.MakeTuple2[string, string](name, merged)
				return struct{}{}
			}
		}
		out = append(out, lisette.MakeTuple2[string, string](name, value))
		return struct{}{}
	}
	for _, handle := range attrs {
		attr := *handle.data
		switch attr.kind.Tag {
		case AttrKindPlain:
			if attr.name != "class" {
				add(attr.name, attr.value, "")
			} else if attr.value != "" {
				add("class", attr.value, " ")
			}
		case AttrKindStyle:
			add("style", attr.name+":"+attr.value, ";")
		case AttrKindListener:
			add("data-on-"+attr.name, attr.value, "")
		}
	}
	return out
}

// An element's event listeners, in order. When an element listens for the
// same event twice, the browser keeps the last one.
func Listeners[Msg any](attrs []Attr[Msg]) []lisette.Tuple2[string, func(Event) lisette.Option[Msg]] {
	out := []lisette.Tuple2[string, func(Event) lisette.Option[Msg]]{}
	for _, handle := range attrs {
		attr := *handle.data
		if attr.kind == MakeAttrKindListener() {
			out = append(out, lisette.MakeTuple2[string, func(Event) lisette.Option[Msg]](attr.name, attr.decode))
		}
	}
	return out
}
