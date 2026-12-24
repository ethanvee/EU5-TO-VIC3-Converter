package output

import (
	"fmt"
	"strings"

	"eu5tovic3/convert"
)

// The United States' own chains for the country that takes their place (see
// convert/destiny.go for who that is and what land it is about).
//
//   - Manifest Destiny: in the normal game a decision of c:USA that claims fixed
//     states, with a journal entry for the Mexican Cession and one for the
//     Frontier Wars. The decision here claims the land worked out for this
//     country. The two entries are new ones, because the game's texts are about
//     Mexico and the American people. Land of its subjects counts as its own.
//   - The Monroe Doctrine: a variable of c:USA's 1836 history that makes its
//     computer player look at the Americas, and most of all at the Pacific
//     coast. Here it looks at the land of its Manifest Destiny.
//   - The Louisiana Purchase: new, modelled on the game's sale of Alaska.
//   - The railway from coast to coast: the game's own entry with another route,
//     also where the computer builds it.

const (
	destinyDecision = "common/decisions/manifest_destiny.txt"
	strategyFile    = "common/ai_strategies/00_default_strategy.txt"
	railwayEntry    = "common/journal_entries/00_major_railroads.txt"
	railwayEvents   = "events/major_railways.txt"
	railwayBuilding = "common/buildings/11_private_infrastructure.txt"
	// destinyFile is the name of the converter's own files about it
	destinyFile = "zz_eu5tovic3_destiny.txt"
	// destinyMark is a variable of the country. It stays when the country takes
	// another tag by forming a nation.
	destinyMark = "eu5tovic3_destiny"
	destinyHead = "# Manifest Destiny and the Louisiana Purchase (EU5 to Victoria 3 converter)\n\n"
)

// purchaseYears: the price of the land is paid in this time.
const purchaseYears = 5

// destinyGoals are the two steps of Manifest Destiny that are left to take.
func destinyGoals(d *convert.Destiny) []destinyGoal {
	var out []destinyGoal
	for i, g := range []destinyGoal{{"frontier", d.Frontier, 1}, {"beyond", d.Beyond, 2}} {
		if len(g.states) > 0 {
			g.event = i + 1
			out = append(out, g)
		}
	}
	return out
}

type destinyGoal struct {
	key    string
	states []string
	event  int
}

// perState writes a line for every state (or region), with its name as %[1]s.
func perState(states []string, line string) string {
	var sb strings.Builder
	for _, st := range states {
		fmt.Fprintf(&sb, line, st)
	}
	return sb.String()
}

func (e *eventFiles) manifestDestiny(d *convert.Destiny) {
	if len(destinyGoals(d)) > 0 {
		e.within(destinyDecision, "manifest_destiny", func(string) string { return destinyClaims(d) })
	}
	if d.Focus != "" {
		e.replace(strategyFile, 1, "limit = { scope:region = sr:region_pacific_coast } add = 900",
			"limit = {\n\t\t\t\t\tscope:region = sr:"+d.Focus+"\n\t\t\t\t}\n\t\t\t\tadd = 900")
	}
}

