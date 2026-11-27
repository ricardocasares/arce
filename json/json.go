// Arce JSON: values, a small parser, an encoder and Elm-style decoders.
//
// The browser bundle never links `encoding/json` or `reflect`. Data
// crosses the boundary through explicit decoders, as in Elm's
// `Json.Decode`, so a malformed response becomes an `Err`, never a crash.

package json

import (
	"math"
	"strconv"
	"strings"

	lisette "github.com/ivov/lisette/prelude"
)

func MakeValueNull() Value {
	return Value{Tag: ValueNull}
}

func MakeValueBool(arg0 bool) Value {
	return Value{Tag: ValueBool, Bool: arg0}
}

func MakeValueNumber(arg0 string) Value {
	return Value{Tag: ValueNumber, Number: arg0}
}

func MakeValueStr(arg0 string) Value {
	return Value{Tag: ValueStr, Str: arg0}
}

func MakeValueList(arg0 []Value) Value {
	return Value{Tag: ValueList, List: arg0}
}

func MakeValueObject(arg0 []lisette.Tuple2[string, Value]) Value {
	return Value{Tag: ValueObject, Object: arg0}
}

type ValueTag uint8

const (
	ValueNull ValueTag = iota
	ValueBool
	ValueNumber
	ValueStr
	ValueList
	ValueObject
)

// A JSON value. Object keys keep their source order.
//
// Numbers keep their source text. They convert only when decoded, so
// large integers stay exact, and float conversion, which is costly in the
// browser bundle, is linked only by apps that decode or encode floats.
type Value struct {
	Tag    ValueTag
	Bool   bool
	Number string
	Str    string
	List   []Value
	Object []lisette.Tuple2[string, Value]
}

// A decoder turns a `Value` into a `T`, or explains why it cannot. Build
// one from `Str()`, `Integer()`, `Field(...)`, `Map3(...)` and friends.
type Decoder[T any] struct {
	run func(Value) lisette.Result[T, string]
}

func decoder[T any](run func(Value) lisette.Result[T, string]) Decoder[T] {
	return Decoder[T]{run: run}
}

// Parses a JSON document.
func Parse(src string) lisette.Result[Value, string] {
	p := Parser{
		src: []byte(src),
		pos: 0,
	}
	p.skipWs()
	check := p.value()
	if check.Tag != lisette.ResultOk {
		return check
	}
	value := check.OkVal
	p.skipWs()
	if p.pos != len(p.src) {
		return lisette.MakeResultErr[Value, string]("unexpected trailing input at byte " + strconv.Itoa(p.pos))
	}
	return lisette.MakeResultOk[Value, string](value)
}

type Parser struct {
	src []byte
	pos int
}

func (p *Parser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *Parser) skipWs() {
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if c == 32 || c == 9 || c == 10 || c == 13 {
			p.pos++
		} else {
			return
		}
	}
}

func (p *Parser) fail(what string) string {
	return "expected " + what + " at byte " + strconv.Itoa(p.pos)
}

func (p *Parser) hasPrefix(word string) bool {
	end := p.pos + len(word)
	return end <= len(p.src) && string(p.src[p.pos:end:end]) == word
}

func (p *Parser) literal(word string, value Value) lisette.Result[Value, string] {
	if p.hasPrefix(word) {
		p.pos += len(word)
		return lisette.MakeResultOk[Value, string](value)
	}
	return lisette.MakeResultErr[Value, string](p.fail(word))
}

func (p *Parser) value() lisette.Result[Value, string] {
	c := p.peek()
	if c == 123 {
		return p.object()
	} else if c == 91 {
		return p.list()
	} else if c == 34 {
		check := p.readString()
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[Value, string](check.ErrVal)
		}
		s := check.OkVal
		return lisette.MakeResultOk[Value, string](MakeValueStr(s))
	} else if c == 116 {
		return p.literal("true", MakeValueBool(true))
	} else if c == 102 {
		return p.literal("false", MakeValueBool(false))
	} else if c == 110 {
		return p.literal("null", MakeValueNull())
	}
	return p.number()
}

