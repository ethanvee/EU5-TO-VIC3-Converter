package output

// The Holy Roman Empire as a power bloc (HolyRomanEmpire = power_bloc; see
// convert/empire.go): a kind of power bloc of its own, a principle group that
// only it can have, and the rules that let an emperor of any rank lead it.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"eu5tovic3/convert"
)

const (
	empireIdentity = "identity_eu5tovic3_empire"
	empireGroup    = "principle_group_eu5tovic3_empire"
	empireLevel    = "principle_eu5tovic3_empire_" // + 1, 2 or 3
	empireName     = "EU5TOVIC3_HOLY_ROMAN_EMPIRE"

	// what still binds the princes to the Empire at the start
	princeModifier = "eu5tovic3_imperial_prince"
	princeYears    = 5
)

// empirePowerBloc writes the Holy Roman Empire.
func (wr *writer) empirePowerBloc() error {
	e := wr.w.Empire
	if e == nil {
		return nil
	}
	rules, err := wr.empireRules()
	if err != nil {
		return err
	}
	files := map[string]string{
		"common/history/power_blocs/zz_eu5tovic3_power_blocs.txt":              empireHistory(e),
		"common/power_bloc_identities/zz_eu5tovic3_identities.txt":             empireKind(e),
		"common/power_bloc_principle_groups/zz_eu5tovic3_principle_groups.txt": empirePrincipleGroup,
		"common/power_bloc_principles/zz_eu5tovic3_principles.txt":             empirePrinciples,
		"common/static_modifiers/zz_eu5tovic3_empire.txt":                      empireModifier,
	}
	for f, text := range rules {
		files["common/scripted_rules/"+f] = text
	}
	for _, lang := range languages {
		files[fmt.Sprintf("localization/%s/eu5tovic3_empire_l_%s.yml", lang, lang)] = "l_" + lang + ":\n" + empireTexts
	}
	for _, f := range keys(files) {
		if err := wr.write(f, bom+files[f]); err != nil {
			return err
		}
	}
	return nil
}

// empireHistory creates the power bloc at the start.
func empireHistory(e *convert.Empire) string {
	var sb strings.Builder
	sb.WriteString("# The Holy Roman Empire of the EU5 save (EU5 to Victoria 3 converter).\n# Subjects of its members belong to it as well.\nPOWER_BLOCS = {\n")
	for _, m := range e.Members {
		fmt.Fprintf(&sb, "\tc:%s ?= { add_modifier = { name = %s years = %d is_decaying = yes } }\n", m, princeModifier, princeYears)
	}
	fmt.Fprintf(&sb, "\tc:%s ?= {\n\t\tcreate_power_bloc = {\n\t\t\tname = %s\n", e.Leader, empireName)
	if e.Color != [3]int{} {
		fmt.Fprintf(&sb, "\t\t\tmap_color = { %d %d %d }\n", e.Color[0], e.Color[1], e.Color[2])
	}
	fmt.Fprintf(&sb, "\t\t\tfounding_date = %s\n\t\t\tidentity = %s\n\t\t\tprinciple = %s1\n", e.Founded, empireIdentity, empireLevel)
	for _, m := range e.Members {
		fmt.Fprintf(&sb, "\t\t\tmember = c:%s\n", m)
	}
	sb.WriteString("\t\t}\n")
	if e.Authority > 1 {
		fmt.Fprintf(&sb, "\t\tpower_bloc = {\n\t\t\tadd_principle = %s%d\n\t\t}\n", empireLevel, e.Authority)
	}
	if e.Principle != "" {
		// a second principle needs the Sphere of Influence DLC, as in vanilla
		fmt.Fprintf(&sb, "\t\tif = {\n\t\t\tlimit = {\n\t\t\t\thas_dlc_feature = power_bloc_features\n\t\t\t}\n\t\t\tpower_bloc = {\n\t\t\t\tadd_principle = %s\n\t\t\t}\n\t\t}\n", e.Principle)
	}
	sb.WriteString("\t}\n}\n")
	return sb.String()
}

