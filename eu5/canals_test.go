package eu5

import (
	"testing"

	"eu5tovic3/pdx"
)

func TestReadCanals(t *testing.T) {
	read := func(text string) []Canal {
		s := &Save{}
		s.readCanals([]byte(text), pdx.IndexTopLevel([]byte(text)))
		return s.Canals
	}
	// what every save has, also on 1 April 1337: places for a canal, not dug
	got := read("canal_manager={\n\tcanals={\n\t\t{\n\t\t\tthrough=17692\n\t\t}\n\t\t{\n\t\t\tthrough=22310\n\t\t}\n\t}\n}\nnext=1\n")
	if len(got) != 2 || got[0].Location != 17692 || got[1].Location != 22310 || got[0].Open || got[1].Open {
		t.Errorf("two places without a canal, got %+v", got)
	}
	got = read("canal_manager={\n\tcanals={\n\t\t{\n\t\t\tthrough=17692\n\t\t\topen=yes\n\t\t\trestricted=yes\n\t\t}\n\t\t{\n\t\t\tthrough=22310\n\t\t\topen=no\n\t\t}\n\t}\n}\n")
	if len(got) != 2 || !got[0].Open || got[1].Open || len(got[0].Fields) != 2 {
		t.Errorf("one open canal, got %+v", got)
	}
	if got = read("a=1\n"); got != nil {
		t.Errorf("a save without canals gives %+v", got)
	}
}
