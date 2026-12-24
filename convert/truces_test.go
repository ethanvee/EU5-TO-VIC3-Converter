package convert

import (
	"reflect"
	"testing"

	"eu5tovic3/eu5"
)

func TestBuildTruces(t *testing.T) {
	world := func() *converter {
		c := &converter{logf: func(string, ...any) {}}
		c.s = &eu5.Save{Date: "1837.2.15", Truces: []eu5.Truce{
			{A: 2, B: 1, End: "1838.2.15"},
			{A: 1, B: 2, End: "1839.2.15"}, // the later end counts
			{A: 1, B: 3, End: "1851.1.1"},  // longer than Victoria 3's
			{A: 3, B: 1, End: "1851.1.1"},
			{A: 1, B: 4, End: "1840.1.1"}, // natives
			{A: 1, B: 5, End: "1840.1.1"}, // not converted
			{A: 6, B: 1, End: "1840.1.1"}, // became one country
		}}
		c.eu5ToTag = map[int64]string{1: "AAA", 2: "BBB", 3: "CCC", 4: "NAT", 6: "AAA"}
		c.w = &World{Countries: map[string]*Country{"AAA": {}, "BBB": {}, "CCC": {}, "NAT": {Type: "decentralized"}},
			Pacts: []Pact{{First: "CCC", Second: "BBB", Type: "alliance"}}}
		return c
	}
	c := world()
	c.buildTruces()
	want := []Pact{
		{First: "CCC", Second: "BBB", Type: "alliance"},
		{First: "AAA", Second: "BBB", Type: "truce", Months: 24},
		{First: "AAA", Second: "CCC", Type: "truce", Months: 60},
	}
	if !reflect.DeepEqual(c.w.Pacts, want) {
		t.Errorf("pacts %v, want %v", c.w.Pacts, want)
	}
	c = world()
	c.opt.Truces = "off"
	if c.buildTruces(); len(c.w.Pacts) != 1 {
		t.Errorf("Truces = off gives %v", c.w.Pacts)
	}
}