// empireKind is the Empire's kind of power bloc. Next to the emperor's
// legitimacy and his worst relations with a member (a fifth of what they cost
// other power blocs: with 90 princes one always hates him), cohesion depends on
// the faith of the members and on new members beyond those of the start.
func empireKind(e *convert.Empire) string {
	force, faith := "", ""
	if e.OneFaith {
		force = "\t\tpower_bloc_leader_can_force_state_religion_bool = yes\n"
		faith = `
		add = {
			value = 0
			scope:power_bloc = {
				every_power_bloc_member = {
					if = {
						limit = {
							NOT = { religion = root.religion }
						}
						add = -1
					}
				}
			}
			min = -25
			desc = EU5TOVIC3_COHESION_OTHER_FAITH
		}
`
	}
	return fmt.Sprintf(`# The Holy Roman Empire (EU5 to Victoria 3 converter): only the bloc of that name has it.
%s = {
	power_bloc_modifier = {
%s		power_bloc_mandate_progress_per_great_power_member_add = 10
		power_bloc_mandate_progress_per_major_power_member_add = 5
		power_bloc_mandate_progress_per_minor_power_member_add = 2
		power_bloc_mandate_progress_per_unrecognized_major_power_member_add = 2
		power_bloc_mandate_progress_per_unrecognized_regional_power_member_add = 1
	}

	# leading a power bloc takes 500 influence, which a small emperor doesn't have
	leader_modifier = {
		country_influence_add = 400
	}

	non_leader_modifier = {
	}

	member_modifier = {
	}

	possible = {
		always = yes
	}

	can_leave = {
		OR = {
			is_power_bloc_leader = yes
			power_bloc = {
				leverage_advantage = {
					target = root
					value <= 30
				}
			}
		}
	}

	icon = "gfx/interface/icons/central_identity_pillars_icons/sovereign_empire.dds"
	background = "gfx/interface/power_blocs/backgrounds/pb_background_generic.dds"

	# nobody can found a second one
	visible = {
		always = no
	}

	mandate_progress = power_bloc_mandate_progress_by_rank

	cohesion = {
		add = {
			value = 40
			desc = POWER_BLOC_COHESION_BASE
		}

		add = {
			value = legitimacy
			multiply = 0.2
			desc = EU5TOVIC3_COHESION_LEGITIMACY
		}

		add = {
			if = {
				limit = { exists = scope:with_country }
				add = "scope:power_bloc.power_bloc_worst_leader_relations_with(scope:with_country)"
			}
			else_if = {
				limit = { exists = scope:without_country }
				add = "scope:power_bloc.power_bloc_worst_leader_relations_without(scope:without_country)"
			}
			else = {
				add = scope:power_bloc.power_bloc_worst_leader_relations
			}
			divide = define:NDiplomacy|MIN_RELATIONS
			multiply = -20
			max = 0
			desc = POWER_BLOC_COHESION_WORST_LEADER_RELATIONS
		}
%s
		add = {
			value = %d
			subtract = scope:power_bloc.num_power_bloc_members
			if = {
				limit = { exists = scope:with_country }
				subtract = 1
			}
			else_if = {
				limit = { exists = scope:without_country }
				add = 1
			}
			multiply = 2
			max = 0
			desc = EU5TOVIC3_COHESION_NEW_MEMBERS
		}
	}

	ai_weight = {
		value = 0
	}
}
`, empireIdentity, force, faith, e.Size)
}

// empireModifier holds the princes at first. A prince of the computer leaves
// when the emperor's leverage on him is far below what he keeps for himself. In
// a test game of December 2026 that was so for 14 of 91 princes, and 13 of them
// were gone after three weeks. With this most of them stay for a while: worked
// out with the leverage of that game, one leaves at once and two or three a year
// after that, until it has faded and the Empire is what it was without it.
const empireModifier = "# The Holy Roman Empire (EU5 to Victoria 3 converter): what still binds its princes to it at the start. It fades.\n" +
	princeModifier + " = {\n\ticon = \"gfx/interface/icons/timed_modifier_icons/modifier_flag_positive.dds\"\n\tcountry_leverage_resistance_mult = -0.75\n}\n"

// empirePrincipleGroup and empirePrinciples: the emperor's authority, EU5's law
// on the power of the emperor. Every kind of power bloc needs a principle of
// its own to hold together.
const empirePrincipleGroup = empireGroup + ` = {
	primary_for_identity = ` + empireIdentity + `
	unlocking_identity = ` + empireIdentity + `

	levels = {
		` + empireLevel + `1
		` + empireLevel + `2
		` + empireLevel + `3
	}
}
`