// destinyClaims is the decision.
func destinyClaims(d *convert.Destiny) string {
	var sb strings.Builder
	sb.WriteString("manifest_destiny = {\n" +
		"\tis_shown = {\n\t\teu5tovic3_destiny_country = yes\n\t\tNOT = { has_variable = manifested_destiny }\n\t}\n\n" +
		"\tpossible = {\n\t\tis_subject = no\n\t\thas_technology_researched = nationalism\n\t\tOR = {\n" +
		perState(d.Regions, "\t\t\thas_interest_marker_in_region = sr:%[1]s\n") + "\t\t}\n\t}\n\n" +
		"\twhen_taken = {\n")
	for _, g := range destinyGoals(d) {
		fmt.Fprintf(&sb, "\t\tif = {\n\t\t\tlimit = { eu5tovic3_%[1]s_won = yes }\n\t\t\ttrigger_event = { id = eu5tovic3_destiny.%[2]d }\n\t\t}\n"+
			"\t\telse = {\n\t\t\tadd_journal_entry = { type = je_eu5tovic3_destiny_%[1]s }\n\t\t}\n", g.key, g.event)
	}
	sb.WriteString("\t\tig:ig_landowners ?= {\n\t\t\tadd_modifier = {\n\t\t\t\tname = ig_manifest_destiny\n\t\t\t\tdays = normal_modifier_time\n\t\t\t}\n\t\t}\n" +
		"\t\tig:ig_intelligentsia ?= {\n\t\t\tadd_modifier = {\n\t\t\t\tname = ig_manifest_destiny\n\t\t\t\tdays = normal_modifier_time\n\t\t\t\tmultiplier = -1\n\t\t\t}\n\t\t}\n")
	for _, g := range destinyGoals(d) {
		sb.WriteString(perState(g.states, "\t\ts:%[1]s = {\n\t\t\tif = {\n\t\t\t\tlimit = { any_scope_state = { NOT = { owner = ROOT } } }\n\t\t\t\tadd_claim = ROOT\n\t\t\t}\n\t\t}\n"))
	}
	sb.WriteString("\t\tset_variable = manifested_destiny\n\t}\n\n\tai_chance = {\n\t\tvalue = 10\n\t}\n}")
	return sb.String()
}

// railway changes the route of the first transcontinental railway. In the normal
// game it is for a country that holds New York and part of Nebraska; here for
// the country of Manifest Destiny, and whoever else holds the coast at both ends.
func (e *eventFiles) railway(d *convert.Destiny) {
	west, east := d.Route[0], d.Route[len(d.Route)-1]
	part := func(st, more string) string {
		if st == west || st == east {
			more += " is_coastal = yes"
		}
		return "any_scope_state = { state_region = s:" + st + more + " }"
	}
	var hold, built, build []string
	for _, st := range d.Route {
		hold = append(hold, part(st, ""))
		built = append(built, part(st, " has_building = building_railway"))
		build = append(build, "state_region = s:"+st)
	}
	e.replace(railwayEntry, 1, "owns_entire_state_region = STATE_NEW_YORK any_scope_state = { state_region = s:STATE_NEBRASKA }",
		"OR = {\n\t\t\teu5tovic3_destiny_country = yes\n\t\t\tAND = {\n\t\t\t\t"+part(west, "")+"\n\t\t\t\t"+part(east, "")+"\n\t\t\t}\n\t\t}")
	e.replace(railwayEntry, 1, "owns_entire_state_region = STATE_NEBRASKA owns_entire_state_region = STATE_CALIFORNIA", strings.Join(hold, "\n\t\t"))
	var was, wasBuilt []string
	for _, st := range []string{"NEBRASKA", "WYOMING", "UTAH", "NEVADA", "CALIFORNIA"} {
		was = append(was, "state_region = s:STATE_"+st)
		wasBuilt = append(wasBuilt, "any_scope_state = { state_region = s:STATE_"+st+" has_building = building_railway }")
	}
	e.replace(railwayEntry, 1, strings.Join(wasBuilt, " "), strings.Join(built, "\n\t\t\t"))
	e.replace(railwayBuilding, 1, strings.Join(was, " "), strings.Join(build, "\n\t\t\t\t\t"))
	// where the event is on the map
	e.replace(railwayEvents, 1, "state_region = s:STATE_CALIFORNIA", "state_region = s:"+west)
}

// destinyStart is what the country has in its history: the United States'
// Monroe Doctrine, and the mark for the rest.
const destinyStart = "\t\tset_variable = monroe_doctrine\n\t\tset_variable = " + destinyMark + "\n"

// destinyOwn are the converter's own files about it.
func destinyOwn(d *convert.Destiny) map[string]string {
	out := map[string]string{
		"common/scripted_triggers/": destinyTriggers(d),
		"common/scripted_effects/":  destinyEffects(d),
		"common/journal_entries/":   destinyEntries(d),
		"events/":                   destinyEvents(d),
		"common/script_values/":     fmt.Sprintf(purchaseValues, purchaseYears*52),
		"common/scripted_buttons/":  purchaseButton,
		"common/static_modifiers/":  purchaseModifiers,
	}
	for dir, text := range out {
		delete(out, dir)
		out[dir+destinyFile] = bom + destinyHead + text
	}
	return out
}

