package sync

// Byte-exact Go port of lib/_internal/mcp-render.py (GO-07.S4).
//
// Scope: library only. The Bash spine keeps shelling out to mcp-render.py until
// the sync-agent fan-out moves to Go in S15 (same treatment as S2's
// gitignore-render.py); there is deliberately no GO_SYNC_STEP_* flag yet.
//
// The port preserves the script's merge rules and output, except that invalid
// JSON targets are backed up and reported before being regenerated.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	neturl "net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"ai-specs.dev/ai-specs/internal/lock"
	"ai-specs.dev/ai-specs/internal/toml"
)

// ---------------------------------------------------------------------------
// Insertion-ordered data model (mirrors a Python dict, not a Go map)
// ---------------------------------------------------------------------------

// mcpObj is an insertion-ordered object mirroring a Python dict: first
// appearance wins the position, last assignment wins the value (json.loads
// duplicate-key semantics).
type mcpObj struct {
	keys []string
	vals map[string]any
	// raw is the object's original source text, kept only by the decoder mode
	// that preserves bytes (mcpParseJSONOrderedKeepRaw). set/del clear it, so a
	// mutated object is never re-emitted as its stale source.
	raw string
}

func newMCPObj() *mcpObj { return &mcpObj{vals: map[string]any{}} }

func (o *mcpObj) set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
	o.raw = ""
}

func (o *mcpObj) get(k string) (any, bool) {
	v, ok := o.vals[k]
	return v, ok
}

func (o *mcpObj) len() int { return len(o.keys) }

func (o *mcpObj) has(k string) bool {
	_, ok := o.vals[k]
	return ok
}

// del removes k, keeping the remaining keys in order.
func (o *mcpObj) del(k string) bool {
	if _, ok := o.vals[k]; !ok {
		return false
	}
	delete(o.vals, k)
	o.raw = ""
	for i, key := range o.keys {
		if key == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
	return true
}

func mcpShallowCopy(o *mcpObj) *mcpObj {
	out := &mcpObj{keys: append([]string(nil), o.keys...), vals: make(map[string]any, len(o.vals))}
	for k, v := range o.vals {
		out.vals[k] = v
	}
	return out
}

// mcpToOrdered converts internal/toml values (ordered *toml.Table) into the
// ordered model, recursively.
func mcpToOrdered(v any) any {
	switch x := v.(type) {
	case *toml.Table:
		if x == nil {
			return newMCPObj()
		}
		out := newMCPObj()
		for _, k := range x.Keys() {
			vv, _ := x.Get(k)
			out.set(k, mcpToOrdered(vv))
		}
		return out
	case []*toml.Table:
		arr := make([]any, len(x))
		for i, e := range x {
			arr[i] = mcpToOrdered(e)
		}
		return arr
	case []any:
		arr := make([]any, len(x))
		for i, e := range x {
			arr[i] = mcpToOrdered(e)
		}
		return arr
	case toml.BigInt:
		// internal/toml.BigInt and the JSON reader's mcpBigInt represent the
		// same concept — an integer wider than int64 kept as canonical decimal
		// digits — for the two different readers; unify them at this seam so
		// the ordered model has one wide-integer type.
		return mcpBigInt(x)
	case toml.DateTime:
		// A date/time is not a JSON value; keep it typed so the JSON writer can
		// raise Python's TypeError instead of silently emitting null.
		return x
	default:
		return v
	}
}

// ---------------------------------------------------------------------------
// JSON: ordered decode + json.dumps(indent=2) encode
// ---------------------------------------------------------------------------

// mcpBigInt is an integer literal that overflows int64, kept as its canonical
// decimal digits so it round-trips exactly like a Python int (arbitrary
// precision) instead of degrading to an approximate float64.
type mcpBigInt string

// mcpJSONNumberLit is a JSON number kept as the exact literal text it was
// written with (mcpParseJSONOrderedKeepRaw).
type mcpJSONNumberLit string

// mcpJSONMaxDepth bounds the decoder's nesting depth. Python's json.loads
// raises RecursionError at a stack- and version-dependent depth (100000
// accepted, 200000 rejected on CPython 3.14); Go's unbounded recursion would
// instead die with a fatal stack overflow (rc 2), losing the port's rc 1.
const mcpJSONMaxDepth = 100000

// errMCPJSONTooDeep distinguishes depth overflow from a syntax error when the
// caller decides whether read-only recipe and hook inputs may be ignored.
var errMCPJSONTooDeep = errors.New("json: maximum recursion depth exceeded")

// mcpParseJSONOrdered mirrors json.loads with its defaults: insertion-ordered
// objects (duplicate keys keep the first position and the last value), int64 for
// integer literals (mcpBigInt when wider than int64), float64 otherwise, the
// bare NaN / Infinity / -Infinity constants, and \uXXXX lone-surrogate escapes
// kept verbatim (a valid surrogate pair still combines). Any structural error
// (including trailing data or invalid UTF-8) is returned to the caller.
//
// encoding/json cannot express the last two, so this is a hand-written
// recursive-descent decoder. Python's json scanner accepts exactly the
// whitespace set ' ', '\t', '\n', '\r'.
func mcpParseJSONOrdered(data []byte) (any, error) {
	return mcpParseJSON(data, "")
}

// mcpParseJSONOrderedKeepRaw is mcpParseJSONOrdered keeping the source text of
// the servers map under serversKey: each of its entries carries its original
// text (mcpObj.raw) and each number inside keeps its literal
// (mcpJSONNumberLit). That lets a merge decide by exact text — is this entry
// exactly what sync would write? — and re-emit a preserved entry unchanged,
// while the rest of the document stays normalized like the frozen renderer.
func mcpParseJSONOrderedKeepRaw(data []byte, serversKey string) (any, error) {
	return mcpParseJSON(data, serversKey)
}

func mcpParseJSON(data []byte, serversKey string) (any, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("json: invalid UTF-8")
	}
	d := &mcpJSONDecoder{s: string(data), serversKey: serversKey}
	v, err := d.value()
	if err != nil {
		return nil, err
	}
	d.ws()
	if d.pos != len(d.s) {
		return nil, fmt.Errorf("json: trailing data")
	}
	return v, nil
}

type mcpJSONDecoder struct {
	s     string
	pos   int
	depth int
	// serversKey names the object whose entries keep their source text;
	// inServers is true while parsing inside it ("" = keep nothing).
	serversKey string
	inServers  bool
}

// nested runs one object()/array() recursion level under the depth bound.
func (d *mcpJSONDecoder) nested(parse func() (any, error)) (any, error) {
	d.depth++
	if d.depth > mcpJSONMaxDepth {
		return nil, errMCPJSONTooDeep
	}
	v, err := parse()
	d.depth--
	return v, err
}

func (d *mcpJSONDecoder) ws() {
	for d.pos < len(d.s) && strings.IndexByte(" \t\n\r", d.s[d.pos]) >= 0 {
		d.pos++
	}
}

// mcpJSONLiterals are the bare literals json.loads accepts beyond the number
// grammar: NaN / ±Infinity arrive through parse_constant.
var mcpJSONLiterals = map[byte]struct {
	lit string
	val any
}{
	't': {"true", true},
	'f': {"false", false},
	'n': {"null", nil},
	'N': {"NaN", math.NaN()},
	'I': {"Infinity", math.Inf(1)},
}

func (d *mcpJSONDecoder) value() (any, error) {
	d.ws()
	if d.pos >= len(d.s) {
		return nil, fmt.Errorf("json: unexpected end of input")
	}
	c := d.s[d.pos]
	if l, ok := mcpJSONLiterals[c]; ok {
		return d.literal(l.lit, l.val)
	}
	switch {
	case c == '{':
		return d.nested(d.object)
	case c == '[':
		return d.nested(d.array)
	case c == '"':
		s, err := d.str()
		if err != nil {
			return nil, err
		}
		return s, nil
	case c == '-' || (c >= '0' && c <= '9'):
		return d.number()
	}
	return nil, fmt.Errorf("json: unexpected character %q", c)
}

func (d *mcpJSONDecoder) literal(lit string, v any) (any, error) {
	if !strings.HasPrefix(d.s[d.pos:], lit) {
		return nil, fmt.Errorf("json: invalid literal")
	}
	d.pos += len(lit)
	return v, nil
}

func (d *mcpJSONDecoder) object() (any, error) {
	start := d.pos
	obj, err := d.objectBody()
	if err != nil {
		return nil, err
	}
	if d.inServers {
		obj.raw = d.s[start:d.pos]
	}
	return obj, nil
}

func (d *mcpJSONDecoder) objectBody() (*mcpObj, error) {
	d.pos++ // '{'
	obj := newMCPObj()
	d.ws()
	if d.pos < len(d.s) && d.s[d.pos] == '}' {
		d.pos++
		return obj, nil
	}
	for {
		d.ws()
		if d.pos >= len(d.s) || d.s[d.pos] != '"' {
			return nil, fmt.Errorf("json: expected object key")
		}
		k, err := d.str()
		if err != nil {
			return nil, err
		}
		d.ws()
		if d.pos >= len(d.s) || d.s[d.pos] != ':' {
			return nil, fmt.Errorf("json: expected ':'")
		}
		d.pos++
		enter := d.serversKey != "" && d.depth == 1 && k == d.serversKey
		if enter {
			d.inServers = true
		}
		v, err := d.value()
		if enter {
			d.inServers = false
		}
		if err != nil {
			return nil, err
		}
		obj.set(k, v)
		d.ws()
		if d.pos >= len(d.s) {
			return nil, fmt.Errorf("json: unexpected end of input")
		}
		switch d.s[d.pos] {
		case ',':
			d.pos++
		case '}':
			d.pos++
			return obj, nil
		default:
			return nil, fmt.Errorf("json: expected ',' or '}'")
		}
	}
}