const empirePrinciples = `# The authority of the Holy Roman Emperor (EU5 to Victoria 3 converter), after EU5's law on it.

# Kaisertum: members hold their lands from the Empire
` + empireLevel + `1 = {
	icon = "gfx/interface/icons/principles_icons/vassals_subjects.dds"
	background = "gfx/interface/icons/principles_icons/principle_tier_1.dds"

	member_modifier = {
		country_legitimacy_base_add = 5
	}

	ai_weight = {
		value = 10000 # the Empire doesn't hold together without it
	}
}

# Improved Imperial Authority
` + empireLevel + `2 = {
	icon = "gfx/interface/icons/principles_icons/vassals_subjects.dds"
	background = "gfx/interface/icons/principles_icons/principle_tier_2.dds"

	leader_modifier = {
		country_influence_add = 100
	}

	member_modifier = {
		country_legitimacy_base_add = 5
	}

	ai_weight = {
		value = 1000
	}
}

# Revoke the Privilegia: the emperor can make members his subjects
` + empireLevel + `3 = {
	icon = "gfx/interface/icons/principles_icons/vassals_subjects.dds"
	background = "gfx/interface/icons/principles_icons/principle_tier_3.dds"

	power_bloc_modifier = {
		power_bloc_leader_can_make_subjects_bool = yes
	}

	leader_modifier = {
		country_influence_add = 200
	}

	member_modifier = {
		country_legitimacy_base_add = 5
	}

	# in EU5 no emperor of the computer comes this far
	ai_weight = {
		value = 0
	}
}
`

const empireTexts = ` ` + empireName + `:0 "$dyn_c_hre_monarchy$"
 ` + empireIdentity + `:0 "Elective Empire"
 ` + empireIdentity + `_desc:0 "Many princes under one emperor. The Empire holds together as long as its emperor is respected, however small his own lands are."
 ` + empireGroup + `:0 "Imperial Authority"
 ` + empireGroup + `_desc:0 "What the Emperor may ask of the princes who hold their lands from the Empire."
 ` + empireLevel + `1_desc:0 "$` + empireGroup + `_desc$"
 ` + empireLevel + `2_desc:0 "$` + empireGroup + `_desc$"
 ` + empireLevel + `3_desc:0 "$` + empireGroup + `_desc$"
 ` + princeModifier + `:0 "Prince of the Empire"
 ` + princeModifier + `_desc:0 "Old oaths and courts still bind this country to the Holy Roman Empire. They count for less every year."
 EU5TOVIC3_COHESION_LEGITIMACY:0 "[Concept('concept_power_bloc_leader','$concept_power_bloc_leader_extra_short|q$')] [concept_legitimacy]"
 EU5TOVIC3_COHESION_OTHER_FAITH:0 "[Concept('concept_power_bloc_member','$concept_power_bloc_members|q$')] of another faith than the Emperor"
 EU5TOVIC3_COHESION_NEW_MEMBERS:0 "More [Concept('concept_power_bloc_member','$concept_power_bloc_members|q$')] than at the start"
`

var scriptedRule = regexp.MustCompile(`(?ms)^(can_lead_power_bloc|is_weak_power_bloc)([ \t]*=[ \t]*\{)(.*?)^\}`)

// empireRules are vanilla's scripted rules with an exception for the Empire: its
// emperor leads it whatever the rank of his country (others have to be major
// powers), and it isn't weak while he is no great power.
func (wr *writer) empireRules() (map[string]string, error) {
	out := map[string]string{}
	if wr.w.Game == nil || wr.w.Game.Dir == "" {
		return out, nil
	}
	files, _ := filepath.Glob(filepath.Join(wr.w.Game.Dir, "common", "scripted_rules", "*.txt"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(strings.TrimPrefix(string(b), bom), "\r\n", "\n")
		if changed := empireRule(text); changed != text {
			out[filepath.Base(f)] = "# Changed by the EU5 to Victoria 3 converter: the Holy Roman Emperor leads the Empire whatever the rank of his country.\n" + changed
		}
	}
	return out, nil
}

func empireRule(text string) string {
	return scriptedRule.ReplaceAllStringFunc(text, func(m string) string {
		p := scriptedRule.FindStringSubmatch(m)
		if p[1] == "is_weak_power_bloc" {
			return p[1] + p[2] + p[3] + "\tNOT = { has_identity = identity:" + empireIdentity + " }\n}"
		}
		inner := strings.ReplaceAll(strings.Trim(p[3], "\n"), "\n", "\n\t\t")
		return p[1] + p[2] + "\n\tOR = {\n\t\tAND = {\n\t\t" + inner + "\n\t\t}\n\t\tpower_bloc ?= { has_identity = identity:" + empireIdentity + " }\n\t}\n}"
	})
}