// Scans a number per the JSON grammar: `-? int frac? exp?`.
func (p *Parser) number() lisette.Result[Value, string] {
	start := p.pos
	if p.peek() == 45 {
		p.pos++
	}
	if p.digits() == 0 {
		return lisette.MakeResultErr[Value, string](p.fail("a value"))
	}
	if p.peek() == 46 {
		p.pos++
		if p.digits() == 0 {
			return lisette.MakeResultErr[Value, string](p.fail("a digit"))
		}
	}
	e := p.peek()
	if e == 101 || e == 69 {
		p.pos++
		sign := p.peek()
		if sign == 43 || sign == 45 {
			p.pos++
		}
		if p.digits() == 0 {
			return lisette.MakeResultErr[Value, string](p.fail("a digit"))
		}
	}
	return lisette.MakeResultOk[Value, string](MakeValueNumber(string(p.src[start:p.pos:p.pos])))
}

func (p *Parser) digits() int {
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] >= 48 && p.src[p.pos] <= 57 {
		p.pos++
	}
	return p.pos - start
}

func (p *Parser) readString() lisette.Result[string, string] {
	p.pos++
	out := []byte{}
	run := p.pos
	for {
		if p.pos >= len(p.src) {
			return lisette.MakeResultErr[string, string](p.fail("closing quote"))
		}
		c := p.src[p.pos]
		if c == 34 {
			out = append(out, p.src[run:p.pos]...)
			p.pos++
			return lisette.MakeResultOk[string, string](string(out))
		}
		if c != 92 {
			p.pos++
			continue
		}
		out = append(out, p.src[run:p.pos]...)
		p.pos++
		esc := p.peek()
		p.pos++
		if esc == 117 {
			check := p.unicodeEscape()
			if check.Tag != lisette.ResultOk {
				return lisette.MakeResultErr[string, string](check.ErrVal)
			}
			r := check.OkVal
			rs := []rune{r}
			encoded := string(rs)
			out = append(out, []byte(encoded)...)
		} else {
			var decoded byte
			switch esc {
			case 110:
				decoded = 10
			case 116:
				decoded = 9
			case 114:
				decoded = 13
			case 98:
				decoded = 8
			case 102:
				decoded = 12
			default:
				decoded = esc
			}
			out = append(out, decoded)
		}
		run = p.pos
	}
}

func (p *Parser) hex4() lisette.Result[int, string] {
	if p.pos+4 > len(p.src) {
		return lisette.MakeResultErr[int, string](p.fail("four hex digits"))
	}
	n := 0
	for i := range 4 {
		d := HexDigit(p.src[p.pos+i])
		if d < 0 {
			return lisette.MakeResultErr[int, string](p.fail("four hex digits"))
		}
		n = n*16 + d
	}
	p.pos += 4
	return lisette.MakeResultOk[int, string](n)
}

func (p *Parser) unicodeEscape() lisette.Result[rune, string] {
	check := p.hex4()
	if check.Tag != lisette.ResultOk {
		return lisette.MakeResultErr[rune, string](check.ErrVal)
	}
	hi := check.OkVal
	if hi >= 55296 && hi <= 56319 && p.hasPrefix("\\u") {
		p.pos += 2
		check2 := p.hex4()
		if check2.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[rune, string](check2.ErrVal)
		}
		lo := check2.OkVal
		if lo >= 56320 && lo <= 57343 {
			combined := 65536 + (hi-55296)*1024 + (lo - 56320)
			return lisette.MakeResultOk[rune, string](rune(combined))
		}
		return lisette.MakeResultOk[rune, string](rune(65533))
	}
	return lisette.MakeResultOk[rune, string](rune(hi))
}

