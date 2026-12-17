package output

// Cultural acceptance from EU5 accepted and tolerated cultures
// (AcceptedCultures share/modifier). Ported from Damiaan's EU5toVic3
// converter (version 14).

import (
	"fmt"
	"strings"
)

func acceptanceModifier(tag string) string { return "eu5tovic3_acceptance_" + strings.ToLower(tag) }

// acceptanceModifiers writes one static modifier per country with the
// acceptance of its EU5 accepted and tolerated cultures.
func (wr *writer) acceptanceModifiers() error {
	w := wr.w
	var sb strings.Builder
	var mods []string
	for _, tag := range w.Order {
		cc := w.Countries[tag]
		if cc == nil || len(cc.Acceptance) == 0 {
			continue
		}
		key := acceptanceModifier(tag)
		mods = append(mods, key)
		fmt.Fprintf(&sb, "%s = {\n\ticon = \"gfx/interface/icons/timed_modifier_icons/modifier_flag_positive.dds\"\n", key)
		for _, cu := range keys(cc.Acceptance) {
			fmt.Fprintf(&sb, "\tcountry_%s_cultural_acceptance_add = %d\n", cu, cc.Acceptance[cu])
		}
		sb.WriteString("}\n\n")
	}
	if len(mods) == 0 {
		return nil
	}
	if err := wr.write("common/static_modifiers/zz_eu5tovic3_acceptance.txt", bom+
		"# Cultural acceptance from the accepted (+20) and tolerated (+10) cultures of EU5 (EU5 to Victoria 3 converter).\n\n"+sb.String()); err != nil {
		return err
	}
	for _, lang := range languages {
		var lb strings.Builder
		fmt.Fprintf(&lb, "%sl_%s:\n", bom, lang)
		for _, k := range mods {
			fmt.Fprintf(&lb, " %s:0 \"Accepted Cultures of the Past\"\n %s_desc:0 \"Cultures this country accepted or tolerated in Europa Universalis V.\"\n", k, k)
		}
		if err := wr.write(fmt.Sprintf("localization/%s/eu5tovic3_acceptance_l_%s.yml", lang, lang), lb.String()); err != nil {
			return err
		}
	}
	wr.logf("Accepted cultures: %d countries get an \"Accepted Cultures of the Past\" modifier.", len(mods))
	return nil
}
