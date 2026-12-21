package convert

import (
	"testing"

	"eu5tovic3/eu5"
)

func TestValueVote(t *testing.T) {
	for _, c := range []struct {
		n        float64
		weighted bool
		want     float64
	}{
		{57.47, false, 0}, // V1.24 read no decimals
		{-100, false, 1},
		{29, false, 0},
		{-999, true, 0},
		{29.9, true, 0},
		{30, true, 0.25},
		{-60, true, 1},
		{100, true, 2},
	} {
		if got := valueVote(c.n, c.weighted); got != c.want {
			t.Errorf("valueVote(%v, %v) = %v, want %v", c.n, c.weighted, got, c.want)
		}
	}
}

func TestFarmingChoice(t *testing.T) {
	for _, c := range []struct {
		name                     string
		v                        float64
		serfPriv, freePriv       bool
		nobles, peasants, burden float64
		want                     string
	}{
		{"leans free with serfdom privileges", 10, true, false, 0.5, 0.2, 0.9, "tenant"},
		{"leans free, strong peasants", 45, false, false, 0.1, 0.45, 0.5, "free"},
		{"leans free, yeomanry", 30, true, true, 0.3, 0.1, 0.5, "free"},
		{"leans free, weak peasants", 45, false, false, 0.3, 0.2, 0.5, "tenant"},
		{"leans to serfdom", -30, false, false, 0, 0.5, 0.1, "serf"},
		{"mild lean, privileges, strong nobles", -10, true, false, 0.3, 0.3, 0.5, "serf"},
		{"mild lean, privileges, heavy peasant tax", -10, true, false, 0.1, 0.5, 0.85, "serf"},
		{"mild lean, privileges only", -10, true, false, 0.1, 0.5, 0.5, "tenant"},
		{"no lean, privileges, strong nobles", 0, true, false, 0.5, 0.3, 0.9, "tenant"},
	} {
		if got := farmingChoice(c.v, c.serfPriv, c.freePriv, c.nobles, c.peasants, c.burden, farmStrongNobles, farmStrongPeasants); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestTradeIntent(t *testing.T) {
	for _, c := range []struct {
		v      float64
		policy bool
		want   string
		burgh  float64 // burghers' share; 0 = 0.5
	}{
		{85, false, "free", 0},
		{79, false, "protect", 0},
		{40, false, "protect", 0},
		{39.9, false, "", 0},
		{-999, false, "", 0},
		{10, true, "free", 0},
		{85, false, "protect", 0.2},
		{10, true, "protect", 0.39},
	} {
		b := c.burgh
		if b == 0 {
			b = 0.5
		}
		ec := &eu5.Country{Values: map[string]float64{"mercantilism_vs_free_trade": c.v},
			EstateTaxable: map[string]float64{"burghers_estate": b, "nobles_estate": 1 - b}}
		el := map[string]bool{"free_trade_policy": c.policy}
		if got := tradeIntent(ec, el); got != c.want {
			t.Errorf("tradeIntent(%v, policy %v) = %q, want %q", c.v, c.policy, got, c.want)
		}
	}
}