func (p *Parser) list() lisette.Result[Value, string] {
	p.pos++
	items := []Value{}
	p.skipWs()
	if p.peek() == 93 {
		p.pos++
		return lisette.MakeResultOk[Value, string](MakeValueList(items))
	}
	for {
		p.skipWs()
		check := p.value()
		if check.Tag != lisette.ResultOk {
			return check
		}
		item := check.OkVal
		items = append(items, item)
		p.skipWs()
		c := p.peek()
		p.pos++
		if c == 93 {
			return lisette.MakeResultOk[Value, string](MakeValueList(items))
		}
		if c != 44 {
			p.pos--
			return lisette.MakeResultErr[Value, string](p.fail("',' or ']'"))
		}
	}
}

func (p *Parser) object() lisette.Result[Value, string] {
	p.pos++
	fields := []lisette.Tuple2[string, Value]{}
	p.skipWs()
	if p.peek() == 125 {
		p.pos++
		return lisette.MakeResultOk[Value, string](MakeValueObject(fields))
	}
	for {
		p.skipWs()
		if p.peek() != 34 {
			return lisette.MakeResultErr[Value, string](p.fail("an object key"))
		}
		check := p.readString()
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[Value, string](check.ErrVal)
		}
		key := check.OkVal
		p.skipWs()
		if p.peek() != 58 {
			return lisette.MakeResultErr[Value, string](p.fail("':'"))
		}
		p.pos++
		p.skipWs()
		check2 := p.value()
		if check2.Tag != lisette.ResultOk {
			return check2
		}
		item := check2.OkVal
		fields = append(fields, lisette.MakeTuple2[string, Value](key, item))
		p.skipWs()
		c := p.peek()
		p.pos++
		if c == 125 {
			return lisette.MakeResultOk[Value, string](MakeValueObject(fields))
		}
		if c != 44 {
			p.pos--
			return lisette.MakeResultErr[Value, string](p.fail("',' or '}'"))
		}
	}
}

// Parses a decimal integer with an optional leading `-`.
func ParseInt(s string) (int64, bool) {
	n := len(s)
	if n == 0 || n > 19 {
		return 0, false
	}
	negative := s[0] == 45
	var start int
	if negative {
		start = 1
	} else {
		start = 0
	}
	if start == n {
		return 0, false
	}
	var value int64 = 0
	for i := start; i < n; i++ {
		c := s[i]
		if c < 48 || c > 57 {
			return 0, false
		}
		digit := c - 48
		value = value*10 + int64(digit)
	}
	var signed int64
	if negative {
		signed = -value
	} else {
		signed = value
	}
	return signed, true
}

// The value of a hexadecimal digit, or -1.
func HexDigit(c byte) int {
	n := int(c)
	if n >= 48 && n <= 57 {
		return n - 48
	} else if n >= 97 && n <= 102 {
		return n - 87
	} else if n >= 65 && n <= 70 {
		return n - 55
	}
	return -1
}