func destinyTriggers(d *convert.Destiny) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `# for a country: it takes the place of the United States. The tag is for a
# revolution that wins, the variable for a country that forms another nation
eu5tovic3_destiny_country = {
	OR = {
		c:%s ?= this
		has_variable = `+destinyMark+`
	}
}

# for a state region: every part of it belongs to root or its subjects
eu5tovic3_all_ours = {
	custom_tooltip = {
		text = eu5tovic3_all_ours_tt
		any_scope_state = {
			owner = {
				OR = {
					this = root
					is_subject_of = root
				}
			}
			count = all
		}
	}
}
`, d.Country)
	for _, g := range destinyGoals(d) {
		fmt.Fprintf(&sb, "\neu5tovic3_%s_won = {\n%s}\n", g.key, perState(g.states, "\ts:%[1]s = { eu5tovic3_all_ours = yes }\n"))
	}
	sb.WriteString(`
# for a state: it is part of the land of the Louisiana Purchase
eu5tovic3_louisiana = {
	OR = {
` + perState(d.ForSale, "\t\tstate_region = s:%[1]s\n") + `	}
}

# for a state: a power from overseas holds it, or a subject of one
eu5tovic3_overseas_land = {
	owner = {
		OR = {
			AND = {
				is_subject = no
				NOT = { is_in_geographic_region = geographic_region_americas }
			}
			top_overlord ?= {
				NOT = { is_in_geographic_region = geographic_region_americas }
			}
		}
	}
}

# there is land for sale
eu5tovic3_land_for_sale = {
	custom_tooltip = {
		text = eu5tovic3_land_for_sale_tt
		OR = {
` + perState(d.ForSale, "\t\t\ts:%[1]s = { any_scope_state = { eu5tovic3_overseas_land = yes } }\n") + `		}
	}
}

# for a power from overseas: it would listen to an offer of root
eu5tovic3_would_listen = {
	is_subject = no
	NOT = { is_in_geographic_region = geographic_region_americas }
	NOT = { has_war_with = root }
	relations:root >= 0
	eu5tovic3_land_people > 0
	eu5tovic3_buyer_income <= root.income
}

# for a state region: scope:eu5tovic3_seller or a subject of it holds part of it
eu5tovic3_sellers_land = {
	any_scope_state = {
		owner = {
			OR = {
				this = scope:eu5tovic3_seller
				is_subject_of = scope:eu5tovic3_seller
			}
		}
	}
}
`)
	return sb.String()
}

func destinyEffects(d *convert.Destiny) string {
	return `# root looks for the power from overseas that would listen to an offer. When
# there are several, it is the one with the most people on that land
eu5tovic3_look_for_seller = {
	hidden_effect = {
		if = {
			limit = { has_variable = eu5tovic3_seller }
			remove_variable = eu5tovic3_seller
		}
		ordered_country = {
			limit = { eu5tovic3_would_listen = yes }
			order_by = eu5tovic3_land_people
			root = {
				set_variable = { name = eu5tovic3_seller value = prev }
				set_variable = { name = eu5tovic3_people_there value = prev.eu5tovic3_land_people }
				set_variable = { name = eu5tovic3_price value = prev.eu5tovic3_land_price }
				set_variable = { name = eu5tovic3_weekly value = prev.eu5tovic3_weekly_payment }
			}
		}
	}
}

# for a state region: what scope:eu5tovic3_seller and its subjects hold of it
# goes to scope:eu5tovic3_buyer
eu5tovic3_sell_here = {
	every_scope_state = {
		limit = {
			owner = {
				OR = {
					this = scope:eu5tovic3_seller
					is_subject_of = scope:eu5tovic3_seller
				}
			}
		}
		state_region = {
			if = {
				limit = { scope:eu5tovic3_seller = { has_claim = prev } }
				remove_claim = scope:eu5tovic3_seller
			}
			add_claim = scope:eu5tovic3_buyer
		}
		set_state_owner = scope:eu5tovic3_buyer
	}
}

eu5tovic3_sell_louisiana = {
` + perState(d.ForSale, "\ts:%[1]s = { eu5tovic3_sell_here = yes }\n") + `}

# root claims that land
eu5tovic3_claim_louisiana = {
` + perState(d.ForSale, "\ts:%[1]s = { if = { limit = { eu5tovic3_sellers_land = yes } add_claim = root } }\n") + `}
`
}

