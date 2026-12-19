package output

// Great powers: scaled country rank thresholds and the great power legacy
// modifier. Ported from Damiaan's EU5toVic3 converter (version 15).

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var rankThreshold = regexp.MustCompile(`(prestige_average_threshold\s*=\s*)([0-9.]+)`)

// countryRanks writes the country ranks with the prestige thresholds scaled
// (see convert.rankScale).
func (wr *writer) countryRanks() error {
	scale := wr.w.RankScale
	if scale <= 1.001 || wr.w.Game == nil {
		return nil
	}
	files := make([]string, 0, len(wr.w.Game.RankFiles))
	for f := range wr.w.Game.RankFiles {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		text := wr.w.Game.RankFiles[f]
		out := rankThreshold.ReplaceAllStringFunc(text, func(m string) string {
			p := rankThreshold.FindStringSubmatch(m)
			v, err := strconv.ParseFloat(p[2], 64)
			if err != nil {
				return m
			}
			return p[1] + strconv.FormatFloat(v*scale, 'f', 2, 64)
		})
		if out == text {
			continue
		}
		head := fmt.Sprintf("# Prestige thresholds multiplied by %.2f by the EU5 to Victoria 3 converter: the converted world has that many\n# times more countries than 1836, which lowers the average prestige the thresholds are compared with.\n", scale)
		out = bom + head + strings.TrimPrefix(out, bom)
		if err := wr.write("common/country_ranks/"+f, out); err != nil {
			return err
		}
	}
	return nil
}

// legacyModifier writes the static modifier behind the great power legacy:
// +1 prestige, scaled per country with the multiplier of add_modifier.
func (wr *writer) legacyModifier() error {
	any := false
	for _, cc := range wr.w.Countries {
		if cc.PrestigeLegacy > 0 {
			any = true
			break
		}
	}
	if !any {
		return nil
	}
	if err := wr.write("common/static_modifiers/zz_eu5tovic3_great_power_legacy.txt", bom+
		"# Starting prestige of the strongest EU5 great powers (EU5 to Victoria 3 converter).\n"+
		"# Each country gets it with a multiplier; it decays to nothing over 20 years.\n"+
		"eu5tovic3_great_power_legacy = {\n\ticon = \"gfx/interface/icons/timed_modifier_icons/modifier_flag_positive.dds\"\n\tcountry_prestige_add = 1\n}\n"); err != nil {
		return err
	}
	for _, lang := range languages {
		text := fmt.Sprintf("%sl_%s:\n eu5tovic3_great_power_legacy:0 \"Great Power Legacy\"\n eu5tovic3_great_power_legacy_desc:0 \"This country was one of the great powers of the world in Europa Universalis V. Its standing fades over twenty years.\"\n", bom, lang)
		if err := wr.write(fmt.Sprintf("localization/%s/eu5tovic3_legacy_l_%s.yml", lang, lang), text); err != nil {
			return err
		}
	}
	return nil
}