func (d *mcpJSONDecoder) array() (any, error) {
	d.pos++ // '['
	arr := []any{}
	d.ws()
	if d.pos < len(d.s) && d.s[d.pos] == ']' {
		d.pos++
		return arr, nil
	}
	for {
		v, err := d.value()
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
		d.ws()
		if d.pos >= len(d.s) {
			return nil, fmt.Errorf("json: unexpected end of input")
		}
		switch d.s[d.pos] {
		case ',':
			d.pos++
		case ']':
			d.pos++
			return arr, nil
		default:
			return nil, fmt.Errorf("json: expected ',' or ']'")
		}
	}
}

func (d *mcpJSONDecoder) str() (string, error) {
	d.pos++ // '"'
	var sb strings.Builder
	for {
		if d.pos >= len(d.s) {
			return "", fmt.Errorf("json: unterminated string")
		}
		c := d.s[d.pos]
		switch {
		case c == '"':
			d.pos++
			return sb.String(), nil
		case c == '\\':
			if err := d.escape(&sb); err != nil {
				return "", err
			}
		case c < 0x20:
			// json.loads(strict=True) rejects raw control characters.
			return "", fmt.Errorf("json: invalid control character")
		case c < 0x80:
			sb.WriteByte(c)
			d.pos++
		default:
			r, size := utf8.DecodeRuneInString(d.s[d.pos:])
			if r == utf8.RuneError && size == 1 {
				return "", fmt.Errorf("json: invalid UTF-8")
			}
			sb.WriteString(d.s[d.pos : d.pos+size])
			d.pos += size
		}
	}
}

func (d *mcpJSONDecoder) escape(sb *strings.Builder) error {
	d.pos++ // '\\'
	if d.pos >= len(d.s) {
		return fmt.Errorf("json: unterminated escape")
	}
	e := d.s[d.pos]
	d.pos++
	switch e {
	case '"', '\\', '/':
		sb.WriteByte(e)
	case 'b':
		sb.WriteByte('\b')
	case 'f':
		sb.WriteByte('\f')
	case 'n':
		sb.WriteByte('\n')
	case 'r':
		sb.WriteByte('\r')
	case 't':
		sb.WriteByte('\t')
	case 'u':
		r, err := d.hex4()
		if err != nil {
			return err
		}
		if !mcpIsSurrogate(r) {
			sb.WriteRune(r)
			return nil
		}
		// A high surrogate followed by a low-surrogate escape is one astral
		// character; any other lone surrogate stays a lone surrogate (WTF-8)
		// so mcpJSONString re-emits it as \uXXXX like json.dumps.
		if d.pos+1 < len(d.s) && d.s[d.pos] == '\\' && d.s[d.pos+1] == 'u' {
			save := d.pos
			d.pos += 2
			r2, err := d.hex4()
			if err != nil {
				return err
			}
			if dec := utf16.DecodeRune(r, r2); dec != utf8.RuneError {
				sb.WriteRune(dec)
				return nil
			}
			d.pos = save
		}
		sb.WriteString(mcpWTF8Surrogate(r))
	default:
		return fmt.Errorf("json: invalid escape")
	}
	return nil
}

func (d *mcpJSONDecoder) hex4() (rune, error) {
	if d.pos+4 > len(d.s) {
		return 0, fmt.Errorf("json: invalid \\u escape")
	}
	var r rune
	for i := 0; i < 4; i++ {
		v, ok := mcpHexVal(d.s[d.pos+i])
		if !ok {
			return 0, fmt.Errorf("json: invalid \\u escape")
		}
		r = r<<4 | rune(v)
	}
	d.pos += 4
	return r, nil
}

func mcpHexVal(c byte) (byte, bool) {
	if c >= '0' && c <= '9' {
		return c - '0', true
	}
	if lc := c | 0x20; lc >= 'a' && lc <= 'f' {
		return lc - 'a' + 10, true
	}
	return 0, false
}

func (d *mcpJSONDecoder) number() (any, error) {
	start := d.pos
	if d.s[d.pos] == '-' {
		d.pos++
		if strings.HasPrefix(d.s[d.pos:], "Infinity") {
			d.pos += len("Infinity")
			return math.Inf(-1), nil
		}
	}
	if d.pos >= len(d.s) || d.s[d.pos] < '0' || d.s[d.pos] > '9' {
		return nil, fmt.Errorf("json: invalid number")
	}
	if d.s[d.pos] == '0' {
		d.pos++
	} else {
		for d.pos < len(d.s) && d.s[d.pos] >= '0' && d.s[d.pos] <= '9' {
			d.pos++
		}
	}
	isFloat := false
	if d.pos < len(d.s) && d.s[d.pos] == '.' {
		isFloat = true
		d.pos++
		if err := d.digits(); err != nil {
			return nil, err
		}
	}
	if d.pos < len(d.s) && (d.s[d.pos] == 'e' || d.s[d.pos] == 'E') {
		isFloat = true
		d.pos++
		if d.pos < len(d.s) && (d.s[d.pos] == '+' || d.s[d.pos] == '-') {
			d.pos++
		}
		if err := d.digits(); err != nil {
			return nil, err
		}
	}
	text := d.s[start:d.pos]
	if d.inServers {
		// The literal, not its value: 0.1 and 0.10000000000000001 must not
		// compare equal just because float64 rounds them the same.
		return mcpJSONNumberLit(text), nil
	}
	if !isFloat {
		if i, err := strconv.ParseInt(text, 10, 64); err == nil {
			return i, nil
		}
		return mcpBigInt(text), nil
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		// Python float() overflows an out-of-range literal to ±inf; only
		// overflow can reach here (underflow returns 0 without error).
		if math.IsInf(f, 0) {
			return f, nil
		}
		return nil, err
	}
	return f, nil
}

func (d *mcpJSONDecoder) digits() error {
	if d.pos >= len(d.s) || d.s[d.pos] < '0' || d.s[d.pos] > '9' {
		return fmt.Errorf("json: invalid number")
	}
	for d.pos < len(d.s) && d.s[d.pos] >= '0' && d.s[d.pos] <= '9' {
		d.pos++
	}
	return nil
}

func mcpIsSurrogate(r rune) bool { return r >= 0xD800 && r <= 0xDFFF }

// mcpWTF8Surrogate encodes a lone surrogate as its 3-byte WTF-8 sequence. That
// byte pattern is invalid UTF-8, so it can only come from a lone-surrogate
// escape: mcpDecodeRune recognizes it and mcpJSONString re-emits \uXXXX.
func mcpWTF8Surrogate(r rune) string {
	return string([]byte{0xE0 | byte(r>>12), 0x80 | byte(r>>6&0x3F), 0x80 | byte(r&0x3F)})
}

func mcpDecodeRune(s string) (rune, int) {
	if len(s) >= 3 && s[0] == 0xED && s[1] >= 0xA0 && s[1] <= 0xBF && s[2] >= 0x80 && s[2] <= 0xBF {
		return rune(s[0]&0x0F)<<12 | rune(s[1]&0x3F)<<6 | rune(s[2]&0x3F), 3
	}
	return utf8.DecodeRuneInString(s)
}

// mcpJSONDumpsIndent2 renders v exactly like json.dumps(v, indent=2): default
// ", "/": " separators under indent, key insertion order, empty {} / [] and
// ensure_ascii=True escaping. It returns Python's TypeError text for a value
// json.dumps cannot serialize (a TOML date/time), where the Python caller
// raises instead of writing a document; the scan runs first so the datetime
// never reaches the shared scalar writer and becomes null.
func mcpJSONDumpsIndent2(v any) (string, error) {
	if err := mcpJSONUnserializable(v); err != nil {
		return "", err
	}
	var sb strings.Builder
	mcpWriteJSONIndent(&sb, v, 0)
	return sb.String(), nil
}

// mcpJSONUnserializable returns the TypeError json.dumps raises for the first
// value it cannot serialize (a TOML date/time), or nil. It mirrors Python's
// recursive encoder, which raises at the first unserializable value in
// document order.
func mcpJSONUnserializable(v any) error {
	switch x := v.(type) {
	case *mcpObj:
		for _, k := range x.keys {
			if err := mcpJSONUnserializable(x.vals[k]); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range x {
			if err := mcpJSONUnserializable(e); err != nil {
				return err
			}
		}
	case toml.DateTime:
		return fmt.Errorf("Object of type %s is not JSON serializable", x.PyTypeName())
	}
	return nil
}

func mcpWriteJSONIndent(sb *strings.Builder, v any, depth int) {
	switch x := v.(type) {
	case *mcpObj:
		if x != nil && x.raw != "" {
			// A parsed object the merge never touched re-emits its own bytes,
			// so a preserved entry is not reformatted by a neighbour's change.
			sb.WriteString(x.raw)
			return
		}
		if x == nil || x.len() == 0 {
			sb.WriteString("{}")
			return
		}
		mcpWriteJSONBlock(sb, "{", "}", x.len(), depth, func(i int) {
			sb.WriteString(mcpJSONString(x.keys[i]))
			sb.WriteString(": ")
			mcpWriteJSONIndent(sb, x.vals[x.keys[i]], depth+1)
		})
	case []any:
		if len(x) == 0 {
			sb.WriteString("[]")
			return
		}
		mcpWriteJSONBlock(sb, "[", "]", len(x), depth, func(i int) {
			mcpWriteJSONIndent(sb, x[i], depth+1)
		})
	default:
		mcpWriteJSONCompact(sb, v)
	}
}

func mcpWriteJSONBlock(sb *strings.Builder, open, closeCh string, n, depth int, entry func(int)) {
	pad := strings.Repeat("  ", depth)
	padIn := strings.Repeat("  ", depth+1)
	sb.WriteString(open)
	sb.WriteByte('\n')
	for i := 0; i < n; i++ {
		if i > 0 {
			sb.WriteString(",\n")
		}
		sb.WriteString(padIn)
		entry(i)
	}
	sb.WriteByte('\n')
	sb.WriteString(pad)
	sb.WriteString(closeCh)
}

func mcpWriteJSONCompact(sb *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		sb.WriteString("null")
	case bool:
		if x {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case string:
		sb.WriteString(mcpJSONString(x))
	case int:
		sb.WriteString(strconv.Itoa(x))
	case int64:
		sb.WriteString(strconv.FormatInt(x, 10))
	case mcpBigInt:
		sb.WriteString(string(x))
	case mcpJSONNumberLit:
		sb.WriteString(string(x))
	case toml.BigInt:
		// Defensive: mcpToOrdered normalizes toml.BigInt to mcpBigInt.
		sb.WriteString(string(x))
	case float64:
		sb.WriteString(mcpJSONFloat(x))
	default:
		// Unreachable: composites are always handled by mcpWriteJSONIndent,
		// and mcpJSONDumpsIndent2 rejects a date/time before this writer runs.
		sb.WriteString("null")
	}
}

// mcpJSONFloat mirrors json.dumps(float) for finite values. An infinity can
// only come from an overflowing literal such as 1e400 (bare constants are
// rejected on read), so it is written back as a valid JSON number that
// re-parses to the same value instead of Python's bare Infinity.
func mcpJSONFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "1e999"
	case math.IsInf(f, -1):
		return "-1e999"
	}
	return formatPyFloat(f)
}