// Encodes a value as compact JSON.
func Encode(value Value) string {
	switch value.Tag {
	case ValueNull:
		return "null"
	case ValueBool:
		if value.Bool {
			return "true"
		}
		return "false"
	case ValueNumber:
		return value.Number
	case ValueStr:
		return Quote(value.Str)
	case ValueList:
		result := make([]string, len(value.List))
		for i, v := range value.List {
			result[i] = Encode(v)
		}
		return "[" + strings.Join(result, ",") + "]"
	default:
		parts := make([]string, len(value.Object))
		for i2, field := range value.Object {
			parts[i2] = Quote(field.First) + ":" + Encode(field.Second)
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
}

// Quotes a string as a JSON string literal. `<`, `>` and `&` are escaped
// too, so the output is safe inside an HTML `<script>` element.
func Quote(s string) string {
	out := []byte{}
	out = append(out, 34)
	run := 0
	hex := "0123456789abcdef"
	bytes := []byte(s)
	for i := range len(bytes) {
		c := bytes[i]
		plain := c >= 32 && c != 34 && c != 92 && c != 60 && c != 62 && c != 38
		if plain {
			continue
		}
		out = append(out, bytes[run:i]...)
		run = i + 1
		if c == 34 {
			out = append(out, 92, 34)
		} else if c == 92 {
			out = append(out, 92, 92)
		} else if c == 10 {
			out = append(out, 92, 110)
		} else if c == 13 {
			out = append(out, 92, 114)
		} else if c == 9 {
			out = append(out, 92, 116)
		} else {
			hi := int(c >> 4)
			lo := int(c & 15)
			out = append(out, 92, 117, 48, 48, hex[hi], hex[lo])
		}
	}
	out = append(out, bytes[run:]...)
	out = append(out, 34)
	return string(out)
}

// One key and value of a JSON object.
type Member struct {
	Key   string
	Value Value
}

// A key and value, for `Object`.
func Entry(key string, value Value) Member {
	return Member{
		Key:   key,
		Value: value,
	}
}

// Builds a JSON object. Keys keep their order.
func Object(entries []Member) Value {
	result := make([]lisette.Tuple2[string, Value], len(entries))
	for i, e := range entries {
		result[i] = lisette.MakeTuple2[string, Value](e.Key, e.Value)
	}
	return MakeValueObject(result)
}

// Builds a JSON string.
func OfString(s string) Value {
	return MakeValueStr(s)
}

// Builds a JSON number from an `int`.
func OfInt(n int) Value {
	return MakeValueNumber(strconv.Itoa(n))
}

// Builds a JSON number from a `float64`. Non-finite values become `null`.
func OfFloat(f float64) Value {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return MakeValueNull()
	}
	g := ("g")[0]
	return MakeValueNumber(strconv.FormatFloat(f, g, -1, 64))
}

// Builds a JSON boolean.
func OfBool(b bool) Value {
	return MakeValueBool(b)
}

// Builds `null`.
func Null() Value {
	return MakeValueNull()
}

// Builds a JSON array by encoding each item.
func OfList[T any](items []T, encoder func(T) Value) Value {
	result := make([]Value, len(items))
	for i, v := range items {
		result[i] = encoder(v)
	}
	return MakeValueList(result)
}

// Parses `src` and decodes it, or gives `None` if either step fails.
// `DecodeError` says why.
func Decode[T any](d Decoder[T], src string) (T, bool) {
	v := DecodeResult(d, src).Ok()
	if v.Tag == lisette.OptionSome {
		return v.SomeVal, true
	}
	var zero T
	return zero, false
}

// Why `Decode` failed, or `""` when it succeeds.
func DecodeError[T any](d Decoder[T], src string) string {
	subject := DecodeResult(d, src)
	if subject.Tag == lisette.ResultOk {
		return ""
	}
	return subject.ErrVal
}

// Parses and decodes, with the reason for any failure. For use inside
// Arce: `Result` does not cross into apps.
func DecodeResult[T any](d Decoder[T], src string) lisette.Result[T, string] {
	check := Parse(src)
	if check.Tag != lisette.ResultOk {
		return lisette.MakeResultErr[T, string](check.ErrVal)
	}
	value := check.OkVal
	return d.run(value)
}

// Runs a decoder on a value already parsed.
func DecodeValue[T any](d Decoder[T], value Value) (T, bool) {
	v := d.run(value).Ok()
	if v.Tag == lisette.OptionSome {
		return v.SomeVal, true
	}
	var zero T
	return zero, false
}

// Decodes a JSON string.
func Str() Decoder[string] {
	return decoder(func(value Value) lisette.Result[string, string] {
		if value.Tag == ValueStr {
			return lisette.MakeResultOk[string, string](value.Str)
		}
		return lisette.MakeResultErr[string, string]("expected a string")
	})
}

// Decodes a JSON number with no fractional part. `3.0` counts as `3`.
func Integer() Decoder[int] {
	return decoder(readInteger)
}

func readInteger(value Value) lisette.Result[int, string] {
	if value.Tag != ValueNumber {
		return lisette.MakeResultErr[int, string]("expected an integer")
	}
	raw := value.Number
	var whole string
	if dot := strings.Index(raw, "."); dot != -1 {
		bytes := []byte(raw)
		len2 := len(bytes)
		fraction := string(bytes[dot+1 : len2 : len2])
		if strings.Trim(fraction, "0") != "" {
			return lisette.MakeResultErr[int, string]("expected an integer, got " + raw)
		}
		whole = string(bytes[:dot:dot])
	} else {
		whole = raw
	}
	if n, ok := ParseInt(whole); ok {
		return lisette.MakeResultOk[int, string](int(n))
	}
	return lisette.MakeResultErr[int, string]("expected an integer, got " + raw)
}

// Decodes any JSON number.
func Float() Decoder[float64] {
	return decoder(func(value Value) lisette.Result[float64, string] {
		if value.Tag != ValueNumber {
			return lisette.MakeResultErr[float64, string]("expected a number")
		}
		raw := value.Number
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return lisette.MakeResultErr[float64, string]("expected a number, got " + raw)
		}
		return lisette.MakeResultOk[float64, string](f)
	})
}

