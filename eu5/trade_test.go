package eu5

import (
	"testing"

	"eu5tovic3/pdx"
)

func TestReadTrades(t *testing.T) {
	b := []byte("market_manager={\n\tdatabase={\n\t\t1={\n\t\t\tcenter=10\n\t\t}\n\t\t2={\n\t\t\tcenter=20\n\t\t}\n\t\t3=none\n\t}\n}\n" +
		"trade_path_manager={\n\tdatabase={\n\t\t5={\n\t\t\tfrom=1\n\t\t\tto=2\n\t\t}\n\t\t6={\n\t\t\tfrom=1\n\t\t\tto=3\n\t\t}\n\t}\n}\n" +
		"trade_manager={\n\tdatabase={\n\t\t7={\n\t\t\ttrade_owner=4\n\t\t\tsize=2.5\n\t\t\ttrade_path=5\n\t\t}\n\t\t8={\n\t\t\ttrade_owner=4\n\t\t\tsize=9\n\t\t\ttrade_path=6\n\t\t}\n\t\t9=none\n\t}\n}\n")
	s := &Save{Locations: map[int]*Location{10: {}, 20: {}}}
	s.readTrades(b, pdx.IndexTopLevel(b))
	if len(s.Trades) != 1 || s.Trades[0] != (Trade{Owner: 4, From: 10, To: 20, Size: 2.5}) {
		t.Errorf("trades = %+v", s.Trades)
	}
	// an older version: trades without an owner, merchants per market
	b = []byte("market_manager={\n\tdatabase={\n\t\t1={\n\t\t\tcenter=10\n\t\t\tmerchant={\n\t\t\t\tcountry=4\n\t\t\t\tused=7.5\n\t\t\t}\n\t\t\tmerchant={\n\t\t\t\tcountry=5\n\t\t\t}\n\t\t}\n\t}\n}\n" +
		"trade_path_manager={\n\tdatabase={\n\t\t5={\n\t\t\tfrom=1\n\t\t\tto=1\n\t\t}\n\t}\n}\n" +
		"trade_manager={\n\tdatabase={\n\t\t7={\n\t\t\tsize=2.5\n\t\t\ttrade_path=5\n\t\t}\n\t}\n}\n")
	s = &Save{Locations: map[int]*Location{10: {}}}
	s.readTrades(b, pdx.IndexTopLevel(b))
	if len(s.Trades) != 1 || s.Trades[0] != (Trade{Owner: 4, From: 10, To: 10, Size: 7.5}) {
		t.Errorf("trades of an older version = %+v", s.Trades)
	}
}
