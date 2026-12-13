// Package pdx reads and writes Paradox script (Clausewitz/Jomini text format):
// game files, mod files and plain-text save games.
package pdx

import (
	"strconv"
	"strings"
)

// Node is one entry: key = value, key = { children }, or a bare value in a list.
type Node struct {
	Key      string
	Op       string // "=", "<", ">", "<=", ">=", "!=", "?=" or "" for list values
	Value    string // scalar value, or the word before a block such as rgb in "color = rgb { 1 2 3 }"
	IsBlock  bool
	Children []*Node
}

// Span is a byte range in the input: the inside of a block (between its braces).
type Span struct{ Start, End int }

// ---------------------------------------------------------------- tokenizer

type lexer struct {
	b   []byte
	pos int
}

const (
	tEOF = iota
	tOpen
	tClose
	tOp
	tWord   // bare word
	tString // quoted string (quotes removed)
)

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == 0xEF || c == 0xBB || c == 0xBF
}

func isWordEnd(c byte) bool {
	return isSpace(c) || c == '{' || c == '}' || c == '=' || c == '<' || c == '>' || c == '!' || c == '?' || c == '#' || c == '"'
}

func (l *lexer) skip() {
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		if isSpace(c) {
			l.pos++
		} else if c == '#' {
			for l.pos < len(l.b) && l.b[l.pos] != '\n' {
				l.pos++
			}
		} else {
			return
		}
	}
}

// next returns the next token kind and text.
func (l *lexer) next() (int, string) {
	l.skip()
	if l.pos >= len(l.b) {
		return tEOF, ""
	}
	c := l.b[l.pos]
	switch c {
	case '{':
		l.pos++
		return tOpen, "{"
	case '}':
		l.pos++
		return tClose, "}"
	case '=':
		l.pos++
		return tOp, "="
	case '<', '>', '!', '?':
		if l.pos+1 < len(l.b) && l.b[l.pos+1] == '=' {
			l.pos += 2
			return tOp, string([]byte{c, '='})
		}
		l.pos++
		if c == '<' || c == '>' {
			return tOp, string(c)
		}
		return tWord, string(c)
	case '"':
		start := l.pos + 1
		i := start
		for i < len(l.b) && l.b[i] != '"' {
			if l.b[i] == '\\' && i+1 < len(l.b) {
				i++
			}
			i++
		}
		s := string(l.b[start:min(i, len(l.b))])
		l.pos = min(i+1, len(l.b))
		return tString, s
	}
	start := l.pos
	for l.pos < len(l.b) && !isWordEnd(l.b[l.pos]) {
		l.pos++
	}
	return tWord, string(l.b[start:l.pos])
}

func (l *lexer) peek() (int, string) {
	p := l.pos
	k, s := l.next()
	l.pos = p
	return k, s
}

// ---------------------------------------------------------------- parser

// Parse reads a whole file into its top-level nodes.
func Parse(b []byte) []*Node {
	l := &lexer{b: b}
	return parseBlock(l, false)
}

// ParseString is Parse for a string.
func ParseString(s string) []*Node { return Parse([]byte(s)) }

func parseBlock(l *lexer, inner bool) []*Node {
	var out []*Node
	for {
		k, s := l.next()
		switch k {
		case tEOF:
			return out
		case tClose:
			if inner {
				return out
			}
			continue // stray brace at top level
		case tOpen:
			// anonymous block inside a list: { ... } { ... }
			out = append(out, &Node{IsBlock: true, Children: parseBlock(l, true)})
			continue
		case tOp:
			continue // stray operator
		}
		// a word or string: key = value, key { block }, or a list value
		nk, op := l.peek()
		if nk == tOp {
			l.next()
			out = append(out, parseValue(l, s, op))
		} else if nk == tOpen && k == tWord {
			l.next()
			out = append(out, &Node{Key: s, IsBlock: true, Children: parseBlock(l, true)})
		} else {
			out = append(out, &Node{Value: s})
		}
	}
}

