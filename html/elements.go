package html

import lisette "github.com/ivov/lisette/prelude"

// A text node. Its content is always escaped.
func Text[Msg any](content string) Html[Msg] {
	return FromNode(MakeVNodeText[Msg](content))
}

// An element with any tag name.
func Node[Msg any](tag string, attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return FromNode(VNode[Msg]{
		Tag:        VNodeElement,
		ElementTag: tag,
		Attrs:      attrs,
		Children:   children,
	})
}

// An element with no children, such as `input` or `img`.
func Leaf[Msg any](tag string, attrs []Attr[Msg]) Html[Msg] {
	return FromNode(VNode[Msg]{
		Tag:        VNodeElement,
		ElementTag: tag,
		Attrs:      attrs,
		Children:   []Html[Msg]{},
	})
}

func Div[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("div", attrs, children)
}

func Span[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("span", attrs, children)
}

func P[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("p", attrs, children)
}

func A[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("a", attrs, children)
}

func H1[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("h1", attrs, children)
}

func H2[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("h2", attrs, children)
}

func H3[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("h3", attrs, children)
}

func H4[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("h4", attrs, children)
}

func Header[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("header", attrs, children)
}

func Footer[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("footer", attrs, children)
}

func Main[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("main", attrs, children)
}

func Nav[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("nav", attrs, children)
}

func Section[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("section", attrs, children)
}

func Article[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("article", attrs, children)
}

func Aside[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("aside", attrs, children)
}

func Ul[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("ul", attrs, children)
}

func Ol[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("ol", attrs, children)
}

func Li[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("li", attrs, children)
}

func Strong[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("strong", attrs, children)
}

func Em[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("em", attrs, children)
}

func Small[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("small", attrs, children)
}

func Code[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("code", attrs, children)
}

func Pre[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("pre", attrs, children)
}

func Blockquote[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("blockquote", attrs, children)
}

func Button[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("button", attrs, children)
}

func Form[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("form", attrs, children)
}

func Label[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("label", attrs, children)
}

func Textarea[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("textarea", attrs, children)
}

func Select[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("select", attrs, children)
}

func Option[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("option", attrs, children)
}

func Table[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("table", attrs, children)
}

func Thead[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("thead", attrs, children)
}

func Tbody[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("tbody", attrs, children)
}

func Tr[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("tr", attrs, children)
}

func Th[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("th", attrs, children)
}

func Td[Msg any](attrs []Attr[Msg], children []Html[Msg]) Html[Msg] {
	return Node("td", attrs, children)
}

func Input[Msg any](attrs []Attr[Msg]) Html[Msg] {
	return Leaf("input", attrs)
}

func Img[Msg any](attrs []Attr[Msg]) Html[Msg] {
	return Leaf("img", attrs)
}

func Br[Msg any]() Html[Msg] {
	return Leaf("br", []Attr[Msg]{})
}

func Hr[Msg any]() Html[Msg] {
	return Leaf("hr", []Attr[Msg]{})
}

// Any attribute.
func Attribute[Msg any](name, value string) Attr[Msg] {
	return makeAttr(MakeAttrKindPlain(), name, value, func(arg0 Event) lisette.Option[Msg] {
		return lisette.OptionFromCommaOk[Msg](ignore[Msg](arg0))
	})
}

// A boolean attribute such as `disabled`: present when `on`, absent if not.
func Boolean[Msg any](name string, on bool) Attr[Msg] {
	if on {
		return Attribute[Msg](name, "")
	}
	return NoAttr[Msg]()
}

// No attribute, for when one is conditional.
func NoAttr[Msg any]() Attr[Msg] {
	return makeAttr(MakeAttrKindSkip(), "", "", func(arg0 Event) lisette.Option[Msg] {
		return lisette.OptionFromCommaOk[Msg](ignore[Msg](arg0))
	})
}

// A CSS class. Several `class` attributes on one element are combined.
func Class[Msg any](name string) Attr[Msg] {
	return Attribute[Msg]("class", name)
}

// The CSS class `name` when `on` is true, as in Elm's `classList`.
// Several `class` attributes on one element are combined.
func ClassIf[Msg any](name string, on bool) Attr[Msg] {
	if on {
		return Class[Msg](name)
	}
	return NoAttr[Msg]()
}

// One inline style declaration. Several are combined.
func Style[Msg any](property, value string) Attr[Msg] {
	return makeAttr(MakeAttrKindStyle(), property, value, func(arg0 Event) lisette.Option[Msg] {
		return lisette.OptionFromCommaOk[Msg](ignore[Msg](arg0))
	})
}

func Id[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("id", value)
}

func Href[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("href", value)
}

func Src[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("src", value)
}

func Alt[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("alt", value)
}

func Title[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("title", value)
}

func Type[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("type", value)
}