// mcpJSONString renders s exactly like json.dumps(s) with ensure_ascii=True.
// Lone surrogates (WTF-8, from a \uXXXX escape) re-emit as \uXXXX; a valid
// astral character is emitted as its surrogate pair.
func mcpJSONString(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := mcpDecodeRune(s[i:])
		switch r {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			switch {
			case mcpIsSurrogate(r):
				fmt.Fprintf(&sb, `\u%04x`, r)
			case r < 0x20 || r > 0x7e:
				for _, u := range utf16.Encode([]rune{r}) {
					fmt.Fprintf(&sb, `\u%04x`, u)
				}
			default:
				sb.WriteRune(r)
			}
		}
		i += size
	}
	sb.WriteByte('"')
	return sb.String()
}

// ---------------------------------------------------------------------------
// TOML literal serialization (ordered variant of toml_write.toml_value)
// ---------------------------------------------------------------------------

// mcpTOMLValue mirrors toml_write.toml_value while preserving insertion order
// for nested tables (internal/toml.TOMLValue sorts nested maps, which would
// break byte parity for env/header tables).
func mcpTOMLValue(v any) (string, error) {
	switch x := v.(type) {
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			s, err := mcpTOMLValue(e)
			if err != nil {
				return "", err
			}
			parts[i] = s
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	case *mcpObj:
		parts := make([]string, 0, x.len())
		for _, k := range x.keys {
			s, err := mcpTOMLValue(x.vals[k])
			if err != nil {
				return "", err
			}
			parts = append(parts, k+" = "+s)
		}
		return "{ " + strings.Join(parts, ", ") + " }", nil
	case mcpBigInt:
		// Python str(int): exact decimal digits.
		return string(x), nil
	case string:
		// toml_write.toml_value uses json.dumps for strings; this copy is the
		// same algorithm but also re-emits lone-surrogate escapes.
		return mcpJSONString(x), nil
	default:
		// Scalars (bool/int/float/string) delegate to the existing port.
		return toml.TOMLValue(v)
	}
}

// ---------------------------------------------------------------------------
// read_mcp (manifest section, recipe-mcp merge)
// ---------------------------------------------------------------------------

func mcpIsFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// mcpReadTextFile mirrors Python's Path.read_text(): the file must be readable
// and valid UTF-8 (strict), otherwise the error is propagated so the caller
// fails like the script's uncaught PermissionError / UnicodeDecodeError instead
// of silently rewriting the user's file.
func mcpReadTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s: invalid UTF-8", path)
	}
	return string(data), nil
}

// mcpReadServers mirrors toml-read.read_mcp: the [mcp.*] table, with each
// server normalized in the script's fixed key order.
func mcpReadServers(root *toml.Table) *mcpObj {
	raw, ok := root.Table("mcp")
	if !ok || raw == nil {
		return newMCPObj()
	}
	out := newMCPObj()
	for _, name := range raw.Keys() {
		cfg, _ := raw.Get(name)
		out.set(name, mcpNormalizeServer(mcpToOrdered(cfg)))
	}
	return out
}

// mcpNormalizeServer mirrors toml-read._normalize_mcp_server. The fixed key
// order is command, args, env, timeout, [enabled], then the remaining keys in
// document order.
func mcpNormalizeServer(raw any) *mcpObj {
	server, _ := raw.(*mcpObj)
	if server == nil {
		server = newMCPObj()
	}

	normalized := newMCPObj()

	command, _ := server.get("command")
	switch command.(type) {
	case string, []any, nil:
		normalized.set("command", command)
	default:
		normalized.set("command", nil)
	}

	if args, ok := server.get("args"); ok {
		if _, isList := args.([]any); isList {
			normalized.set("args", args)
		} else {
			normalized.set("args", []any{})
		}
	} else {
		normalized.set("args", []any{})
	}

	env, _ := server.get("env")
	_, envIsObj := env.(*mcpObj)
	_, envIsList := env.([]any)
	if !envIsObj && !envIsList {
		env, _ = server.get("environment")
	}
	normalized.set("env", mcpNormalizeEnv(env))

	if timeout, ok := server.get("timeout"); ok {
		switch timeout.(type) {
		case int64, mcpBigInt:
			// Python keeps any int (bool excluded); a wide integer survives.
			normalized.set("timeout", timeout)
		default:
			normalized.set("timeout", nil)
		}
	} else {
		normalized.set("timeout", nil)
	}

	if enabled, ok := server.get("enabled"); ok {
		if b, isBool := enabled.(bool); isBool {
			normalized.set("enabled", b)
		}
	}

	skip := map[string]bool{
		"command": true, "args": true, "env": true,
		"environment": true, "timeout": true, "enabled": true,
	}
	for _, k := range server.keys {
		if skip[k] {
			continue
		}
		normalized.set(k, server.vals[k])
	}
	return normalized
}

// mcpNormalizeEnv mirrors toml-read._normalize_env: dict passthrough, list →
// {NAME: "$NAME"} for non-blank strings, anything else → {}.
func mcpNormalizeEnv(raw any) *mcpObj {
	switch x := raw.(type) {
	case *mcpObj:
		return mcpShallowCopy(x)
	case []any:
		out := newMCPObj()
		for _, item := range x {
			s, ok := item.(string)
			if !ok {
				continue
			}
			name := pyStrip(s)
			if name == "" {
				continue
			}
			out.set(name, "$"+name)
		}
		return out
	default:
		return newMCPObj()
	}
}

// mcpLoadServers mirrors mcp-render.load_mcp: manifest servers, then a recipe
// MCP JSON file (when present) merged with recipe values taking precedence and
// new keys appended.
func mcpLoadServers(root *toml.Table, recipeMCPPath string) (*mcpObj, error) {
	return mcpLoadServersExcluding(root, recipeMCPPath, false)
}

// mcpLoadServersExcluding drops the manifest's own servers when excludeManifest
// is set: the managed gateway reconciles them into the gateway and the agents
// must reach them through its single endpoint instead.
func mcpLoadServersExcluding(root *toml.Table, recipeMCPPath string, excludeManifest bool) (*mcpObj, error) {
	mcp := newMCPObj()
	if !excludeManifest {
		mcp = mcpReadServers(root)
	}
	if recipeMCPPath == "" || !mcpIsFile(recipeMCPPath) {
		return mcp, nil
	}
	text, err := mcpReadTextFile(recipeMCPPath)
	if err != nil {
		return nil, err
	}
	// A bare NaN/Infinity is not JSON. Writing it would poison the target with a
	// document the next sync has to back up and regenerate, so the recipe's MCP
	// contribution is refused and the target left untouched.
	// Checked only on input the parser accepted, so otherwise-invalid recipe
	// JSON keeps being ignored as before.
	// Invalid JSON (json.JSONDecodeError) and non-object JSON are silently
	// ignored; a read error is not. A depth overflow (RecursionError) is fatal.
	if parsed, perr := mcpParseJSONOrdered([]byte(text)); perr == nil {
		if hasBareNonFiniteConstant([]byte(text)) {
			return nil, fmt.Errorf("%s: invalid JSON: non-finite constant NaN/Infinity", recipeMCPPath)
		}
		if rm, ok := parsed.(*mcpObj); ok {
			mcp = mcpMergeObjs(mcp, rm)
		}
	} else if errors.Is(perr, errMCPJSONTooDeep) {
		return nil, perr
	}
	return mcp, nil
}

func mcpMergeObjs(a, b *mcpObj) *mcpObj {
	out := mcpShallowCopy(a)
	for _, k := range b.keys {
		out.set(k, b.vals[k])
	}
	return out
}

// ---------------------------------------------------------------------------
// Per-agent translators
// ---------------------------------------------------------------------------