// purchaseValues: the price is a pound for everyone who lives there, which is
// about what their taxes bring in twenty years. It is paid week by week.
const purchaseValues = `# for a power from overseas: the people on the land it and its subjects hold there
eu5tovic3_land_people = {
	value = 0
	every_scope_state = {
		limit = { eu5tovic3_louisiana = yes }
		add = state_population
	}
	every_subject_or_below = {
		every_scope_state = {
			limit = { eu5tovic3_louisiana = yes }
			add = state_population
		}
	}
}

# the price of that land: a pound for everyone who lives there, in tens of
# thousands
eu5tovic3_land_price = {
	value = eu5tovic3_land_people
	min = 100000
	divide = 10000
	round = yes
	multiply = 10000
}

# what the buyer pays every week, until it has paid all
eu5tovic3_weekly_payment = {
	value = eu5tovic3_land_price
	divide = %d
}

# the income a buyer needs: the payments take a fifth of it at most
eu5tovic3_buyer_income = {
	value = eu5tovic3_weekly_payment
	multiply = 5
}
`

const purchaseButton = `eu5tovic3_louisiana_button = {
	name = "eu5tovic3_louisiana_button"
	desc = "eu5tovic3_louisiana_button_desc"

	visible = {
		always = yes
	}

	cooldown = { days = 180 }

	ai_chance = {
		value = 100
	}

	possible = {
		custom_tooltip = {
			text = eu5tovic3_has_seller_tt
			has_variable = eu5tovic3_seller
		}
		custom_tooltip = {
			text = eu5tovic3_not_refused_tt
			NOT = { has_variable = eu5tovic3_refused }
		}
		in_default = no
	}

	effect = {
		eu5tovic3_look_for_seller = yes
		trigger_event = { id = eu5tovic3_destiny.3 popup = yes }
	}
}
`

const purchaseModifiers = `eu5tovic3_land_bought = {
	icon = gfx/interface/icons/timed_modifier_icons/modifier_coins_negative.dds
	country_expenses_add = 1
}

eu5tovic3_land_sold = {
	icon = gfx/interface/icons/timed_modifier_icons/modifier_coins_positive.dds
	country_tax_income_add = 1
}
`

