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
// recognized great power without treaty ports. For the Opium Wars China also has
// to buy much of its opium from one great power. The converter starts that trade
// (convert/opium.go), and here neither of them has a tariff on it. The rest is up
// to the game.
//
// The cult of the Heavenly Kingdom needs a China in turmoil: more than 15% of a
// state's people have to be radicals. In a 35-year test game a content, well-fed
// China never had more than 12% anywhere. So the cult also grows on what drove
// people to it in the 1840s, disasters without help from the court (hardTimes).
// The game has these itself: droughts, floods and epidemics, each of which hits
// about ten Chinese states at once, for half a year to two years.

const (
	opiumEvents    = "events/opium_wars_events.txt"
	opiumEntries   = "common/journal_entries/00_opium_wars.txt"
	missionEntries = "common/journal_entries/00_taiping.txt"
	missionEvents  = "events/heavenly_kingdom_events.txt"
	missionPeople  = "common/character_templates/country_chi.txt"
	missionEffects = "common/scripted_effects/00_victoria_scripted_effects.txt"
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

// opiumTariffs keeps the opium trade of the Opium Wars free of tariffs, as China
// has it in the normal game. There the seller even subsidizes it, but opium is
// far cheaper with the seller than in China anyway.
func opiumTariffs(o *convert.OpiumWars, tag string) string {
	if o == nil || o.Seller == "" || tag != o.Country && tag != o.Seller {
		return ""
	}
	way := "import"
	if tag == o.Seller {
		way = "export"
	}
	return "\t\tset_" + way + "_tariff_level = {\n\t\t\tgoods = g:opium\n\t\t\tlevel = no_tariffs_or_subventions\n\t\t}\n"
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
					any_neighbouring_state = { owner = ROOT }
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
	// the states that join the rebels and their leaders. What these do to the
	// Manchu stays with the Manchu: people of the court's culture can live all
	// over a converted China
	for _, effect := range []string{"assign_taiping_states", "create_taiping_characters"} {
		e.within(missionEffects, effect, func(s string) string {
			s = strings.ReplaceAll(s, "rel:protestant", "rel:"+h.Mission)
			return strings.ReplaceAll(s, "c:CHI", "c:"+h.Country)
		})
	}
	e.hardTimes()
}

// hardTimesFile has the condition for hard times in a state. The cult remembers
// them for a year (eu5tovic3_hard_times_var), unless relief comes.
const (
	hardTimesFile    = "common/scripted_triggers/zz_eu5tovic3_events.txt"
	hardTimesTrigger = `# Historical events (EU5 to Victoria 3 converter)

# for a state: a drought, a flood or an epidemic without relief from the government
eu5tovic3_hard_times = {
	custom_tooltip = {
		text = eu5tovic3_hard_times_tt
		NOT = { has_decree = decree_emergency_relief }
		state_region = {
			OR = {
				has_harvest_condition = drought
				has_harvest_condition = flood
				has_harvest_condition = disease_outbreak
			}
		}
	}
}
`
)

// hardTimes makes the cult of the Heavenly Kingdom grow on disasters that get no
// relief, besides the unrest it needs in the normal game. It starts in such a
// state, stirs up unrest in the states it holds and spreads to neighbours that
// suffer as well, no faster than in the normal game. The game's own decree
// Emergency Relief keeps a state out of its hands and breaks the cult up there.
func (e *eventFiles) hardTimes() {
	e.either(missionEntries, 2, "turmoil > 0.15", "eu5tovic3_hard_times = yes")
	e.replace(missionEntries, 1, "on_monthly_pulse = { random_events = { 5 = 0 1 = heavenly.3 } }", `on_monthly_pulse = {
		effect = {
			every_scope_state = {
				limit = { eu5tovic3_hard_times = yes }
				set_variable = {
					name = eu5tovic3_hard_times_var
					value = yes
					days = 365
				}
			}
			# relief: people stop listening, and in a few months the cult breaks up
			every_scope_state = {
				limit = {
					has_decree = decree_emergency_relief
					has_variable = eu5tovic3_hard_times_var
				}
				remove_variable = eu5tovic3_hard_times_var
			}
			every_scope_state = {
				limit = {
					has_decree = decree_emergency_relief
					has_modifier = god_worshippers
				}
				random = {
					chance = 25
					remove_modifier = god_worshippers
					remove_variable = cult_center
				}
			}
			# no relief: the cult turns the people against the court
			every_scope_state = {
				limit = {
					has_modifier = god_worshippers
					has_variable = eu5tovic3_hard_times_var
					turmoil < 0.2
				}
				add_radicals_in_state = {
					value = small_radicals
					strata = lower
				}
			}
		}
		random_events = {
			5 = 0
			1 = heavenly.3
		}
	}`)
	e.either(missionEvents, 3, "turmoil >= 0.10", "has_variable = eu5tovic3_hard_times_var")
	e.replace(missionEvents, 1, "name = heavenly.2.a", "name = heavenly.2.a\n\t\tcustom_tooltip = { text = eu5tovic3_relief_tt }")
	// the rebels always get a state to start in
	e.replace(missionEvents, 1, "radical_fraction = { value >= 0.15 } } save_scope_as = heavenly_kingdom_spawn",
		"radical_fraction = { value >= 0.15 }\n\t\t\t}\n\t\t\talternative_limit = { has_variable = cult_center }\n\t\t\tsave_scope_as = heavenly_kingdom_spawn")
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
	const relief = "[GetDecreeType('decree_emergency_relief').GetName]"
	sb.WriteString(" eu5tovic3_hard_times_tt:0 \"A drought, a flood or an epidemic goes without " + relief + "\"\n")
	sb.WriteString(" eu5tovic3_relief_tt:0 \"The cult finds its followers where droughts, floods and epidemics go without help. " + relief + " keeps a state out of its hands.\"\n")
	sb.WriteString(" je_heavenly_kingdom_main_status:0 \"The cult finds its followers where a drought, a flood or an epidemic goes without help, and for a year after it. A state that gets " + relief + " is safe from it, and there it breaks up within a few months. With four states it will rise against us.\"\n")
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
