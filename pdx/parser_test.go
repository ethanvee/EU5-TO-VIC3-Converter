package pdx

import "testing"

func TestParse(t *testing.T) {
	src := `# comment
a = 1
b = { x y "z w" }
color = rgb { 10 20 30 }
c = { d = "q { }" e >= 2 f = { g = h } }
STATE = { provinces = { "x01" x02 } }
1={ owner=5 }
{ anon = yes }
`
	ns := Parse([]byte(src))
	root := &Node{IsBlock: true, Children: ns}
	if root.Str("a", "") != "1" {
		t.Fatal("a")
	}
	if v := root.ListOf("b"); len(v) != 3 || v[2] != "z w" {
		t.Fatal("b", v)
	}
	if c := root.Get("color"); c.Value != "rgb" || len(c.Values()) != 3 {
		t.Fatal("color", c)
	}
	cc := root.Get("c")
	if cc.Str("d", "") != "q { }" || cc.Get("e").Op != ">=" || cc.Get("f").Str("g", "") != "h" {
		t.Fatal("c")
	}
	if v := root.Get("STATE").ListOf("provinces"); len(v) != 2 {
		t.Fatal("provinces")
	}
	if root.Get("1").Int("owner", 0) != 5 {
		t.Fatal("1")
	}
	idx := IndexTopLevel([]byte(src))
	if sp, ok := idx["c"]; !ok || ParseSpan([]byte(src), sp).Get("f").Str("g", "") != "h" {
		t.Fatal("index")
	}
	n := 0
	ForEachEntry([]byte(src), Span{0, len(src)}, func(k string, nd *Node) { n++ })
	if n != 6 {
		t.Fatal("entries", n)
	}
	out := Write(ns, 0)
	if again := Parse([]byte(out)); len(again) != len(ns) {
		t.Fatal("roundtrip", out)
	}
}

func TestRemoveTopLevel(t *testing.T) {
	in := "\ufeffCHI = { # China\n\tdynamic_country_name = { name = a trigger = { x ?= { y = z } } }\n}\n\nJAP = {\n\tdynamic_country_name = { name = \"b }\" }\n}\nKOR = { a = b }\n"
	out := string(RemoveTopLevel([]byte(in), func(k string, _ []byte) bool { return k == "CHI" || k == "KOR" }))
	want := "\ufeff\n\nJAP = {\n\tdynamic_country_name = { name = \"b }\" }\n}\n\n"
	if out != want {
		t.Fatalf("got %q", out)
	}
	nodes := Parse([]byte(out))
	if len(nodes) != 1 || nodes[0].Key != "JAP" {
		t.Fatalf("parse after removal: %+v", nodes)
	}
}