func parseValue(l *lexer, key, op string) *Node {
	n := &Node{Key: key, Op: op}
	k, s := l.next()
	switch k {
	case tOpen:
		n.IsBlock = true
		n.Children = parseBlock(l, true)
	case tWord, tString:
		n.Value = s
		// typed blocks: rgb { }, hsv { }, LIST { }
		if k == tWord {
			if nk, _ := l.peek(); nk == tOpen {
				l.next()
				n.IsBlock = true
				n.Children = parseBlock(l, true)
			}
		}
	}
	return n
}

// ParseSpan parses the inside of a block and returns it as an unnamed block node.
func ParseSpan(b []byte, sp Span) *Node {
	return &Node{IsBlock: true, Children: Parse(b[sp.Start:sp.End])}
}

// ---------------------------------------------------------------- fast scanning of large saves

// blockEnd returns the index of the brace that closes the block whose inside starts at i.
func blockEnd(b []byte, i int) int {
	depth := 1
	for i < len(b) {
		switch b[i] {
		case '"':
			i++
			for i < len(b) && b[i] != '"' {
				if b[i] == '\\' {
					i++
				}
				i++
			}
		case '#':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return len(b)
}

// entries calls fn for every key at depth 0 of b[start:end]. For block values
// it passes the inside span; for scalars, the span of the value text.
func entries(b []byte, start, end int, fn func(key string, sp Span, block bool) bool) {
	l := &lexer{b: b[:end], pos: start}
	for {
		k, s := l.next()
		if k == tEOF {
			return
		}
		if k == tOpen {
			l.pos = blockEnd(b, l.pos) + 1
			continue
		}
		if k != tWord && k != tString {
			continue
		}
		nk, _ := l.peek()
		if nk == tOp {
			l.next()
		} else if nk != tOpen {
			continue // list value
		}
		l.skip()
		vstart := l.pos
		vk, _ := l.next()
		if vk == tWord {
			if nk2, _ := l.peek(); nk2 == tOpen {
				l.next()
				vk = tOpen
			}
		}
		if vk == tOpen {
			inner := l.pos
			e := blockEnd(b, inner)
			l.pos = e + 1
			if !fn(s, Span{inner, e}, true) {
				return
			}
		} else {
			if !fn(s, Span{vstart, l.pos}, false) {
				return
			}
		}
	}
}

// IndexTopLevel maps every top-level key that has a block value to the inside of its
// first block. Scalar keys are indexed too (span of the value).
func IndexTopLevel(b []byte) map[string]Span {
	idx := map[string]Span{}
	entries(b, 0, len(b), func(k string, sp Span, block bool) bool {
		if _, ok := idx[k]; !ok {
			idx[k] = sp
		}
		return true
	})
	return idx
}

// TopEntry is where a top-level "key = ..." entry sits in a file (Start at the key, End after the value).
type TopEntry struct {
	Key        string
	Start, End int
}

// TopLevelEntries lists the top-level entries of b with their byte positions.
func TopLevelEntries(b []byte) []TopEntry {
	var out []TopEntry
	l := &lexer{b: b}
	for {
		l.skip()
		start := l.pos
		k, s := l.next()
		if k == tEOF {
			break
		}
		if k == tOpen {
			l.pos = blockEnd(b, l.pos) + 1
			continue
		}
		if k != tWord && k != tString {
			continue
		}
		nk, _ := l.peek()
		if nk == tOp {
			l.next()
		} else if nk != tOpen {
			continue
		}
		vk, _ := l.next()
		if vk == tWord {
			if nk2, _ := l.peek(); nk2 == tOpen {
				l.next()
				vk = tOpen
			}
		}
		if vk == tOpen {
			l.pos = blockEnd(b, l.pos) + 1
		}
		out = append(out, TopEntry{Key: s, Start: start, End: min(l.pos, len(b))})
	}
	return out
}

// RemoveTopLevel returns b without the top-level "key = ..." entries for which
// drop returns true (it gets the key and the entry's text); everything else
// (comments, layout) is kept byte for byte.
func RemoveTopLevel(b []byte, drop func(key string, entry []byte) bool) []byte {
	out := make([]byte, 0, len(b))
	last := 0
	l := &lexer{b: b}
	for {
		l.skip()
		kstart := l.pos
		k, s := l.next()
		if k == tEOF {
			break
		}
		if k == tOpen {
			l.pos = blockEnd(b, l.pos) + 1
			continue
		}
		if k != tWord && k != tString {
			continue
		}
		nk, _ := l.peek()
		if nk == tOp {
			l.next()
		} else if nk != tOpen {
			continue // list value
		}
		vk, _ := l.next()
		if vk == tWord {
			if nk2, _ := l.peek(); nk2 == tOpen {
				l.next()
				vk = tOpen
			}
		}
		if vk == tOpen {
			l.pos = blockEnd(b, l.pos) + 1
		}
		end := min(l.pos, len(b))
		if drop(s, b[kstart:end]) {
			out = append(out, b[last:kstart]...)
			last = end
		}
	}
	return append(out, b[last:]...)
}

// FindChildSpan returns the inside of the first block child named key within sp.
func FindChildSpan(b []byte, sp Span, key string) (Span, bool) {
	var out Span
	found := false
	entries(b, sp.Start, sp.End, func(k string, s Span, block bool) bool {
		if k == key && block {
			out, found = s, true
			return false
		}
		return true
	})
	return out, found
}

// ForEachEntry parses each key = value entry inside sp separately and calls fn,
// so a huge database block never has to be held as one tree.
func ForEachEntry(b []byte, sp Span, fn func(key string, n *Node)) {
	entries(b, sp.Start, sp.End, func(k string, s Span, block bool) bool {
		if block {
			fn(k, &Node{Key: k, Op: "=", IsBlock: true, Children: Parse(b[s.Start:s.End])})
		} else {
			v := strings.Trim(strings.TrimSpace(string(b[s.Start:s.End])), "\"")
			fn(k, &Node{Key: k, Op: "=", Value: v})
		}
		return true
	})
}

// ---------------------------------------------------------------- accessors (nil-safe)

// Get returns the first child named key.
func (n *Node) Get(key string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Key == key {
			return c
		}
	}
	return nil
}

// GetAll returns every child named key.
func (n *Node) GetAll(key string) []*Node {
	if n == nil {
		return nil
	}
	var out []*Node
	for _, c := range n.Children {
		if c.Key == key {
			out = append(out, c)
		}
	}
	return out
}

// Str returns the scalar value of child key, or def.
func (n *Node) Str(key, def string) string {
	c := n.Get(key)
	if c == nil || (c.IsBlock && c.Value == "") {
		return def
	}
	return c.Value
}

// Int returns child key as an int, or def.
func (n *Node) Int(key string, def int) int {
	c := n.Get(key)
	if c == nil {
		return def
	}
	if v, err := strconv.Atoi(c.Value); err == nil {
		return v
	}
	if f, err := strconv.ParseFloat(c.Value, 64); err == nil {
		return int(f)
	}
	return def
}

// Float returns child key as a float, or def.
func (n *Node) Float(key string, def float64) float64 {
	c := n.Get(key)
	if c == nil {
		return def
	}
	if v, err := strconv.ParseFloat(c.Value, 64); err == nil {
		return v
	}
	return def
}

// Kids returns the children (nil-safe).
func (n *Node) Kids() []*Node {
	if n == nil {
		return nil
	}
	return n.Children
}

// Values returns the bare list values of a block: { a b c } -> [a b c].
func (n *Node) Values() []string {
	if n == nil {
		return nil
	}
	var out []string
	for _, c := range n.Children {
		if c.Key == "" && !c.IsBlock {
			out = append(out, c.Value)
		}
	}
	return out
}

// ListOf returns the list values of child key.
func (n *Node) ListOf(key string) []string { return n.Get(key).Values() }

// Clone deep-copies the node.
func (n *Node) Clone() *Node {
	if n == nil {
		return nil
	}
	c := *n
	c.Children = make([]*Node, len(n.Children))
	for i, ch := range n.Children {
		c.Children[i] = ch.Clone()
	}
	return &c
}
