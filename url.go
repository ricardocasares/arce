package arce

import (
	"strings"

	"github.com/ricardocasares/arce/json"
)

// The parts of a URL an app routes on.
type Url struct {
	Path     string
	Query    string
	Fragment string
}

// Parses an absolute or root-relative URL. The scheme and host are
// dropped, because an app only ever routes within its own origin.
func ParseUrl(raw string) Url {
	rest := raw
	if scheme := strings.Index(rest, "://"); scheme != -1 {
		base := []byte(rest)
		len2 := len(base)
		rest = string(base[scheme+3 : len2 : len2])
		var tmp string
		if slash := strings.Index(rest, "/"); slash != -1 {
			base2 := []byte(rest)
			len3 := len(base2)
			tmp = string(base2[slash:len3:len3])
		} else {
			tmp = "/"
		}
		rest = tmp
	}
	beforeHash, fragment := splitOnce(rest, "#")
	path, query := splitOnce(beforeHash, "?")
	var path2 string
	if path == "" {
		path2 = "/"
	} else {
		path2 = path
	}
	return Url{
		Path:     path2,
		Query:    query,
		Fragment: fragment,
	}
}

func splitOnce(s, sep string) (string, string) {
	i := strings.Index(s, sep)
	if i == -1 {
		return s, ""
	}
	bytes := []byte(s)
	ret := string(bytes[:i:i])
	len2 := len(bytes)
	return ret, string(bytes[i+len(sep) : len2 : len2])
}

// The decoded, non-empty path segments. `/posts/42/` gives
// `["posts", "42"]`, which reads well in a `match`:
//
//	match url.segments() {
//	  [] => Home,
//	  ["posts", id] => Post(id),
//	  _ => NotFound,
//	}
func (u Url) Segments() []string {
	var result []string
	for _, s := range strings.Split(u.Path, "/") {
		if s != "" {
			result = append(result, s)
		}
	}
	result2 := make([]string, len(result))
	for i, v := range result {
		result2[i] = PercentDecode(v)
	}
	return result2
}

// The decoded value of the first query parameter called `name`.
func (u Url) Param(name string) (string, bool) {
	for _, pair := range strings.Split(u.Query, "&") {
		k, v := splitOnce(pair, "=")
		if PercentDecode(k) == name {
			return PercentDecode(v), true
		}
	}
	return "", false
}

// The URL as a root-relative string.
func (u Url) Href() string {
	var q string
	if u.Query == "" {
		q = ""
	} else {
		q = "?" + u.Query
	}
	var f string
	if u.Fragment == "" {
		f = ""
	} else {
		f = "#" + u.Fragment
	}
	return u.Path + q + f
}

// Decodes `%XX` escapes and `+` as a space. Malformed escapes pass through.
func PercentDecode(s string) string {
	if !strings.Contains(s, "%") && !strings.Contains(s, "+") {
		return s
	}
	bytes := []byte(s)
	out := []byte{}
	i := 0
	for i < len(bytes) {
		c := bytes[i]
		if c == 43 {
			out = append(out, 32)
			i++
		} else if c == 37 && i+2 < len(bytes) && json.HexDigit(bytes[i+1]) >= 0 && json.HexDigit(bytes[i+2]) >= 0 {
			n := json.HexDigit(bytes[i+1])*16 + json.HexDigit(bytes[i+2])
			out = append(out, byte(n))
			i += 3
		} else {
			out = append(out, c)
			i++
		}
	}
	return string(out)
}

// Encodes a string for use inside a URL path segment or query value.
func PercentEncode(s string) string {
	hex := "0123456789ABCDEF"
	out := []byte{}
	for i := 0; i < len(s); i++ {
		c := s[i]
		alnum := c >= 48 && c <= 57 || c >= 65 && c <= 90 || c >= 97 && c <= 122
		if alnum || c == 45 || c == 46 || c == 95 || c == 126 {
			out = append(out, c)
		} else {
			hi := int(c >> 4)
			lo := int(c & 15)
			out = append(out, 37, hex[hi], hex[lo])
		}
	}
	return string(out)
}