var (
	mcpOpencodeBracedVarRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	mcpOpencodeBareVarRe   = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)
	mcpCursorEnvHeaderRe   = regexp.MustCompile(`\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// mcpEnvVarRefName reports whether s is, as a whole, a well-formed env
// reference: $NAME or ${NAME} with matching braces and NAME matching
// [A-Z_][A-Z0-9_]*. Anything else (unbalanced braces, a trailing newline,
// surrounding text) is a literal value.
func mcpEnvVarRefName(s string) (name string, ok bool) {
	body, found := strings.CutPrefix(s, "$")
	if !found {
		return "", false
	}
	if inner, braced := strings.CutPrefix(body, "{"); braced {
		body, found = strings.CutSuffix(inner, "}")
		if !found {
			return "", false
		}
	}
	if body == "" {
		return "", false
	}
	for i, r := range body {
		if !(r >= 'A' && r <= 'Z' || r == '_' || i > 0 && r >= '0' && r <= '9') {
			return "", false
		}
	}
	return body, true
}

// mcpEnvRefsForOpencode mirrors _env_refs_for_opencode.
func mcpEnvRefsForOpencode(value string) string {
	value = mcpOpencodeBracedVarRe.ReplaceAllString(value, "{env:${1}}")
	return mcpOpencodeBareVarRe.ReplaceAllString(value, "{env:${1}}")
}

// mcpHeadersForOpencode mirrors _headers_for_opencode.
func mcpHeadersForOpencode(headers any) any {
	obj, ok := headers.(*mcpObj)
	if !ok {
		return headers
	}
	out := newMCPObj()
	for _, k := range obj.keys {
		v := obj.vals[k]
		if s, ok := v.(string); ok {
			v = mcpEnvRefsForOpencode(mcpCursorEnvHeaderRe.ReplaceAllString(s, "{env:${1}}"))
		}
		out.set(k, v)
	}
	return out
}

// mcpTranslateGeneric mirrors _translate_generic: expand $VAR to ${VAR} in env.
func mcpTranslateGeneric(servers *mcpObj) *mcpObj {
	out := newMCPObj()
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			out.set(name, servers.vals[name])
			continue
		}
		newCfg := mcpShallowCopy(cfg)
		if env, ok := newCfg.get("env"); ok && mcpJSONTruthy(env) {
			if eo, ok := env.(*mcpObj); ok {
				newEnv := newMCPObj()
				for _, k := range eo.keys {
					v := eo.vals[k]
					if s, isStr := v.(string); isStr {
						if ref, isRef := mcpEnvVarRefName(s); isRef {
							v = "${" + ref + "}"
						}
					}
					newEnv.set(k, v)
				}
				newCfg.set("env", newEnv)
			}
		}
		out.set(name, newCfg)
	}
	return out
}

// mcpTranslateOpencode mirrors _translate_opencode: the native local/remote
// schema with {env:VAR} substitutions.
func mcpTranslateOpencode(servers *mcpObj) *mcpObj {
	out := newMCPObj()
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			out.set(name, servers.vals[name])
			continue
		}

		mcpType, _ := cfg.get("type")
		url, _ := cfg.get("url")
		urlStr, urlIsStr := url.(string)
		if mcpIsHTTPType(mcpType) && urlIsStr && urlStr != "" {
			newCfg := newMCPObj()
			newCfg.set("type", "remote")
			newCfg.set("url", url)
			for _, p := range []string{"timeout", "enabled"} {
				if v, ok := cfg.get(p); ok {
					newCfg.set(p, v)
				}
			}
			if v, ok := cfg.get("headers"); ok {
				newCfg.set("headers", mcpHeadersForOpencode(v))
			}
			out.set(name, newCfg)
			continue
		}

		command, _ := cfg.get("command")
		args, _ := cfg.get("args")
		var full []any
		switch c := command.(type) {
		case string:
			full = append([]any{c}, mcpAsList(args)...)
		case []any:
			full = append([]any{}, c...)
		default:
			full = []any{}
		}
		for i, a := range full {
			if s, ok := a.(string); ok {
				full[i] = mcpEnvRefsForOpencode(s)
			}
		}

		newCfg := newMCPObj()
		newCfg.set("type", "local")
		newCfg.set("command", full)

		if env, ok := cfg.get("env"); ok && mcpJSONTruthy(env) {
			if eo, ok := env.(*mcpObj); ok {
				newEnv := newMCPObj()
				for _, k := range eo.keys {
					v := eo.vals[k]
					if s, isStr := v.(string); isStr {
						if ref, isRef := mcpEnvVarRefName(s); isRef {
							v = "{env:" + ref + "}"
						}
					}
					newEnv.set(k, v)
				}
				newCfg.set("environment", newEnv)
			}
		}

		for _, p := range []string{"timeout", "enabled"} {
			if v, ok := cfg.get(p); ok {
				newCfg.set(p, v)
			}
		}
		out.set(name, newCfg)
	}
	return out
}

// mcpTranslateAntigravity renders Antigravity's strict plugin mcp_config.json
// schema without emitting "variables" (which would disable the entire plugin
// until manually configured in /plugin). Literal stdio (command/args/env) and
// Streamable HTTP (url/headers) servers are emitted verbatim. Servers using
// oauth, legacy sse, or env-var references in url, headers, or stdio.env are
// omitted (notices are emitted by mcpOAuthNotices / mcpAntigravityNotices).
func mcpTranslateAntigravity(servers *mcpObj) *mcpObj {
	out := newMCPObj()
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			out.set(name, servers.vals[name])
			continue
		}
		if reason := antigravityMCPSkipReason(cfg); reason != "" {
			continue
		}
		mcpType, _ := cfg.get("type")
		urlVal, _ := cfg.get("url")
		urlStr, urlIsStr := urlVal.(string)
		if mcpIsHTTPType(mcpType) && urlIsStr && urlStr != "" {
			newCfg := newMCPObj()
			newCfg.set("url", urlStr)
			if headers, ok := cfg.get("headers"); ok && mcpJSONTruthy(headers) {
				if ho, ok := headers.(*mcpObj); ok {
					newHeaders := newMCPObj()
					for _, k := range ho.keys {
						newHeaders.set(k, ho.vals[k])
					}
					newCfg.set("headers", newHeaders)
				}
			}
			out.set(name, newCfg)
			continue
		}
		newCfg := newMCPObj()
		if cmd, ok := cfg.get("command"); ok && cmd != nil {
			newCfg.set("command", cmd)
		}
		if args, ok := cfg.get("args"); ok && mcpJSONTruthy(args) {
			newCfg.set("args", args)
		}
		if env, ok := cfg.get("env"); ok && mcpJSONTruthy(env) {
			if eo, ok := env.(*mcpObj); ok {
				newEnv := newMCPObj()
				for _, k := range eo.keys {
					newEnv.set(k, eo.vals[k])
				}
				newCfg.set("env", newEnv)
			}
		}
		out.set(name, newCfg)
	}
	return out
}

var mcpEnvBracedSyntaxRe = regexp.MustCompile(`\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)

func mcpHasEnvRef(s string) bool {
	return mcpOpencodeBracedVarRe.MatchString(s) ||
		mcpOpencodeBareVarRe.MatchString(s) ||
		mcpEnvBracedSyntaxRe.MatchString(s)
}

func mcpObjHasEnvRef(o *mcpObj) bool {
	if o == nil {
		return false
	}
	for _, k := range o.keys {
		if s, ok := o.vals[k].(string); ok && mcpHasEnvRef(s) {
			return true
		}
	}
	return false
}

func mcpRawMapHasEnvRef(raw any) bool {
	switch v := toml.PlainValue(raw).(type) {
	case map[string]any:
		for _, item := range v {
			if s, ok := item.(string); ok && mcpHasEnvRef(s) {
				return true
			}
		}
	case []any:
		return len(v) > 0
	}
	return false
}

const antigravityEnvOmitReason = "Antigravity plugin configs do not expand shell env vars without plugin variables (which would disable the plugin until configured); register it manually in ~/.gemini/config/mcp_config.json or use literal values"

func antigravityMCPSkipReason(cfg *mcpObj) string {
	mcpType, _ := cfg.get("type")
	typeStr, _ := mcpType.(string)
	if typeStr == "sse" {
		return "Antigravity supports Streamable HTTP only; legacy SSE servers are not written"
	}
	if mcpIsHTTPType(mcpType) {
		urlVal, _ := cfg.get("url")
		if urlStr, ok := urlVal.(string); ok && mcpHasEnvRef(urlStr) {
			return "env-var reference in url; " + antigravityEnvOmitReason
		}
		if headers, ok := cfg.get("headers"); ok && mcpJSONTruthy(headers) {
			if ho, ok := headers.(*mcpObj); ok && mcpObjHasEnvRef(ho) {
				return "env-var reference in headers; " + antigravityEnvOmitReason
			}
		}
		return ""
	}
	for _, envKey := range []string{"env", "environment"} {
		if env, ok := cfg.get(envKey); ok && mcpJSONTruthy(env) {
			switch e := env.(type) {
			case *mcpObj:
				if mcpObjHasEnvRef(e) {
					return "env-var reference in " + envKey + "; " + antigravityEnvOmitReason
				}
			case []any:
				if len(e) > 0 {
					return "env-var reference in " + envKey + "; " + antigravityEnvOmitReason
				}
			}
		}
	}
	return ""
}

// OmitsMCPServerForAgent reports whether sync omits a specific server entry for
// agent (e.g. OAuth clients, or for Antigravity legacy SSE or env-var
// references in url, headers, or stdio env).
func OmitsMCPServerForAgent(agent string, cfg map[string]any) bool {
	if OmitsMCPOAuth(agent) && HasMCPOAuthClient(cfg["oauth"]) {
		return true
	}
	if agent != "antigravity" {
		return false
	}
	typeStr, _ := cfg["type"].(string)
	if typeStr == "sse" {
		return true
	}
	if mcpIsHTTPType(typeStr) {
		if urlStr, ok := cfg["url"].(string); ok && mcpHasEnvRef(urlStr) {
			return true
		}
		if mcpRawMapHasEnvRef(cfg["headers"]) {
			return true
		}
		return false
	}
	return mcpRawMapHasEnvRef(cfg["env"]) || mcpRawMapHasEnvRef(cfg["environment"])
}

func mcpAntigravityNotices(agent string, servers *mcpObj, target string) []string {
	if agent != "antigravity" {
		return nil
	}
	var out []string
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok {
			continue
		}
		if _, client := mcpOAuthClient(cfg); client {
			continue // already reported by mcpOAuthNotices
		}
		if reason := antigravityMCPSkipReason(cfg); reason != "" {
			out = append(out, fmt.Sprintf("server %q skipped for %s: %s", name, target, reason))
		}
	}
	return out
}

