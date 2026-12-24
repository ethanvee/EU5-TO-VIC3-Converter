package eu5

import "eu5tovic3/pdx"

// Organization is an international organization: the Holy Roman Empire, a
// league, the Catholic Church and so on.
type Organization struct {
	Type    string // hre, ...
	Leader  int64  // -1 = nobody
	Senior  int64  // the senior partner of a union, -1 = none
	Members []int64
	Color   [3]int            // map colour (zero = none in the save)
	Created string            // creation date, as in the save: 962.2.2
	Laws    map[string]string // law -> the policy in force
}

func (s *Save) readOrganizations(b []byte, idx map[string]pdx.Span) {
	sp, ok := idx["international_organization_manager"]
	if !ok {
		return
	}
	db, ok := pdx.FindChildSpan(b, sp, "database")
	if !ok {
		return
	}
	pdx.ForEachEntry(b, db, func(_ string, n *pdx.Node) {
		if !n.IsBlock { // an organization that no longer exists
			return
		}
		o := Organization{Type: n.Str("type", ""), Leader: atoi64(n.Str("leader", "-1")), Senior: -1,
			Created: n.Str("creation_date", ""), Laws: map[string]string{}}
		o.Color, _ = color3(n.Get("map_color"))
		for _, m := range n.ListOf("all_members") {
			o.Members = append(o.Members, atoi64(m))
		}
		for _, m := range n.Get("countries_with_special_status_v2").ListOf("senior_partner") {
			o.Senior = atoi64(m)
		}
		for _, l := range n.Get("implemented_laws").Kids() {
			if p := l.Str("object", ""); p != "" {
				o.Laws[l.Key] = p
			}
		}
		s.Organizations = append(s.Organizations, o)
	})
}
