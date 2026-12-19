package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
	"reflect"
	"testing"
)

func TestCultureObsessions(t *testing.T) {
	rules := defaultObsessionRules()
	turkish := map[string]float64{"tea": 2, "saffron": 1.5, "legumes": 1.2, "livestock": 1.5, "olives": 1.2}
	if got := eu5Obsessions(turkish, rules); !reflect.DeepEqual(got, []string{"tea", "meat"}) {
		t.Errorf("turkish: %v", got)
	}
	if got := eu5Obsessions(map[string]float64{"olives": 1.2}, rules); len(got) != 0 {
		t.Errorf("olives: %v", got)
	}
	// EU5 first, inherited after, taboos dropped, at most 3
	if got := mergeObsessions([]string{"tea", "meat"}, []string{"coffee", "tea", "liquor"}, []string{"liquor"}); !reflect.DeepEqual(got, []string{"tea", "meat", "coffee"}) {
		t.Errorf("merge: %v", got)
	}
	if r := loadObsessionRules("../data"); r.Threshold != 1.5 || !reflect.DeepEqual(r.Source, defaultObsessionRules().Source) {
		t.Errorf("data/culture_goods.txt differs from the defaults: %+v", r)
	}

	base := pdx.ParseString("base = { obsessions = { coffee } }")[0]
	rel := pdx.ParseString("rel = { taboos = { meat } }")[0]
	c := &converter{
		g:    &v3.Game{CultureNodes: map[string]*pdx.Node{"base": base}, Religions: map[string]*pdx.Node{"rel": rel}},
		w:    &World{NewCultures: []*NewCulture{{Key: "eu5_turkish", Base: "base", Religion: "rel", EU5: "turkish"}, {Key: "eu5_x", Base: "base", EU5: "x"}}},
		opt:  Options{CultureGoods: "new", DataDir: "../data", Defs: &eu5.Defs{Cultures: map[string]*eu5.CultureDef{"turkish": {Demand: turkish}, "x": {}}}},
		logf: func(string, ...any) {},
	}
	c.applyCultureGoods()
	if got := c.w.NewCultures[0].Obsessions; !reflect.DeepEqual(got, []string{"tea", "coffee"}) {
		t.Errorf("eu5_turkish obsessions %v, want [tea coffee] (meat is taboo)", got)
	}
	if got := c.w.NewCultures[1].Obsessions; got != nil {
		t.Errorf("eu5_x obsessions %v, want none", got)
	}
	c.opt.CultureGoods = "off"
	c.w.NewCultures[0].Obsessions = nil
	c.applyCultureGoods()
	if c.w.NewCultures[0].Obsessions != nil {
		t.Error("CultureGoods = off changed obsessions")
	}
}
