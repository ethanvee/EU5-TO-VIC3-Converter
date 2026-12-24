package eu5

import "eu5tovic3/pdx"

// View is how one country sees another, as far as a save tells.
type View struct {
	From, To int64
	// Attitude is EU5's own summary: friendly (an ally, or an opinion or trust
	// of 75 and more), wary, alarmed, covets, domineering, planning_war or
	// rivals; "" = indifferent.
	Attitude string
	// Opinion is what it remembers of the other: envoys, marriages, broken
	// promises, declared wars ... The game adds what follows from the state of
	// the world (culture, faith, borders, alliances), which a save doesn't hold.
	Opinion float64
	// Antagonism is what it holds against the other's conquests and demands,
	// less what envoys made up for.
	Antagonism float64
	AtWar      bool
}

// readViews reads relations = { X = { disposition = wary timed_biases = {
// Opinion = { { type = opinion_insult value = -31 } } Antagonism = { ... } } } }
// of one country's entry of diplomacy_manager, between countries that still exist.
func (s *Save) readViews(id int64, n *pdx.Node) {
	if s.Countries[id] == nil {
		return
	}
	sum := func(n *pdx.Node) float64 {
		t := 0.0
		for _, b := range n.Kids() {
			t += b.Float("value", 0)
		}
		return t
	}
	for _, r := range n.Get("relations").Kids() {
		to := atoi64(r.Key)
		if !r.IsBlock || to == id || s.Countries[to] == nil {
			continue
		}
		biases := r.Get("timed_biases")
		v := View{From: id, To: to, Attitude: r.Str("disposition", ""), AtWar: r.Get("war") != nil,
			Opinion: sum(biases.Get("Opinion")), Antagonism: sum(biases.Get("Antagonism"))}
		if v.Attitude != "" || v.AtWar || v.Opinion != 0 || v.Antagonism != 0 {
			s.Views = append(s.Views, v)
		}
	}
}