func Name[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("name", value)
}

func For[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("for", value)
}

func Placeholder[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("placeholder", value)
}

func Target[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("target", value)
}

func Rel[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("rel", value)
}

func Role[Msg any](value string) Attr[Msg] {
	return Attribute[Msg]("role", value)
}

func Aria[Msg any](name, value string) Attr[Msg] {
	return Attribute[Msg]("aria-"+name, value)
}

func Data[Msg any](name, value string) Attr[Msg] {
	return Attribute[Msg]("data-"+name, value)
}

// The value of an input. arce.js also sets the DOM property, so the field
// stays in sync with the model as the user types.
func Value[Msg any](v string) Attr[Msg] {
	return Attribute[Msg]("value", v)
}

func Checked[Msg any](on bool) Attr[Msg] {
	return Boolean[Msg]("checked", on)
}

func Selected[Msg any](on bool) Attr[Msg] {
	return Boolean[Msg]("selected", on)
}

func Disabled[Msg any](on bool) Attr[Msg] {
	return Boolean[Msg]("disabled", on)
}

func Hidden[Msg any](on bool) Attr[Msg] {
	return Boolean[Msg]("hidden", on)
}

func Autofocus[Msg any](on bool) Attr[Msg] {
	return Boolean[Msg]("autofocus", on)
}

func Required[Msg any](on bool) Attr[Msg] {
	return Boolean[Msg]("required", on)
}

// Listens for `event`, turning each occurrence into a message.
func On[Msg any](event string, tagger func(Event) Msg) Attr[Msg] {
	return makeAttr(MakeAttrKindListener(), event, "", func(e Event) lisette.Option[Msg] {
		return lisette.MakeOptionSome[Msg](tagger(e))
	})
}

// Listens for `event`, but only sends a message when `accept` says so.
// This takes the place of an Elm decoder that fails.
func OnIf[Msg any](event string, accept func(Event) bool, tagger func(Event) Msg) Attr[Msg] {
	return makeAttr(MakeAttrKindListener(), event, "", func(e Event) lisette.Option[Msg] {
		if accept(e) {
			return lisette.MakeOptionSome[Msg](tagger(e))
		}
		return lisette.MakeOptionNone[Msg]()
	})
}

// Listens for `event`, and also prevents the browser's default action or
// stops the event from reaching outer elements.
func OnWith[Msg any](event string, preventDefault, stopPropagation bool, tagger func(Event) Msg) Attr[Msg] {
	var p string
	if preventDefault {
		p = "p"
	} else {
		p = ""
	}
	var s string
	if stopPropagation {
		s = "s"
	} else {
		s = ""
	}
	return makeAttr(MakeAttrKindListener(), event, p+s, func(e Event) lisette.Option[Msg] {
		return lisette.MakeOptionSome[Msg](tagger(e))
	})
}

func OnClick[Msg any](msg Msg) Attr[Msg] {
	return On("click", func(_ Event) Msg {
		return msg
	})
}

func OnDoubleClick[Msg any](msg Msg) Attr[Msg] {
	return On("dblclick", func(_ Event) Msg {
		return msg
	})
}

func OnFocus[Msg any](msg Msg) Attr[Msg] {
	return On("focus", func(_ Event) Msg {
		return msg
	})
}

func OnBlur[Msg any](msg Msg) Attr[Msg] {
	return On("blur", func(_ Event) Msg {
		return msg
	})
}

// Fires on every keystroke with the field's current value.
func OnInput[Msg any](tagger func(string) Msg) Attr[Msg] {
	return On("input", func(e Event) Msg {
		return tagger(e.Value)
	})
}

// Fires when a select or field commits a new value.
func OnChange[Msg any](tagger func(string) Msg) Attr[Msg] {
	return On("change", func(e Event) Msg {
		return tagger(e.Value)
	})
}

// Fires when a checkbox is toggled, with its new state.
func OnCheck[Msg any](tagger func(bool) Msg) Attr[Msg] {
	return On("change", func(e Event) Msg {
		return tagger(e.Checked)
	})
}

// Fires when a form is submitted, and stops the browser from reloading.
func OnSubmit[Msg any](msg Msg) Attr[Msg] {
	return OnWith("submit", true, false, func(_ Event) Msg {
		return msg
	})
}

// Fires on every key press, with `event.key`.
func OnKeyDown[Msg any](tagger func(string) Msg) Attr[Msg] {
	return On("keydown", func(e Event) Msg {
		return tagger(e.Key)
	})
}

// Fires when `key` is pressed, e.g. `"Enter"` or `"Escape"`.
func OnKey[Msg any](key string, msg Msg) Attr[Msg] {
	return OnIf("keydown", func(e Event) bool {
		return e.Key == key
	}, func(_ Event) Msg {
		return msg
	})
}