func mcpTranslateServers(agent string, servers *mcpObj) *mcpObj {
	if OmitsMCPOAuth(agent) {
		// shortcut: the entry needs a literal url and client id these runtimes
		// cannot read from the environment, so the user adds it by hand
		// (recipe README); render it once sync can resolve the references.
		kept := newMCPObj()
		for _, name := range servers.keys {
			if cfg, ok := servers.vals[name].(*mcpObj); ok {
				if _, client := mcpOAuthClient(cfg); client {
					continue
				}
			}
			kept.set(name, servers.vals[name])
		}
		servers = kept
	}
	var out *mcpObj
	switch agent {
	case "opencode":
		out = mcpTranslateOpencode(servers)
	case "antigravity":
		out = mcpTranslateAntigravity(servers)
	default:
		out = mcpTranslateGeneric(servers)
	}
	for _, name := range out.keys {
		src, srcOK := servers.vals[name].(*mcpObj)
		dst, dstOK := out.vals[name].(*mcpObj)
		if srcOK && dstOK {
			mcpApplyOAuth(agent, src, dst)
		}
	}
	return out
}

// mcpApplyOAuth renders a preset's recipe-neutral `oauth` block (client_id,
// client_secret, scope, redirect_uri; credentials as `$VAR` references) into
// each runtime's own pre-registered OAuth client keys and env-reference
// syntax. An oauth naming no neutral key, or rendering to no key for this
// runtime, is discarded; a literal client_secret is never written. Entries
// with oauth for the runtimes OmitsMCPOAuth names (codex, claude, pi) are
// omitted earlier, in mcpTranslateServers. An HTTP
// entry carrying oauth also gets its url references in the runtime's syntax.
func mcpApplyOAuth(agent string, src, dst *mcpObj) {
	if !src.has("oauth") {
		return
	}
	dst.del("oauth")
	neutral, ok := mcpOAuthClient(src)
	if !ok {
		return
	}
	str := func(k string) string {
		v, _ := neutral.get(k)
		s, _ := v.(string)
		return s
	}
	ref := func(s, open, close string) string {
		if name, isRef := mcpEnvVarRefName(s); isRef {
			return open + name + close
		}
		return s
	}
	clientID, secret, scope, redirect := str("client_id"), str("client_secret"), str("scope"), str("redirect_uri")
	if mcpOAuthSecretLiteral(neutral) {
		secret = ""
	}
	var port int
	var path string
	if u, err := neturl.Parse(redirect); err == nil && redirect != "" {
		port, _ = strconv.Atoi(u.Port())
		path = u.Path
	}
	block, key := newMCPObj(), "oauth"
	setIf := func(k string, v any) {
		switch x := v.(type) {
		case string:
			if x == "" {
				return
			}
		case int:
			if x == 0 {
				return
			}
		}
		block.set(k, v)
	}
	switch agent {
	case "cursor":
		key = "auth"
		if u, isStr := dst.vals["url"].(string); isStr {
			dst.set("url", mcpOpencodeBracedVarRe.ReplaceAllString(u, "$${env:${1}}"))
		}
		setIf("CLIENT_ID", ref(clientID, "${env:", "}"))
		setIf("CLIENT_SECRET", ref(secret, "${env:", "}"))
		if scopes := strings.Fields(scope); len(scopes) > 0 {
			list := make([]any, len(scopes))
			for i, s := range scopes {
				list[i] = s
			}
			block.set("scopes", list)
		}
	case "opencode":
		if u, isStr := dst.vals["url"].(string); isStr {
			dst.set("url", mcpEnvRefsForOpencode(u))
		}
		setIf("clientId", ref(clientID, "{env:", "}"))
		setIf("clientSecret", ref(secret, "{env:", "}"))
		setIf("scope", scope)
		setIf("callbackPort", port)
		setIf("redirectUri", redirect)
	case "omp":
		setIf("clientId", ref(clientID, "${", "}"))
		setIf("clientSecret", ref(secret, "${", "}"))
		setIf("scope", scope)
		setIf("redirectUri", redirect)
		setIf("callbackPort", port)
		setIf("callbackPath", path)
	}
	if block.len() == 0 {
		return
	}
	dst.set(key, block)
}

// mcpOAuthNotices explains, per server, an oauth block that sync does not
// write to target as declared. It never echoes a configured value.
func mcpOAuthNotices(agent string, servers *mcpObj, target string) []string {
	var out []string
	for _, name := range servers.keys {
		cfg, ok := servers.vals[name].(*mcpObj)
		if !ok || !cfg.has("oauth") {
			continue
		}
		neutral, client := mcpOAuthClient(cfg)
		switch {
		case !client:
			out = append(out, fmt.Sprintf("server %q: oauth names none of %s; block not written to %s",
				name, strings.Join(mcpOAuthNeutralKeys, ", "), target))
		case OmitsMCPOAuth(agent):
			out = append(out, fmt.Sprintf("server %q uses OAuth; not written to %s: %s",
				name, target, mcpOAuthOmittedBecause[agent]))
		case mcpOAuthSecretLiteral(neutral):
			out = append(out, fmt.Sprintf("server %q: oauth client_secret is not a $VAR reference; not written to %s",
				name, target))
		}
	}
	return out
}

// mcpOAuthOmittedBecause names the runtimes sync leaves OAuth servers out of,
// and why: their generated entry could not log in.
var mcpOAuthOmittedBecause = map[string]string{
	"codex":       "Codex does not expand environment references in url",
	"claude":      "Claude Code does not expand environment references in oauth; register it with `claude mcp add-json`",
	"pi":          "Pi does not expand environment references in url or oauth; add it by hand",
	"antigravity": "Antigravity plugin configs do not support OAuth client config or shell env-var expansion without plugin variables; register it manually in ~/.gemini/config/mcp_config.json",
}

// OmitsMCPOAuth reports whether sync leaves servers with an OAuth client out
// of agent's MCP config; doctor uses it so it does not require that file.
func OmitsMCPOAuth(agent string) bool {
	_, ok := mcpOAuthOmittedBecause[agent]
	return ok
}

// mcpOAuthNeutralKeys are the recipe-neutral oauth keys sync knows how to render.
var mcpOAuthNeutralKeys = []string{"client_id", "client_secret", "scope", "redirect_uri"}

// mcpOAuthClient returns cfg's neutral oauth block when it names at least one
// recognized key with a non-empty string value; any other oauth is discarded.
func mcpOAuthClient(cfg *mcpObj) (*mcpObj, bool) {
	raw, _ := cfg.get("oauth")
	neutral, ok := raw.(*mcpObj)
	if !ok || !mcpOAuthNamesClient(func(k string) any { return neutral.vals[k] }) {
		return nil, false
	}
	return neutral, true
}

func mcpOAuthNamesClient(get func(string) any) bool {
	for _, k := range mcpOAuthNeutralKeys {
		if s, _ := get(k).(string); s != "" {
			return true
		}
	}
	return false
}

// HasMCPOAuthClient reports whether a raw oauth value (*toml.Table or plain
// map) names an OAuth client, so sync omits its server where OmitsMCPOAuth:
// mcpOAuthClient's rule, shared so doctor counts only the servers written.
func HasMCPOAuthClient(oauth any) bool {
	m, ok := toml.PlainValue(oauth).(map[string]any)
	return ok && mcpOAuthNamesClient(func(k string) any { return m[k] })
}

// mcpOAuthSecretLiteral reports a client_secret that is not a `$VAR` reference:
// a literal secret is never copied into a runtime config.
func mcpOAuthSecretLiteral(neutral *mcpObj) bool {
	s, _ := neutral.vals["client_secret"].(string)
	_, isRef := mcpEnvVarRefName(s)
	return s != "" && !isRef
}

func mcpIsHTTPType(t any) bool {
	s, ok := t.(string)
	return ok && (s == "http" || s == "remote" || s == "sse")
}

func mcpAsList(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	return nil
}

// mcpJSONTruthy mirrors Python truthiness for the ordered JSON model.
func mcpJSONTruthy(v any) bool {
	switch x := v.(type) {
	case *mcpObj:
		return x != nil && x.len() > 0
	case []any:
		return len(x) > 0
	default:
		return pyTruthy(v)
	}
}

// mcpSlimConfigForWrite mirrors _slim_mcp_config_for_write.
func mcpSlimConfigForWrite(cfg *mcpObj) *mcpObj {
	mcpType, _ := cfg.get("type")
	url, _ := cfg.get("url")
	if urlStr, ok := url.(string); ok && urlStr != "" && mcpIsHTTPType(mcpType) {
		slim := newMCPObj()
		slim.set("type", mcpType)
		slim.set("url", url)
		for _, k := range []string{"timeout", "enabled", "headers", "auth", "oauth"} {
			if v, ok := cfg.get(k); ok && v != nil {
				slim.set(k, v)
			}
		}
		return slim
	}
	out := newMCPObj()
	for _, k := range cfg.keys {
		if k == "env_optional" {
			continue
		}
		if cfg.vals[k] != nil {
			out.set(k, cfg.vals[k])
		}
	}
	return out
}

// mcpStripServerMeta removes recipe-only metadata fields (env_optional) from
// merged server entries after managed-gateway resolution and before writing
// recipe-mcp.json or agent configs.
func mcpStripServerMeta(servers *mcpObj) {
	if servers == nil {
		return
	}
	for _, name := range servers.keys {
		if cfg, ok := servers.vals[name].(*mcpObj); ok {
			mcpObjDelete(cfg, "env_optional")
		}
	}
}

// ---------------------------------------------------------------------------
// Target-file merge (JSON + TOML) and entry point
// ---------------------------------------------------------------------------

// mcpMergePlan is the per-server ownership decision for one target: the
// manifest servers to (re)write, the recorded servers to drop because the
// manifest no longer declares them, the servers kept as user-authored because a
// same-named entry was never recorded as ai-specs-managed, and the servers that
// are neither (the upgrade notice's legacy leftovers).
type mcpMergePlan struct {
	managed    []string
	removed    []string
	preserved  []string
	unrecorded []string
	// blockSHA is the sha256 of the managed block bytes this render wrote
	// (markers inclusive, through the end marker's newline), "" when the target
	// keeps no block.
	blockSHA string
}