func destinyEntries(d *convert.Destiny) string {
	var sb strings.Builder
	for _, g := range destinyGoals(d) {
		fmt.Fprintf(&sb, `je_eu5tovic3_destiny_%[1]s = {
	icon = "gfx/interface/icons/event_icons/event_map.dds"

	group = je_group_usa_manifest_destiny

	activation_description = {
		always = yes
	}

	outcome = {
		header = je_standard_completion_header
		effect_header = je_standard_on_completion_header
		color = "gold_positive"
		conclusion_desc = je_standard_completion_conclusion_desc
		trigger = {
			eu5tovic3_%[1]s_won = yes
		}
		effect = {
			trigger_event = { id = eu5tovic3_destiny.%[2]d }
		}
	}

	# bison hunting, when there are still peoples without a state
	on_monthly_pulse = {
		random_events = {
			10 = 0
			1 = manifest_destiny.3
		}
	}

	weight = 100

	transferable = no

	can_revolution_inherit = yes

	should_be_pinned_by_default_uninvolved_or_context = yes
}

`, g.key, g.event)
	}
	return sb.String() + `je_eu5tovic3_louisiana_purchase = {
	icon = "gfx/interface/icons/event_icons/event_map.dds"

	group = je_group_usa_manifest_destiny

	is_shown_when_inactive = {
		eu5tovic3_destiny_country = yes
		NOT = { has_variable = eu5tovic3_purchase_done }
	}

	possible = {
		is_subject = no
		has_technology_researched = nationalism
		eu5tovic3_land_for_sale = yes
	}

	immediate = {
		eu5tovic3_look_for_seller = yes
	}

	status_desc = {
		first_valid = {
			triggered_desc = {
				desc = je_eu5tovic3_louisiana_purchase_refused
				trigger = { has_variable = eu5tovic3_refused }
			}
			triggered_desc = {
				desc = je_eu5tovic3_louisiana_purchase_offer
				trigger = { has_variable = eu5tovic3_seller }
			}
			desc = je_eu5tovic3_louisiana_purchase_wait
		}
	}

	scripted_button = eu5tovic3_louisiana_button

	on_monthly_pulse = {
		effect = {
			eu5tovic3_look_for_seller = yes
		}
	}

	outcome = {
		header = je_standard_completion_header
		effect_header = je_standard_on_completion_header
		color = "gold_positive"
		conclusion_desc = je_standard_completion_conclusion_desc
		trigger = {
			custom_tooltip = {
				text = eu5tovic3_purchase_done_tt
				has_variable = eu5tovic3_purchase_done
			}
		}
		effect = {
			custom_tooltip = eu5tovic3_purchase_effect_tt
		}
	}

	# nobody from overseas is left there
	outcome = {
		flags = { hidden invalid_outcome }
		conclusion_desc = je_standard_failure_conclusion_desc
		trigger = {
			NOT = { eu5tovic3_land_for_sale = yes }
		}
	}

	timeout = 7300

	outcome = {
		header = JOURNAL_ENTRY_TIMEOUT
		effect_header = JOURNAL_ENTRY_ON_TIMEOUT
		flags = { timeout }
		conclusion_desc = JOURNAL_ENTRY_TIMEOUT_CONCLUSION_DESC
		effect = {
			custom_tooltip = eu5tovic3_purchase_timeout_tt
		}
	}

	weight = 200

	transferable = no

	can_revolution_inherit = yes

	should_be_pinned_by_default_uninvolved_or_context = yes
}
`
}

func destinyEvents(d *convert.Destiny) string {
	var sb strings.Builder
	sb.WriteString("namespace = eu5tovic3_destiny\n\n")
	for _, g := range destinyGoals(d) {
		video := "europenorthamerica_native_american"
		if g.key == "beyond" {
			video = "europenorthamerica_capitalists_meeting"
		}
		fmt.Fprintf(&sb, `# all of the land is theirs
eu5tovic3_destiny.%[1]d = {
	type = country_event
	placement = ROOT

	title = eu5tovic3_destiny.%[1]d.t
	desc = eu5tovic3_destiny.%[1]d.d
	flavor = eu5tovic3_destiny.%[1]d.f

	event_image = {
		video = "%[2]s"
	}

	on_created_soundeffect = "event:/SFX/UI/Alerts/event_appear"

	icon = "gfx/interface/icons/event_icons/event_map.dds"

	duration = 3

	trigger = {
	}

	option = {
		name = manifest_destiny.1.a
		default_option = yes
%[3]s	}
}

`, g.event, video, perState(g.states, "\t\ts:%[1]s = {\n\t\t\tif = {\n\t\t\t\tlimit = { NOT = { is_homeland = cu:"+d.People+" } }\n\t\t\t\tadd_homeland = cu:"+d.People+"\n\t\t\t}\n\t\t}\n"))
	}
	fmt.Fprintf(&sb, purchaseEvents, purchaseYears*12)
	return sb.String()
}

