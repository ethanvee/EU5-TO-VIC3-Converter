package eu5

import "eu5tovic3/pdx"

// Trade is one country's merchants moving a good from one market to another.
// Saves of older EU5 versions don't say whose a trade is; there From and To
// are the same: what the country's merchants moved in that market altogether.
type Trade struct {
	Owner    int64
	From, To int     // the locations of the two market centers
	Size     float64 // goods moved per month
}

// readTrades reads the trades: each names a path, which names two markets.
func (s *Save) readTrades(b []byte, idx map[string]pdx.Span) {
	each := func(manager string, f func(k string, n *pdx.Node)) {
		sp, ok := idx[manager]
		if !ok {
			return
		}
		if dsp, ok := pdx.FindChildSpan(b, sp, "database"); ok {
			pdx.ForEachEntry(b, dsp, func(k string, n *pdx.Node) {
				if n.IsBlock {
					f(k, n)
				}
			})
		}
	}
	center := map[string]int{}
	var merchants []Trade
	each("market_manager", func(k string, n *pdx.Node) {
		if l := n.Int("center", -1); s.Locations[l] != nil {
			center[k] = l
			for _, m := range n.Children {
				if used := m.Float("used", 0); m.Key == "merchant" && used > 0 {
					merchants = append(merchants, Trade{Owner: atoi64(m.Str("country", "-1")), From: l, To: l, Size: used})
				}
			}
		}
	})
	paths := map[string][2]int{}
	each("trade_path_manager", func(k string, n *pdx.Node) {
		from, ok1 := center[n.Str("from", "")]
		to, ok2 := center[n.Str("to", "")]
		if ok1 && ok2 {
			paths[k] = [2]int{from, to}
		}
	})
	each("trade_manager", func(_ string, n *pdx.Node) {
		p, ok := paths[n.Str("trade_path", "")]
		owner := atoi64(n.Str("trade_owner", "-1"))
		if size := n.Float("size", 0); ok && size > 0 && owner >= 0 {
			s.Trades = append(s.Trades, Trade{Owner: owner, From: p[0], To: p[1], Size: size})
		}
	})
	if len(s.Trades) == 0 {
		s.Trades = merchants
	}
}