func mcpPlanMerge(desired *mcpObj, owned map[string]bool, ownedNames []string, current *mcpObj) mcpMergePlan {
	plan := mcpMergePlan{}
	for _, name := range ownedNames {
		if !desired.has(name) && current.has(name) {
			plan.removed = append(plan.removed, name)
		}
	}
	for _, name := range desired.keys {
		// L4 (B-002): an unrecorded entry is adopted only when it is exactly
		// what sync renders today (a pre-0.26 generated one). Anything else is
		// the user's and stays byte-identical. Adoption never depends on whether
		// the target has a record, so dropping the last managed server cannot
		// re-arm an overwrite.
		if current.has(name) && !owned[name] &&
			!mcpJSONSemanticEqual(current.vals[name], desired.vals[name]) {
			plan.preserved = append(plan.preserved, name)
			continue
		}
		plan.managed = append(plan.managed, name)
	}
	for _, name := range current.keys {
		if !owned[name] && !desired.has(name) {
			plan.unrecorded = append(plan.unrecorded, name)
		}
	}
	return plan
}

// mcpJSONSemanticEqual reports whether two parsed JSON values are equal as data:
// object key order is irrelevant and array order is not. Numbers compare by their
// exact literal text, so an entry is adopted only when it is exactly what sync
// would write (0.1 never matches 0.10000000000000001).
func mcpJSONSemanticEqual(a, b any) bool {
	switch x := a.(type) {
	case *mcpObj:
		y, ok := b.(*mcpObj)
		if !ok || x.len() != y.len() {
			return false
		}
		for _, k := range x.keys {
			if !y.has(k) || !mcpJSONSemanticEqual(x.vals[k], y.vals[k]) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !mcpJSONSemanticEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	if at, ok := mcpJSONNumberText(a); ok {
		bt, ok := mcpJSONNumberText(b)
		return ok && at == bt
	}
	if _, ok := mcpJSONNumberText(b); ok {
		return false
	}
	return a == b
}

// mcpJSONNumberText renders a parsed number exactly as sync writes it, whether
// it is a kept literal or a value read from the manifest; false for a non-number.
func mcpJSONNumberText(v any) (string, bool) {
	switch n := v.(type) {
	case mcpJSONNumberLit:
		return string(n), true
	case int64:
		return strconv.FormatInt(n, 10), true
	case mcpBigInt:
		return string(n), true
	case float64:
		return mcpJSONFloat(n), true
	}
	return "", false
}

// mcpMergeIntoJSON merges per server (S5): foreign top-level keys keep their
// order, a recorded server is replaced or dropped, an unrecorded one is left to
// the user, and the manifest servers are appended after the existing ones.
func mcpMergeIntoJSON(existing *mcpObj, mcpKey string, desired *mcpObj, owned map[string]bool, ownedNames []string, agent string) (string, mcpMergePlan, error) {
	if agent == "opencode" {
		var schema any = "https://opencode.ai/config.json"
		if v, ok := existing.get("$schema"); ok {
			schema = v
		}
		rebuilt := newMCPObj()
		rebuilt.set("$schema", schema)
		for _, k := range existing.keys {
			if k == "$schema" {
				continue
			}
			rebuilt.set(k, existing.vals[k])
		}
		existing = rebuilt
	}

	current, _ := existing.get(mcpKey)
	servers, ok := current.(*mcpObj)
	if !ok {
		servers = newMCPObj()
	}
	plan := mcpPlanMerge(desired, owned, ownedNames, servers)
	merged := mcpShallowCopy(servers)
	for _, name := range ownedNames {
		if !desired.has(name) {
			merged.del(name)
		}
	}
	for _, name := range plan.managed {
		merged.set(name, desired.vals[name])
	}
	existing.set(mcpKey, merged)

	document, err := mcpJSONDumpsIndent2(existing)
	if err != nil {
		return "", plan, err
	}
	return document + "\n", plan, nil
}

// loadJSONTargetRaw is loadJSONTarget keeping the source text of the server
// entries under mcpKey, so the merge can re-emit a preserved entry unchanged
// even when another server forces the document to be rewritten.
func loadJSONTargetRaw(path, mcpKey string) (*mcpObj, []byte, error) {
	obj, invalid, err := loadJSONTarget(path)
	if err != nil || invalid != nil || obj.len() == 0 {
		return obj, invalid, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, perr := mcpParseJSONOrderedKeepRaw(data, mcpKey)
	// loadJSONTarget already validated the document; on any disagreement keep
	// its plain parse rather than failing a render that used to succeed.
	if raw, ok := parsed.(*mcpObj); perr == nil && ok {
		return raw, nil, nil
	}
	return obj, nil, nil
}

// ---------------------------------------------------------------------------
// Codex TOML: one managed block, user bytes never rewritten
// ---------------------------------------------------------------------------

// The Codex target is user config, so ai-specs only ever writes inside its own
// marker block (the same managed-block shape as the .envrc block). Everything
// outside the markers is preserved byte-for-byte — comments, CRLF, ordering,
// formatting, servers declared in any TOML form — which is what makes the merge
// safe on documents whose TOML dialect differs from ours.
const (
	mcpTOMLBlockBegin = "# managed-by: ai-specs (do not remove block): MCP servers"
	mcpTOMLBlockEnd   = "# end managed-by: ai-specs: MCP servers"
)

// mcpTOMLRawLine is one line of the target with its byte offsets, so the block
// can be cut and appended without touching a single byte outside it.
type mcpTOMLRawLine struct {
	start, end int // end is past the line terminator
	text       string
}

func mcpTOMLRawLines(text string) []mcpTOMLRawLine {
	var lines []mcpTOMLRawLine
	for start := 0; start < len(text); {
		nl := strings.IndexByte(text[start:], '\n')
		end := len(text)
		if nl >= 0 {
			end = start + nl + 1
		}
		content := text[start:end]
		content = strings.TrimSuffix(content, "\n")
		content = strings.TrimSuffix(content, "\r")
		lines = append(lines, mcpTOMLRawLine{start: start, end: end, text: content})
		start = end
	}
	return lines
}

// mcpTOMLBlock is the managed block found in a target: the byte span to replace
// or remove (markers plus the blank separator line on either side, so removing
// it restores the original bytes exactly) and the server names it declares.
type mcpTOMLBlock struct {
	present bool
	outside string
	names   []string
	// sha is the sha256 of the block bytes as they stand in the file: from the
	// begin marker line through the end marker line, end-of-line included.
	sha string
}

// mcpTOMLSplitBlock finds the managed block. Malformed markers (begin without
// end, duplicates, end before begin) are an error, and so are markers that do
// not delimit a real block: the split is only trusted when the whole file, the
// outside bytes and the block all parse and the whole file is exactly the
// outside document plus the block's servers. That check is what makes a marker
// example inside a user string, or a marker moved above a user table, a refusal
// instead of a silent deletion.
func mcpTOMLSplitBlock(text, targetPath, mcpKey string) (mcpTOMLBlock, error) {
	malformed := fmt.Errorf("%s: refusing to rewrite Codex MCP config: malformed %q / %q block markers", targetPath, mcpTOMLBlockBegin, mcpTOMLBlockEnd)
	lines := mcpTOMLRawLines(text)
	begins, ends := []int{}, []int{}
	for i, line := range lines {
		switch strings.TrimSpace(line.text) {
		case mcpTOMLBlockBegin:
			begins = append(begins, i)
		case mcpTOMLBlockEnd:
			ends = append(ends, i)
		}
	}
	if len(begins) == 0 && len(ends) == 0 {
		return mcpTOMLBlock{outside: text}, nil
	}
	if len(begins) != 1 || len(ends) != 1 || begins[0] > ends[0] {
		return mcpTOMLBlock{}, malformed
	}
	begin, endIdx := begins[0], ends[0]

	// ai-specs never writes a comment inside its block, so a comment line between
	// the markers is user text the marker cut would delete: refuse rather than
	// lose it (the parsed comparison cannot see comments).
	for i := begin + 1; i < endIdx; i++ {
		if comment := strings.TrimSpace(lines[i].text); strings.HasPrefix(comment, "#") {
			return mcpTOMLBlock{}, fmt.Errorf("%s: refusing to rewrite Codex MCP config: the managed MCP block contains a comment ai-specs did not write (%q); move it outside the markers", targetPath, comment)
		}
	}

	// The separator blank line belongs to the block on both sides.
	removeStart, removeEnd := lines[begin].start, lines[endIdx].end
	if begin > 0 && strings.TrimSpace(lines[begin-1].text) == "" {
		removeStart = lines[begin-1].start
	}
	if endIdx+1 < len(lines) && strings.TrimSpace(lines[endIdx+1].text) == "" {
		removeEnd = lines[endIdx+1].end
	}

	blockText := text[lines[begin].start:lines[endIdx].end]
	outsideText := text[:removeStart] + text[removeEnd:]
	untrusted := fmt.Errorf("%s: refusing to rewrite Codex MCP config: the managed MCP markers do not delimit a block", targetPath)
	whole, err := toml.Parse([]byte(text))
	if err != nil {
		return mcpTOMLBlock{}, untrusted
	}
	outside, err := toml.Parse([]byte(outsideText))
	if err != nil {
		return mcpTOMLBlock{}, untrusted
	}
	block, err := toml.Parse([]byte(blockText))
	if err != nil {
		return mcpTOMLBlock{}, untrusted
	}
	if !mcpTOMLValidSplit(whole, outside, block, mcpKey) {
		return mcpTOMLBlock{}, untrusted
	}
	return mcpTOMLBlock{
		present: true,
		outside: outsideText,
		names:   mcpTOMLServerNames(block, mcpKey),
		sha:     mcpTOMLSHA256(blockText),
	}, nil
}

// mcpTOMLSHA256 is the exact-bytes hash of a managed block: unlike the lock's
// line-ending-normalizing Sha256Bytes, an edit is an edit even if it only
// changes a line ending.
func mcpTOMLSHA256(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// mcpTOMLValidSplit accepts a split only when the block holds nothing but the
// managed table and the whole file equals the outside document plus the block's
// servers, name by name.
func mcpTOMLValidSplit(whole, outside, block *toml.Table, mcpKey string) bool {
	if keys := mcpTOMLKeys(block); len(keys) != 1 || keys[0] != mcpKey {
		return false
	}
	for _, key := range mcpTOMLKeys(whole) {
		if key == mcpKey {
			continue
		}
		w, _ := whole.Get(key)
		o, ok := mcpTOMLGet(outside, key)
		if !ok || !mcpTOMLDeepEqual(w, o) {
			return false
		}
	}
	for _, key := range mcpTOMLKeys(outside) {
		if key == mcpKey {
			continue
		}
		if _, ok := whole.Get(key); !ok {
			return false
		}
	}
	wholeServers, _ := whole.Table(mcpKey)
	outsideServers, _ := outside.Table(mcpKey)
	blockServers, _ := block.Table(mcpKey)
	for _, name := range mcpTOMLServerNames(whole, mcpKey) {
		w, _ := wholeServers.Get(name)
		if o, ok := mcpTOMLGet(outsideServers, name); ok {
			if !mcpTOMLDeepEqual(w, o) {
				return false
			}
			continue
		}
		b, ok := mcpTOMLGet(blockServers, name)
		if !ok || !mcpTOMLDeepEqual(w, b) {
			return false
		}
	}
	for _, name := range mcpTOMLServerNames(outside, mcpKey) {
		if _, ok := mcpTOMLGet(wholeServers, name); !ok {
			return false
		}
	}
	for _, name := range mcpTOMLServerNames(block, mcpKey) {
		if _, shadowed := mcpTOMLGet(outsideServers, name); shadowed {
			return false
		}
		if _, ok := mcpTOMLGet(wholeServers, name); !ok {
			return false
		}
	}
	return true
}

// mcpTOMLKeys / mcpTOMLGet are nil-tolerant table accessors: an absent table is
// an empty one for the split comparison.
func mcpTOMLKeys(t *toml.Table) []string {
	if t == nil {
		return nil
	}
	return t.Keys()
}

func mcpTOMLGet(t *toml.Table, key string) (any, bool) {
	if t == nil {
		return nil, false
	}
	return t.Get(key)
}

// mcpTOMLDeepEqual compares two parsed TOML values structurally.
func mcpTOMLDeepEqual(a, b any) bool {
	switch x := a.(type) {
	case *toml.Table:
		y, ok := b.(*toml.Table)
		if !ok || len(mcpTOMLKeys(x)) != len(mcpTOMLKeys(y)) {
			return false
		}
		for _, key := range mcpTOMLKeys(x) {
			xv, _ := x.Get(key)
			yv, ok := mcpTOMLGet(y, key)
			if !ok || !mcpTOMLDeepEqual(xv, yv) {
				return false
			}
		}
		return true
	case []*toml.Table:
		y, ok := b.([]*toml.Table)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !mcpTOMLDeepEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !mcpTOMLDeepEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

// mcpTOMLServerNames lists the servers a parsed document declares under
// <mcp_key>, in document order.
func mcpTOMLServerNames(doc *toml.Table, mcpKey string) []string {
	servers, ok := doc.Table(mcpKey)
	if !ok || servers == nil {
		return nil
	}
	return servers.Keys()
}

// mcpTOMLAppendBlock appends the managed block after the preserved bytes, with
// one blank separator line when there is content before it.
func mcpTOMLAppendBlock(outside, block string) string {
	switch {
	case outside == "":
		return block + "\n"
	case strings.HasSuffix(outside, "\n"):
		return outside + "\n" + block + "\n"
	default:
		return outside + "\n\n" + block + "\n"
	}
}

// mcpMergeIntoTOML renders the managed Codex block: servers declared outside it
// are the user's (collision → preserved), and everything outside the markers is
// kept byte-for-byte. The outside content must parse with the project's TOML
// parser so the server names it declares are read semantically, not by matching
// text; when it does not, nothing is added or changed.
func mcpMergeIntoTOML(targetPath, mcpKey string, desired *mcpObj, owned map[string]bool, ownedNames []string, blockSHA string) (string, mcpMergePlan, error) {
	text := ""
	if mcpIsFile(targetPath) {
		raw, err := mcpReadTextFile(targetPath)
		if err != nil {
			return "", mcpMergePlan{}, err
		}
		text = raw
	}

	block, err := mcpTOMLSplitBlock(text, targetPath, mcpKey)
	if err != nil {
		return "", mcpMergePlan{}, err
	}
	// The block is ours only as long as it is byte-identical to what ai-specs
	// wrote: any change (an inline comment on a generated line, an edited value,
	// an added table, a moved marker) is a user edit this render must not
	// overwrite. A block without a recorded hash has no such proof at all, so it
	// is refused too rather than adopted.
	if block.present {
		if blockSHA == "" {
			return "", mcpMergePlan{}, fmt.Errorf("%s: refusing to rewrite Codex MCP config: the managed MCP block has no recorded hash; delete the block (ai-specs regenerates it) or move user content outside the markers", targetPath)
		}
		if block.sha != blockSHA {
			return "", mcpMergePlan{}, fmt.Errorf("%s: refusing to rewrite Codex MCP config: the managed MCP block was edited by hand; move user content outside the markers or restore the block (e.g. by deleting it)", targetPath)
		}
	}

	// A block is ours only around servers the lock records: a hand-moved marker
	// makes the reconstruction check pass but must never gain ownership of a
	// user table, so an unrecorded name inside the markers refuses the render.
	if block.present {
		unowned := []string{}
		for _, name := range block.names {
			if !owned[name] {
				unowned = append(unowned, name)
			}
		}
		if len(unowned) > 0 {
			return "", mcpMergePlan{}, fmt.Errorf("%s: refusing to rewrite Codex MCP config: %s inside the managed MCP block is not recorded as ai-specs-managed; move it/them outside the block", targetPath, mcpQuotedNames(unowned))
		}
	}
	outsideTable, err := toml.Parse([]byte(block.outside))
	if err != nil {
		return "", mcpMergePlan{}, fmt.Errorf("%s: refusing to rewrite Codex MCP config: %w", targetPath, err)
	}

	present := newMCPObj()
	for _, name := range mcpTOMLServerNames(outsideTable, mcpKey) {
		present.set(name, true)
	}
	plan := mcpMergePlan{}
	for _, name := range present.keys {
		if desired.has(name) {
			plan.preserved = append(plan.preserved, name)
		} else {
			plan.unrecorded = append(plan.unrecorded, name)
		}
	}
	written := make(map[string]bool, desired.len())
	for _, name := range desired.keys {
		if present.has(name) {
			continue
		}
		plan.managed = append(plan.managed, name)
		written[name] = true
	}
	for _, name := range block.names {
		if !written[name] {
			plan.removed = append(plan.removed, name)
		}
	}
	if !block.present && len(plan.managed) == 0 {
		// Nothing to write and nothing to prune: never touch the file.
		return text, plan, nil
	}

	if len(plan.managed) == 0 {
		// The block is removed and the outside bytes stay exactly as they were.
		return block.outside, plan, nil
	}
	rendered, err := mcpTOMLRenderBlock(mcpKey, desired, plan.managed)
	if err != nil {
		return "", plan, err
	}
	plan.blockSHA = mcpTOMLSHA256(rendered + "\n")
	content := mcpTOMLAppendBlock(block.outside, rendered)
	if mcpHasLoneSurrogate(content) {
		// RenderMCPFile refuses this atomically with its own message.
		return content, plan, nil
	}
	merged, err := toml.Parse([]byte(content))
	if err != nil {
		// Self-check: never write a document our own parser rejects.
		return "", plan, fmt.Errorf("%s: refusing to rewrite Codex MCP config: merged document does not parse: %w", targetPath, err)
	}
	// Self-check: every name we meant to write must exist at <mcp_key>.<name>,
	// not nested somewhere else (a dotted name emitted bare would hide it).
	servers, _ := merged.Table(mcpKey)
	for _, name := range plan.managed {
		if _, ok := mcpTOMLGet(servers, name); !ok {
			return "", plan, fmt.Errorf("%s: refusing to rewrite Codex MCP config: managed server %q is not at %s.%s after rendering", targetPath, name, mcpKey, name)
		}
	}
	return content, plan, nil
}

// mcpTOMLKey renders one TOML key: bare when every byte is a bare-key byte,
// otherwise a quoted basic string (the json.dumps escapes are valid TOML), so a
// name like `dev.server` stays one key instead of becoming a nested table.
func mcpTOMLKey(name string) string {
	bare := name != ""
	for i := 0; bare && i < len(name); i++ {
		if !mcpTOMLBareKeyByte(name[i]) {
			bare = false
		}
	}
	if bare {
		return name
	}
	// A quoted key is a TOML basic string: json.dumps uses UTF-16 surrogate
	// pairs above U+FFFF, which TOML rejects, so those use the \U escape and a
	// lone surrogate (not a scalar at all) is emitted as \uXXXX for the
	// post-render parse to refuse.
	var sb strings.Builder
	sb.WriteByte('"')
	for i := 0; i < len(name); {
		r, size := mcpDecodeRune(name[i:])
		switch {
		case r == '"':
			sb.WriteString(`\"`)
		case r == '\\':
			sb.WriteString(`\\`)
		case r == '\b':
			sb.WriteString(`\b`)
		case r == '\t':
			sb.WriteString(`\t`)
		case r == '\n':
			sb.WriteString(`\n`)
		case r == '\f':
			sb.WriteString(`\f`)
		case r == '\r':
			sb.WriteString(`\r`)
		case r > 0xFFFF:
			fmt.Fprintf(&sb, `\U%08x`, r)
		case r < 0x20 || r == 0x7F || r > 0x7E || mcpIsSurrogate(r):
			fmt.Fprintf(&sb, `\u%04x`, r)
		default:
			sb.WriteByte(byte(r))
		}
		i += size
	}
	sb.WriteByte('"')
	return sb.String()
}

func mcpTOMLBareKeyByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}

// mcpQuotedNames renders a name list for one refusal line.
func mcpQuotedNames(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = fmt.Sprintf("%q", name)
	}
	return strings.Join(quoted, ", ")
}

// mcpTOMLRenderBlock renders the marker block around one table per managed
// server, in manifest order.
func mcpTOMLRenderBlock(mcpKey string, desired *mcpObj, names []string) (string, error) {
	var sb strings.Builder
	sb.WriteString(mcpTOMLBlockBegin)
	sb.WriteString("\n")
	for _, name := range names {
		cfg, ok := desired.vals[name].(*mcpObj)
		if !ok {
			cfg = newMCPObj()
		}
		sb.WriteString("[" + mcpTOMLKey(mcpKey) + "." + mcpTOMLKey(name) + "]\n")
		for _, k := range cfg.keys {
			val, err := mcpTOMLValue(cfg.vals[k])
			if err != nil {
				return "", err
			}
			sb.WriteString(k + " = " + val + "\n")
		}
		sb.WriteString("\n")
	}
	sb.WriteString(mcpTOMLBlockEnd)
	return sb.String(), nil
}

// RenderMCPOptions configures RenderMCPFile. RecipeMCPPath is the
// --recipe-mcp argument ("" = flag absent); a non-empty path that is not a
// file is ignored, exactly like load_mcp's is_file guard. Owned is the lock's
// per-target server-name record (S5), Recorded says the lock has a record entry
// for the target, and Result receives the outcome.
type RenderMCPOptions struct {
	RecipeMCPPath string
	DryRun        bool
	Owned         []string
	Recorded      bool
	// BlockSHA is the lock's recorded sha256 of the managed block for this
	// target ("" when none is recorded yet).
	BlockSHA string
	Result   *MCPResult
	// PruneOnly removes every owned server and adds none: the caller is retiring
	// the whole target (a removed agent, T7), so the manifest's servers must not
	// be re-added there.
	PruneOnly bool
	// ExcludeManifestServers renders only the recipe's contribution: managed
	// mode already registered the manifest servers in the gateway.
	ExcludeManifestServers bool
}

// MCPResult is one target render's ownership outcome: the server names
// ai-specs now manages at that target with the sha256 of their rendered entry,
// plus what it removed, what it left to the user (a name collision), and the
// servers it found but never recorded (the upgrade notice).
type MCPResult struct {
	Managed    map[string]string
	Removed    []string
	Preserved  []string
	Unrecorded []string
	Noticed    bool
	Wrote      bool
	// BlockSHA is the sha256 of the managed block bytes this render wrote, ""
	// when the target keeps no block.
	BlockSHA string
}

// mcpServerHashes is the lock witness for the servers ai-specs owns at one
// target: the sha256 of each rendered entry (canonical JSON dump).
func mcpServerHashes(servers *mcpObj, names []string) map[string]string {
	out := make(map[string]string, len(names))
	for _, name := range names {
		doc, err := mcpJSONDumpsIndent2(servers.vals[name])
		if err != nil {
			continue
		}
		out[name] = lock.Sha256Bytes([]byte(doc))
	}
	return out
}

// mcpPathSuffix mirrors pathlib.PurePath.suffix: the extension from the last
// dot of the final component, "" when there is no dot or the name only starts
// with one.
func mcpPathSuffix(p string) string {
	base := filepath.Base(p)
	i := strings.LastIndexByte(base, '.')
	if i <= 0 {
		return ""
	}
	return base[i:]
}

// mcpHasLoneSurrogate reports whether s holds a lone surrogate — the one
// character Python's UTF-8 write_text()/print() cannot encode. mcpJSONString
// escapes every surrogate it re-emits and all inputs are validated UTF-8, so
// only a raw TOML table name or inline-table key can leak a WTF-8 surrogate
// into the rendered content.
func mcpHasLoneSurrogate(s string) bool {
	for i := 0; i < len(s); {
		r, size := mcpDecodeRune(s[i:])
		if mcpIsSurrogate(r) {
			return true
		}
		i += size
	}
	return false
}

// RenderMCPFile renders one agent's MCP configuration and returns its exit code.
func RenderMCPFile(tomlPath, agent, targetPath, mcpKey string, opts RenderMCPOptions, stdout, stderr io.Writer) int {
	if !mcpIsFile(tomlPath) {
		fmt.Fprintf(stderr, "error: %s not found\n", tomlPath)
		return 1
	}
	text, err := mcpReadTextFile(tomlPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	root, err := toml.Parse([]byte(text))
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}

	servers := newMCPObj()
	if !opts.PruneOnly {
		servers, err = mcpLoadServersExcluding(root, opts.RecipeMCPPath, opts.ExcludeManifestServers)
		if err != nil {
			fmt.Fprintf(stderr, "error: %s\n", err)
			return 1
		}
	}
	if servers.len() == 0 && len(opts.Owned) == 0 && !mcpIsFile(targetPath) {
		fmt.Fprintf(stderr, "info: no [mcp.*] entries \u2014 skipping %s\n", agent)
		return 0
	}

	for _, notice := range mcpOAuthNotices(agent, servers, targetPath) {
		fmt.Fprintf(stderr, "    ! %s\n", notice)
	}
	for _, notice := range mcpAntigravityNotices(agent, servers, targetPath) {
		fmt.Fprintf(stderr, "    ! %s\n", notice)
	}
	translated := mcpTranslateServers(agent, servers)
	slimmed := newMCPObj()
	for _, name := range translated.keys {
		if cfg, ok := translated.vals[name].(*mcpObj); ok {
			slimmed.set(name, mcpSlimConfigForWrite(cfg))
		} else {
			slimmed.set(name, translated.vals[name])
		}
	}

	owned := make(map[string]bool, len(opts.Owned))
	ownedNames := append([]string(nil), opts.Owned...)
	sort.Strings(ownedNames)
	for _, name := range ownedNames {
		owned[name] = true
	}

	var content string
	var invalid []byte
	var plan mcpMergePlan
	if mcpPathSuffix(targetPath) == ".toml" {
		content, plan, err = mcpMergeIntoTOML(targetPath, mcpKey, slimmed, owned, ownedNames, opts.BlockSHA)
	} else {
		var existing *mcpObj
		existing, invalid, err = loadJSONTargetRaw(targetPath, mcpKey)
		if err == nil {
			content, plan, err = mcpMergeIntoJSON(existing, mcpKey, slimmed, owned, ownedNames, agent)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	if opts.Result != nil {
		opts.Result.Managed = mcpServerHashes(slimmed, plan.managed)
		opts.Result.Removed = plan.removed
		opts.Result.Preserved = plan.preserved
		opts.Result.Unrecorded = plan.unrecorded
		opts.Result.BlockSHA = plan.blockSHA
	}
	for _, name := range plan.preserved {
		if mcpPathSuffix(targetPath) == ".toml" {
			// Codex keeps its baseline wording: its collision is a table outside
			// the managed block, where "delete the entry" is not the advice.
			fmt.Fprintf(stderr, "    ! preserved user MCP server %q in %s (not recorded as ai-specs-managed)\n", name, targetPath)
			continue
		}
		fmt.Fprintf(stderr, "    ! preserved user MCP server %q in %s (not recorded as ai-specs-managed; delete that entry and run sync to regenerate it)\n", name, targetPath)
	}
	// Upgrade notice: a target with servers ai-specs never recorded, before the
	// lock knows about the target at all. One line per target, never a delete.
	if !opts.Recorded && len(plan.unrecorded) > 0 {
		fmt.Fprintf(stderr, "    ! %s: MCP servers not recorded as ai-specs-managed: %s (remove them if ai-specs generated them)\n",
			targetPath, strings.Join(plan.unrecorded, ", "))
		if opts.Result != nil {
			opts.Result.Noticed = true
		}
	}
	// A corrupt target is regenerated only when ai-specs owns something there.
	regenerate := invalid != nil && len(ownedNames) > 0
	if len(plan.managed) == 0 && len(plan.removed) == 0 && !regenerate {
		// Nothing to add, update or drop: an untouched user file stays untouched.
		// An adopted entry is a managed one, so it is rewritten and reported like
		// before; its preserved neighbours keep their bytes through the raw emit.
		// The caller owns the "no [mcp.*] entries" line for an existing target.
		return 0
	}

	// Write containment (T6c): the target's leaf or any ancestor may be a
	// symlink; resolve where the write would land and refuse if it leaves the
	// project. Computed from the manifest path, so a subrepo target is still
	// judged against the main project root.
	if err := agentWriteGuard(filepath.Dir(filepath.Dir(tomlPath)), targetPath, true); err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}

	if !opts.DryRun {
		if dir := filepath.Dir(targetPath); dir != "" {
			if err := os.MkdirAll(dir, 0o777); err != nil {
				fmt.Fprintf(stderr, "error: %s\n", err)
				return 1
			}
		}
	}

	if mcpHasLoneSurrogate(content) {
		// Python's write_text() truncates the target before it fails to encode
		// the text; S5 requires the target to stay byte-identical on error, so
		// the render refuses before touching it.
		fmt.Fprintf(stderr, "error: %s: rendered content is not UTF-8 encodable (lone surrogate)\n", targetPath)
		return 1
	}

	if opts.DryRun {
		fmt.Fprintf(stdout, "--- %s (dry-run) ---\n", targetPath)
		fmt.Fprintln(stdout, content)
		return 0
	}

	if err := backupInvalidJSON(filepath.Dir(filepath.Dir(tomlPath)), targetPath, invalid, stderr); err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	if err := os.WriteFile(targetPath, []byte(content), 0o666); err != nil {
		fmt.Fprintf(stderr, "error: %s\n", err)
		return 1
	}
	if opts.Result != nil {
		opts.Result.Wrote = true
	}
	for _, name := range plan.removed {
		fmt.Fprintf(stdout, "    \u2713 removed managed MCP server %q from %s\n", name, targetPath)
	}
	if len(plan.managed) > 0 {
		fmt.Fprintf(stdout, "  \u2713 %s \u2192 %s (%d server(s))\n", agent, targetPath, len(plan.managed))
	}
	return 0
}
