package html

import "strings"

// Renders a node to an HTML string. Used for server-side rendering and for
// the snippets the client inserts when the shape of the DOM changes.
func Render[Msg any](node Html[Msg]) string {
	out := []string{}
	writeNode(node, &out)
	return strings.Join(out, "")
}

// Renders a list of sibling nodes.
func RenderAll[Msg any](nodes []Html[Msg]) string {
	out := []string{}
	for _, node := range nodes {
		writeNode(node, &out)
	}
	return strings.Join(out, "")
}

func writeNode[Msg any](html Html[Msg], out *[]string) {
	subject := NodeOf(html)
	if subject.Tag == VNodeText {
		arg := *out
		*out = append(arg, EscapeText(subject.Text))
	} else {
		tag := subject.ElementTag
		attrs := subject.Attrs
		children := subject.Children
		*out = append(*out, "<", tag)
		for _, item := range DomAttrs(attrs) {
			name := item.First
			value := item.Second
			if value == "" {
				*out = append(*out, " ", name)
			} else {
				arg2 := *out
				*out = append(arg2, " ", name, "=\"", EscapeAttr(value), "\"")
			}
		}
		*out = append(*out, ">")
		if IsVoid(tag) {
			return
		}
		for _, child := range children {
			writeNode(child, out)
		}
		*out = append(*out, "</", tag, ">")
	}
}

// Elements that never have children or a closing tag.
func IsVoid(tag string) bool {
	if tag == "area" || tag == "base" || tag == "br" || tag == "col" || tag == "embed" || tag == "hr" || tag == "img" || tag == "input" || tag == "link" || tag == "meta" || tag == "source" || tag == "track" || tag == "wbr" {
		return true
	}
	return false
}

// Escapes text content.
func EscapeText(s string) string {
	return escape(s, false)
}

// Escapes an attribute value written inside double quotes.
func EscapeAttr(s string) string {
	return escape(s, true)
}

func escape(s string, quotes bool) string {
	bytes := []byte(s)
	out := []byte{}
	run := 0
	for i := range len(bytes) {
		var entity string
		switch bytes[i] {
		case 38:
			entity = "&amp;"
		case 60:
			entity = "&lt;"
		case 62:
			entity = "&gt;"
		case 34:
			if quotes {
				entity = "&quot;"
			} else {
				entity = ""
			}
		default:
			entity = ""
		}
		if entity != "" {
			out = append(out, bytes[run:i]...)
			out = append(out, []byte(entity)...)
			run = i + 1
		}
	}
	if run == 0 {
		return s
	}
	out = append(out, bytes[run:]...)
	return string(out)
}