// purchaseEvents: the buyer makes an offer (3), the owner of the land decides
// (4), and the buyer hears about it (5 and 6). Whether a computer country sells
// depends on its debts, its wars, its friendship with the buyer, its rank and
// the number of people on the land.
const purchaseEvents = `# the buyer makes an offer
eu5tovic3_destiny.3 = {
	type = country_event
	placement = ROOT

	title = eu5tovic3_destiny.3.t
	desc = eu5tovic3_destiny.3.d
	flavor = eu5tovic3_destiny.3.f

	event_image = {
		video = "unspecific_signed_contract"
	}

	on_created_soundeffect = "event:/SFX/UI/Alerts/event_appear"

	icon = "gfx/interface/icons/event_icons/event_map.dds"

	duration = 3

	trigger = {
		has_variable = eu5tovic3_seller
	}

	immediate = {
		save_scope_as = eu5tovic3_buyer
		var:eu5tovic3_seller = {
			save_scope_as = eu5tovic3_seller
		}
	}

	option = {
		name = eu5tovic3_destiny.3.a
		custom_tooltip = eu5tovic3_destiny.3.tt
		scope:eu5tovic3_seller = {
			trigger_event = { id = eu5tovic3_destiny.4 popup = yes }
		}
		ai_chance = {
			base = 1
		}
	}

	option = {
		name = eu5tovic3_destiny.3.b
		default_option = yes
		ai_chance = {
			base = 0
		}
	}
}

# the owner of the land decides
eu5tovic3_destiny.4 = {
	type = country_event
	placement = ROOT

	title = eu5tovic3_destiny.4.t
	desc = eu5tovic3_destiny.4.d
	flavor = eu5tovic3_destiny.4.f

	event_image = {
		video = "unspecific_signed_contract"
	}

	on_created_soundeffect = "event:/SFX/UI/Alerts/event_appear"

	icon = "gfx/interface/icons/event_icons/event_trade.dds"

	duration = 3

	trigger = {
	}

	option = {
		name = eu5tovic3_destiny.4.a
		eu5tovic3_sell_louisiana = yes
		add_modifier = {
			name = eu5tovic3_land_sold
			months = %[1]d
			multiplier = scope:eu5tovic3_buyer.var:eu5tovic3_weekly
		}
		change_relations = {
			country = scope:eu5tovic3_buyer
			value = 10
		}
		scope:eu5tovic3_buyer = {
			add_modifier = {
				name = eu5tovic3_land_bought
				months = %[1]d
				multiplier = var:eu5tovic3_weekly
			}
			set_variable = eu5tovic3_purchase_done
			trigger_event = { id = eu5tovic3_destiny.5 popup = yes }
		}
		ai_chance = {
			base = 40
			modifier = {
				trigger = { scaled_debt > 0.25 }
				add = 30
			}
			modifier = {
				trigger = { is_at_war = yes }
				add = 30
			}
			modifier = {
				trigger = {
					scope:eu5tovic3_buyer = { relations:root >= relations_threshold:amicable }
				}
				add = 20
			}
		}
	}

	option = {
		name = eu5tovic3_destiny.4.b
		default_option = yes
		scope:eu5tovic3_buyer = {
			set_variable = { name = eu5tovic3_refused days = 1825 }
			trigger_event = { id = eu5tovic3_destiny.6 popup = yes }
		}
		ai_chance = {
			base = 40
			modifier = {
				trigger = { country_rank >= rank_value:great_power }
				add = 20
			}
			modifier = {
				trigger = { scope:eu5tovic3_buyer = { var:eu5tovic3_people_there > 1000000 } }
				add = 20
			}
		}
	}
}

# sold
eu5tovic3_destiny.5 = {
	type = country_event
	placement = ROOT

	title = eu5tovic3_destiny.5.t
	desc = eu5tovic3_destiny.5.d
	flavor = eu5tovic3_destiny.5.f

	event_image = {
		video = "unspecific_signed_contract"
	}

	on_created_soundeffect = "event:/SFX/UI/Alerts/event_appear"

	icon = "gfx/interface/icons/event_icons/event_newspaper.dds"

	duration = 3

	trigger = {
	}

	option = {
		name = alaska.2.a
		default_option = yes
		custom_tooltip = eu5tovic3_destiny.5.tt
	}
}

# not for sale
eu5tovic3_destiny.6 = {
	type = country_event
	placement = ROOT

	title = eu5tovic3_destiny.6.t
	desc = eu5tovic3_destiny.6.d
	flavor = eu5tovic3_destiny.6.f

	event_image = {
		video = "unspecific_signed_contract"
	}

	on_created_soundeffect = "event:/SFX/UI/Alerts/event_appear"

	icon = "gfx/interface/icons/event_icons/event_newspaper.dds"

	duration = 3

	trigger = {
	}

	option = {
		name = alaska.3.a
		eu5tovic3_claim_louisiana = yes
		change_relations = {
			country = scope:eu5tovic3_seller
			value = -20
		}
		ai_chance = {
			base = 1
		}
	}

	option = {
		name = alaska.3.b
		default_option = yes
		change_relations = {
			country = scope:eu5tovic3_seller
			value = -5
		}
		ai_chance = {
			base = 2
		}
	}
}
`

