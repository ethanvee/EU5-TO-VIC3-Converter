package output

import (
	"slices"
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
)

func TestDiplomacyHistory(t *testing.T) {
	w := &convert.World{Pacts: []convert.Pact{
		{First: "AAA", Second: "BBB", Type: "alliance"},
		{First: "AAA", Second: "CCC", Type: "personal_union"},
		{First: "AAA", Second: "DDD", Type: "guarantee_independence"},
		{First: "BBB", Second: "CCC", Type: "friendship"},
		{First: "BBB", Second: "DDD", Type: "defensive_pact"},
		{First: "CCC", Second: "DDD", Type: "truce", Months: 24},
		{First: "DDD", Second: "BBB", Type: "military_access"},
		{First: "DDD", Second: "CCC", Type: "rivalry"},
	}}
	read := func(text, root string) []*pdx.Node {
		if strings.Count(text, "{") != strings.Count(text, "}") {
			t.Errorf("braces don't match:\n%s", text)
		}
		ns := pdx.ParseString(text)
		if len(ns) != 1 || ns[0].Key != root {
			t.Fatalf("want one %s block:\n%s", root, text)
		}
		return ns[0].Children
	}
	// "AAA relations BBB 60", in the order of the file
	lines := func(text string) []string {
		var out []string
		for _, c := range read(text, "DIPLOMACY") {
			for _, n := range c.Children {
				s := strings.TrimPrefix(c.Key, "c:") + " " + n.Key + " " + strings.TrimPrefix(n.Str("country", ""), "c:")
				for _, k := range []string{"value", "type", "months"} {
					if v := n.Str(k, ""); v != "" {
						s += " " + v
					}
				}
				out = append(out, s)
			}
		}
		return out
	}
	pacts := []string{"AAA create_diplomatic_pact CCC personal_union", "CCC create_bidirectional_truce DDD 24", "DDD create_diplomatic_pact CCC rivalry"}

	// Relations = allies: 60 from both sides, for allies and friends
	text, treaty := diplomacyHistory(w)
	got := lines(text)
	for _, p := range [][2]string{{"AAA", "BBB"}, {"AAA", "DDD"}, {"BBB", "CCC"}, {"BBB", "DDD"}} {
		for _, l := range []string{p[0] + " set_relations " + p[1] + " 60", p[1] + " set_relations " + p[0] + " 60"} {
			if !slices.Contains(got, l) {
				t.Errorf("missing %q in %q", l, got)
			}
		}
	}
	for _, l := range pacts {
		if !slices.Contains(got, l) {
			t.Errorf("missing %q in %q", l, got)
		}
	}

	// Relations = eu5: one line for two countries, before every pact
	w.Relations = map[[2]string]int{{"BBB", "CCC"}: -30, {"AAA", "BBB"}: 75, {"AAA", "CCC"}: 20}
	text, treaty2 := diplomacyHistory(w)
	want := append([]string{"AAA set_relations BBB 75", "AAA set_relations CCC 20", "BBB set_relations CCC -30"}, pacts...)
	if got := lines(text); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if treaty != treaty2 {
		t.Error("relations change the treaties")
	}

	var signed []string
	for _, n := range read(treaty, "TREATIES") {
		art := n.Get("articles_to_create").Children[0]
		s := art.Str("article", "") + " " + n.Str("first_country", "") + " " + n.Str("second_country", "")
		if x := art.Str("source_country", ""); x != "" {
			s += " from " + x + " to " + art.Str("target_country", "")
		}
		signed = append(signed, s)
		if !slices.Contains(treatyNames, n.Str("name", "")) {
			t.Errorf("no text for treaty %q", n.Str("name", ""))
		}
	}
	if want := []string{"alliance c:AAA c:BBB", "guarantee_independence c:AAA c:DDD from c:AAA to c:DDD",
		"defensive_pact c:BBB c:DDD", "military_access c:DDD c:BBB from c:DDD to c:BBB"}; !slices.Equal(signed, want) {
		t.Errorf("treaties %q, want %q", signed, want)
	}
}
