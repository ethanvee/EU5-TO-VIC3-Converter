package output

import (
	"strings"
	"testing"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
)

func TestStartingTrade(t *testing.T) {
	text := startingTrade([]convert.TradeLine{
		{State: "STATE_A", Country: "AAA", Good: "iron", Units: 9},
		{State: "STATE_A", Country: "AAA", Good: "silk", Units: -2},
		{State: "STATE_A", Country: "BBB", Good: "iron", Units: -4},
		{State: "STATE_B", Country: "AAA", Good: "iron", Units: -5},
	})
	top := pdx.ParseString(text)
	if len(top) != 1 || top[0].Key != "TRADE" || len(top[0].Children) != 2 {
		t.Fatalf("not two states in one TRADE block:\n%s", text)
	}
	a := top[0].Get("s:STATE_A")
	if a == nil || len(a.Children) != 2 {
		t.Fatalf("STATE_A should have two countries:\n%s", text)
	}
	if n := a.Get("region_state:AAA").Get("sg:iron").Int("add_imports", 0); n != 9 {
		t.Errorf("AAA imports %d iron, want 9", n)
	}
	if n := a.Get("region_state:AAA").Get("sg:silk").Int("add_exports", 0); n != 2 {
		t.Errorf("AAA exports %d silk, want 2", n)
	}
	if n := top[0].Get("s:STATE_B").Get("region_state:AAA").Get("sg:iron").Int("add_exports", 0); n != 5 {
		t.Errorf("AAA exports %d iron from STATE_B, want 5", n)
	}
	if empty := pdx.ParseString(startingTrade(nil)); len(empty) != 1 || len(empty[0].Children) != 0 {
		t.Error("no trade should give an empty TRADE block")
	}
}

func TestTransitTreaties(t *testing.T) {
	text := transitTreaties([]convert.Pact{{First: "SEA", Second: "INL", Type: "transit"}})
	ts := pdx.ParseString(text)
	if len(ts) != 1 {
		t.Fatalf("one treaty expected:\n%s", text)
	}
	art := ts[0].Get("articles_to_create").Children[0]
	if art.Str("article", "") != "transit_rights" || art.Str("source_country", "") != "c:SEA" || art.Str("target_country", "") != "c:INL" {
		t.Errorf("SEA should let INL through:\n%s", text)
	}
	if strings.Count(text, "{") != strings.Count(text, "}") {
		t.Error("braces don't match")
	}
}