// destinyTexts are the texts of the new entries, events and modifiers.
func destinyTexts(d *convert.Destiny) string {
	var sb strings.Builder
	add := func(key, text string) { fmt.Fprintf(&sb, " %s:0 \"%s\"\n", key, text) }
	const (
		seller, buyer = "[SCOPE.sCountry('eu5tovic3_seller').GetName]", "[SCOPE.sCountry('eu5tovic3_buyer').GetName]"
		stored        = "[SCOPE.sCountry('eu5tovic3_buyer').MakeScope.Var('%s').GetValue|D]"
		ours          = "[JournalEntry.GetCountry.MakeScope.Var('%s').GetValue|D]"
		land          = "along the Mississippi and on the Great Plains"
		people        = "eu5tovic3_people_there"
		price         = "eu5tovic3_price"
	)
	frontier, plains, beyond := "The Great Plains", "the Great Plains", "To the Pacific"
	why := "The sun goes down behind the mountains, and behind the mountains lies the ocean. All the land up to its shores has to be ours or our subjects', every part of it. We have a claim on it."
	won := []string{"The Shores of the Pacific", "[ROOT.GetCountry.GetName] now reaches the Pacific. On this side of the ocean, no land is left that we once only dreamed of."}
	switch d.From {
	case "west":
		if !d.Plains() {
			frontier, plains = "The West", "the West"
		}
		beyond = "The Mississippi"
		why = "In the east flows the greatest river of the continent. Whoever holds its banks holds the gate to the ocean on the other side. Every part of these states has to be ours or our subjects'. We have a claim on them."
		won = []string{"The Banks of the Mississippi", "The greatest river of the continent now flows through [ROOT.GetCountry.GetName], from the lakes in the north to the gulf in the south."}
	case "canada":
		frontier, plains = "The Prairies", "the prairies"
	}
	add("eu5tovic3_all_ours_tt", "All of [THIS.GetStateRegion.GetName] belongs to us or our [Concept('concept_subject','$concept_subjects|q$')]")
	add("je_eu5tovic3_destiny_frontier", "$manifest_destiny$: "+frontier)
	add("je_eu5tovic3_destiny_frontier_reason", "We intend to make "+plains+" a home for our people. Every part of these states has to be ours or our subjects'. We have a claim on them.")
	add("je_eu5tovic3_destiny_beyond", "$manifest_destiny$: "+beyond)
	add("je_eu5tovic3_destiny_beyond_reason", why)
	add("eu5tovic3_destiny.1.t", "The Frontier Is Ours")
	add("eu5tovic3_destiny.1.d", "There is no frontier anymore. [ROOT.GetCountry.GetName] holds "+plains+" from end to end, and our people have come to stay.")
	add("eu5tovic3_destiny.1.f", "\"My father walked for forty days and saw no end to the grass. I count forty roofs from my own door.\"")
	add("eu5tovic3_destiny.2.t", won[0])
	add("eu5tovic3_destiny.2.d", won[1])
	add("eu5tovic3_destiny.2.f", "\"They asked me where our country ends. I said: where the land does.\"")

	add("je_eu5tovic3_louisiana_purchase", "The Louisiana Purchase")
	add("je_eu5tovic3_louisiana_purchase_reason", "Powers from overseas hold land "+land+". An empire that needs money, or that can't defend what it has on this side of the ocean, may be willing to sell. The price is £1 for everyone who lives there, paid over five years.")
	add("je_eu5tovic3_louisiana_purchase_offer", "[JournalEntry.GetCountry.MakeScope.Var('eu5tovic3_seller').GetCountry.GetName] would listen to an offer. Its land there has "+fmt.Sprintf(ours, people)+" people, so the price is @money!"+fmt.Sprintf(ours, price)+".")
	add("je_eu5tovic3_louisiana_purchase_wait", "No power with land there would listen to us now. It can't be at war with us or have bad [concept_relations] with us, and the payments may take a fifth of our income at most.")
	add("je_eu5tovic3_louisiana_purchase_refused", "Our last offer was turned down. It takes five years before anyone will listen to a new one.")
	add("eu5tovic3_land_for_sale_tt", "A power from overseas or one of its [Concept('concept_subject','$concept_subjects|q$')] holds land "+land)
	add("eu5tovic3_purchase_done_tt", "We bought land "+land)
	add("eu5tovic3_purchase_effect_tt", "The land is part of our country.")
	add("eu5tovic3_purchase_timeout_tt", "Nobody wants to sell land there anymore.")
	add("eu5tovic3_louisiana_button", "Make an Offer for Louisiana")
	add("eu5tovic3_louisiana_button_desc", "We offer money for the land "+land+" that belongs to a power from overseas. Its owner can refuse.")
	add("eu5tovic3_has_seller_tt", "A power with land there would listen to our offer")
	add("eu5tovic3_not_refused_tt", "Nobody turned down our offer in the last five years")
	add("eu5tovic3_land_bought", "The Louisiana Purchase")
	add("eu5tovic3_land_sold", "Sale of Louisiana")

	add("eu5tovic3_destiny.3.t", "An Offer for Louisiana")
	add("eu5tovic3_destiny.3.d", seller+" holds land "+land+", a whole ocean away from its own shores. "+fmt.Sprintf(stored, people)+" people live there. If we offer enough, it may be willing to part with it.")
	add("eu5tovic3_destiny.3.f", "\"One signature, and all that land is ours. No general ever offered us that.\"")
	add("eu5tovic3_destiny.3.a", "Make the necessary arrangements.")
	add("eu5tovic3_destiny.3.b", "We can't afford such an expense right now.")
	add("eu5tovic3_destiny.3.tt", "We offer "+seller+" @money!"+fmt.Sprintf(stored, price)+", paid over five years.")
	add("eu5tovic3_destiny.4.t", "An Offer for Louisiana")
	add("eu5tovic3_destiny.4.d", buyer+" wants to buy our land "+land+", and that of our subjects. It offers @money!"+fmt.Sprintf(stored, price)+", paid over five years. "+fmt.Sprintf(stored, people)+" people live there.")
	add("eu5tovic3_destiny.4.f", "\"We send that land soldiers, and it sends us letters asking for more. For once somebody offers us money for it.\"")
	add("eu5tovic3_destiny.4.a", "It is far away and hard to defend. Let them have it.")
	add("eu5tovic3_destiny.4.b", "This land is not for sale.")
	add("eu5tovic3_destiny.5.t", "The Louisiana Purchase")
	add("eu5tovic3_destiny.5.d", seller+" has sold us its land "+land+". Not a shot was fired for it.")
	add("eu5tovic3_destiny.5.f", "\"The people went to bed in one country and woke up in another. By noon they asked where to pay their taxes.\"")
	add("eu5tovic3_destiny.5.tt", "The land is ours. We pay "+seller+" @money!"+fmt.Sprintf(stored, "eu5tovic3_weekly")+" a week for five years.")
	add("eu5tovic3_destiny.6.t", "Not for Sale")
	add("eu5tovic3_destiny.6.d", seller+" has turned down our offer for its land "+land+".")
	add("eu5tovic3_destiny.6.f", "\"They heard us out, poured us a glass, and showed us the door.\"")
	return sb.String()
}