// Decodes a JSON boolean.
func Boolean() Decoder[bool] {
	return decoder(func(value Value) lisette.Result[bool, string] {
		if value.Tag == ValueBool {
			return lisette.MakeResultOk[bool, string](value.Bool)
		}
		return lisette.MakeResultErr[bool, string]("expected a boolean")
	})
}

// Passes the raw value through.
func Raw() Decoder[Value] {
	return decoder(lisette.MakeResultOk[Value, string])
}

// Decodes the field `name` of an object with `d`.
func Field[T any](name string, d Decoder[T]) Decoder[T] {
	return decoder(func(value Value) lisette.Result[T, string] {
		if found, ok := lookup(value, name); ok {
			subject := d.run(found)
			if subject.Tag == lisette.ResultOk {
				return lisette.MakeResultOk[T, string](subject.OkVal)
			}
			return lisette.MakeResultErr[T, string]("at field '" + name + "': " + subject.ErrVal)
		}
		return lisette.MakeResultErr[T, string]("missing field '" + name + "'")
	})
}

// Decodes the field `name` with `d`, or gives `fallback` when the field
// is missing or `null`.
func FieldOr[T any](name string, fallback T, d Decoder[T]) Decoder[T] {
	return decoder(func(value Value) lisette.Result[T, string] {
		subject := lisette.OptionFromCommaOk[Value](lookup(value, name))
		if subject.Tag == lisette.OptionSome && subject.SomeVal.Tag == ValueNull || subject.Tag == lisette.OptionNone {
			return lisette.MakeResultOk[T, string](fallback)
		}
		subject2 := d.run(subject.SomeVal)
		if subject2.Tag == lisette.ResultOk {
			return lisette.MakeResultOk[T, string](subject2.OkVal)
		}
		return lisette.MakeResultErr[T, string]("at field '" + name + "': " + subject2.ErrVal)
	})
}

func lookup(value Value, name string) (Value, bool) {
	if value.Tag != ValueObject {
		return Value{}, false
	}
	fields := value.Object
	i := len(fields) - 1
	for i >= 0 {
		if fields[i].First == name {
			return fields[i].Second, true
		}
		i--
	}
	return Value{}, false
}

// Decodes a JSON array, running `d` on every item.
func ListOf[T any](d Decoder[T]) Decoder[[]T] {
	return decoder(func(value Value) lisette.Result[[]T, string] {
		if value.Tag != ValueList {
			return lisette.MakeResultErr[[]T, string]("expected an array")
		}
		items := value.List
		out := []T{}
		for i, item := range items {
			subject := d.run(item)
			if subject.Tag == lisette.ResultErr {
				e := subject.ErrVal
				return lisette.MakeResultErr[[]T, string]("at index " + strconv.Itoa(i) + ": " + e)
			}
			out = append(out, subject.OkVal)
		}
		return lisette.MakeResultOk[[]T, string](out)
	})
}

