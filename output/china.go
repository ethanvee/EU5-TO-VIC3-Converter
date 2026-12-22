package output

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
)

// The Opium Wars and the Heavenly Kingdom (the Taiping rebellion) in a converted
// world (see convert/historical.go).
//
// The normal game only has unrecognized countries ban opium, and only sends
// missionaries to c:CHI through a treaty port of a Christian country. Both come
// from the China of 1836, which is weak and closed. A converted China can be a
// recognized great power without treaty ports. Everything after that is still
// up to the game: China has to buy much of its opium from one great power, and
// the south of China has to be in turmoil.

const (
	opiumEvents    = "events/opium_wars_events.txt"
	opiumEntries   = "common/journal_entries/00_opium_wars.txt"
	missionEntries = "common/journal_entries/00_taiping.txt"
	missionEvents  = "events/heavenly_kingdom_events.txt"
	missionPeople  = "common/character_templates/country_chi.txt"
	missionTexts   = "content_304" // localization/<language>/content_304_l_<language>.yml
	rebelTag       = "TPG"
)

func (e *eventFiles) opiumWars(o *convert.OpiumWars) {
	if o.Recognized {
		e.replace(opiumEvents, 1, "is_country_type = unrecognized", "OR = {\n\t\t\tis_country_type = unrecognized\n\t\t\tc:"+o.Country+" ?= THIS\n\t\t}")
	}
	if o.Country != "CHI" {
		e.replace(opiumEntries, 1, "c:CHI = THIS", "c:"+o.Country+" = THIS")
	}
}

// christianPower is a country that sends missionaries without a treaty port.
const christianPower = `country_rank >= rank_value:major_power
				has_diplomatic_relevance = ROOT
				religion = { has_discrimination_trait = heritage_christian }`

func (e *eventFiles) heavenlyKingdom(h *convert.HeavenlyKingdom) {
	port := "any_neighbouring_state = { is_treaty_port = yes custom_tooltip = { text = owner_is_christian_tt owner = { religion = { has_discrimination_trait = heritage_christian } } } }"
	e.replace(missionEntries, 1, port, `OR = {
			any_neighbouring_state = {
				is_treaty_port = yes
				custom_tooltip = {
					text = owner_is_christian_tt
					owner = { religion = { has_discrimination_trait = heritage_christian } }
				}
			}
			custom_tooltip = {
				text = eu5tovic3_christian_power_tt
				any_country = {
				`+christianPower+`
				}
			}
		}`)
	// without a treaty port they land on the coast of South China
	end := "save_scope_as = treaty_port_scope owner = { save_scope_as = treaty_port_owner } } }"
	e.replace(missionEvents, 1, end+" } option = { name = heavenly.1.a", `save_scope_as = treaty_port_scope
				owner = {
					save_scope_as = treaty_port_owner
				}
			}
		}
		if = {
			limit = { NOT = { exists = scope:missionary_state } }
			random_scope_state = {
				limit = {
					is_incorporated = yes
					is_capital = no
					is_coastal = yes
					region = sr:region_south_china
				}
				alternative_limit = {
					is_incorporated = yes
					is_capital = no
				}
				set_variable = open_to_missionaries_state
				save_scope_as = missionary_state
			}
			random_country = {
				limit = {
				`+christianPower+`
				}
				save_scope_as = treaty_port_owner
				capital = { save_scope_as = treaty_port_scope }
			}
		}
	}

	option = {
		name = heavenly.1.a`)
	for _, rel := range []string{missionEntries, missionEvents, missionPeople} {
		t := e.get(rel)
		if rel == missionPeople {
			// only the leaders of the rebels
			t = regexp.MustCompile(`(?ms)^`+rebelTag+`_\w+ = \{.*?^\}`).ReplaceAllStringFunc(t, func(s string) string {
				return strings.ReplaceAll(s, "rel:protestant", "rel:"+h.Mission)
			})
			e.set(rel, t)
			continue
		}
		t = regexp.MustCompile(`\brel:protestant\b`).ReplaceAllLiteralString(t, "rel:"+h.Mission)
		t = regexp.MustCompile(`\brel:confucian\b`).ReplaceAllLiteralString(t, "rel:"+h.Faith)
		t = regexp.MustCompile(`\bcu:manchu\b`).ReplaceAllLiteralString(t, "cu:"+h.Court)
		t = regexp.MustCompile(`\bc:CHI\b`).ReplaceAllLiteralString(t, "c:"+h.Country)
		e.set(rel, t)
	}
}

// rebelDefinition is the Heavenly Kingdom: of all the Chinese, with the faith
// the missionaries brought.
func (wr *writer) rebelDefinition(def *pdx.Node, cultures []string, h *convert.HeavenlyKingdom) *pdx.Node {
	n := def.Clone()
	list := block("cultures")
	for _, cu := range cultures {
		list.Children = append(list.Children, &pdx.Node{Value: cu})
	}
	setChild(n, list)
	setChild(n, val("religion", h.Mission))
	return n
}

// missionTexts are the texts of the missions with the faith of the missionaries.
func (wr *writer) heavenTexts(lang string, h *convert.HeavenlyKingdom) string {
	var sb strings.Builder
	sb.WriteString(wr.retold(lang, missionTexts, "GetReligion('protestant')", "GetReligion('"+h.Mission+"')"))
	sb.WriteString(" eu5tovic3_christian_power_tt:0 \"A Christian great or major power has dealings with our country\"\n")
	if lang == "english" {
		sb.WriteString(" je_taiping_revolution_status:0 \"Defeat the devils of [SCOPE.sCountry('china_scope').GetName].\"\n")
	}
	return sb.String()
}

var textRe = regexp.MustCompile(`(?m)^[ \t]*([A-Za-z0-9_.\-]+):\d*[ \t]*"(.*)"[ \t]*(?:#.*)?$`)

// retold are the texts of one of the game's localization files that have from in
// them, with to in its place.
func (wr *writer) retold(lang, file, from, to string) string {
	if from == to || wr.w.Game == nil || wr.w.Game.Dir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(wr.w.Game.Dir, "localization", lang, file+"_l_"+lang+".yml"))
	if err != nil {
		return ""
	}
	var sb strings.Builder
	for _, m := range textRe.FindAllStringSubmatch(strings.ReplaceAll(string(b), "\r", ""), -1) {
		if strings.Contains(m[2], from) {
			fmt.Fprintf(&sb, " %s:0 \"%s\"\n", m[1], strings.ReplaceAll(m[2], from, to))
		}
	}
	return sb.String()
}