// Decodes `null` as `fallback`, and anything else with `d`.
func NullOr[T any](fallback T, d Decoder[T]) Decoder[T] {
	return decoder(func(value Value) lisette.Result[T, string] {
		if value.Tag == ValueNull {
			return lisette.MakeResultOk[T, string](fallback)
		}
		return d.run(value)
	})
}

// Always succeeds with `v`.
func Succeed[T any](v T) Decoder[T] {
	return decoder(func(_ Value) lisette.Result[T, string] {
		return lisette.MakeResultOk[T, string](v)
	})
}

// Always fails with `message`.
func Fail[T any](message string) Decoder[T] {
	return decoder(func(_ Value) lisette.Result[T, string] {
		return lisette.MakeResultErr[T, string](message)
	})
}

// Transforms the result of a decoder.
func Map[A any, B any](f func(A) B, d Decoder[A]) Decoder[B] {
	return decoder(func(value Value) lisette.Result[B, string] {
		check := d.run(value)
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[B, string](check.ErrVal)
		}
		a := check.OkVal
		return lisette.MakeResultOk[B, string](f(a))
	})
}

// Combines two decoders, as in Elm's `Json.Decode.map2`.
func Map2[A any, B any, C any](f func(A, B) C, da Decoder[A], db Decoder[B]) Decoder[C] {
	return decoder(func(value Value) lisette.Result[C, string] {
		check := da.run(value)
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[C, string](check.ErrVal)
		}
		a := check.OkVal
		check2 := db.run(value)
		if check2.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[C, string](check2.ErrVal)
		}
		b := check2.OkVal
		return lisette.MakeResultOk[C, string](f(a, b))
	})
}

// Combines three decoders.
func Map3[A any, B any, C any, D any](f func(A, B, C) D, da Decoder[A], db Decoder[B], dc Decoder[C]) Decoder[D] {
	return decoder(func(value Value) lisette.Result[D, string] {
		check := da.run(value)
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[D, string](check.ErrVal)
		}
		a := check.OkVal
		check2 := db.run(value)
		if check2.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[D, string](check2.ErrVal)
		}
		b := check2.OkVal
		check3 := dc.run(value)
		if check3.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[D, string](check3.ErrVal)
		}
		c := check3.OkVal
		return lisette.MakeResultOk[D, string](f(a, b, c))
	})
}

// Combines four decoders.
func Map4[A any, B any, C any, D any, E any](f func(A, B, C, D) E, da Decoder[A], db Decoder[B], dc Decoder[C], dd Decoder[D]) Decoder[E] {
	return decoder(func(value Value) lisette.Result[E, string] {
		check := da.run(value)
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[E, string](check.ErrVal)
		}
		a := check.OkVal
		check2 := db.run(value)
		if check2.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[E, string](check2.ErrVal)
		}
		b := check2.OkVal
		check3 := dc.run(value)
		if check3.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[E, string](check3.ErrVal)
		}
		c := check3.OkVal
		check4 := dd.run(value)
		if check4.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[E, string](check4.ErrVal)
		}
		d := check4.OkVal
		return lisette.MakeResultOk[E, string](f(a, b, c, d))
	})
}

// Picks the next decoder based on an earlier result.
func AndThen[A any, B any](f func(A) Decoder[B], d Decoder[A]) Decoder[B] {
	return decoder(func(value Value) lisette.Result[B, string] {
		check := d.run(value)
		if check.Tag != lisette.ResultOk {
			return lisette.MakeResultErr[B, string](check.ErrVal)
		}
		a := check.OkVal
		return f(a).run(value)
	})
}

// Tries each decoder in order and keeps the first success.
func OneOf[T any](decoders []Decoder[T]) Decoder[T] {
	return decoder(func(value Value) lisette.Result[T, string] {
		errors_ := []string{}
		for _, d := range decoders {
			subject := d.run(value)
			if subject.Tag == lisette.ResultOk {
				return lisette.MakeResultOk[T, string](subject.OkVal)
			}
			errors_ = append(errors_, subject.ErrVal)
		}
		return lisette.MakeResultErr[T, string]("no decoder matched: " + strings.Join(errors_, "; "))
	})
}
