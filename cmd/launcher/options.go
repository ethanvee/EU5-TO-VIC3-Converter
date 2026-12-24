package main

import (
	"slices"
	"strings"
)

// The options of the launcher, one entry per setting: the window
// (native_windows.go), the web page (ui.html) and the settings that are read
// and stored (backend.go) all follow this list. A new option only needs an
// entry here, and its explanation in dist/configuration.txt.

// choice is a value of an option: what configuration.txt gets, what the list shows.
type choice struct {
	Value string `json:"value"`
	Text  string `json:"text"`
}

// need is a choice of another option.
type need struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// option is one setting. Three have no list of choices but a box of their own:
// the CK3 save (keyCK3Save), the small countries and the native nations.
type option struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Default string   `json:"default"`
	Choices []choice `json:"choices"`
	// Needs: the option is greyed out, because it does nothing, unless another
	// option has this value.
	Needs *need `json:"needs"`
}

type optionColumn struct {
	Title   string    `json:"title"`
	Options []*option `json:"options"`
}

const (
	keyCK3Save        = "CK3SaveGame"
	keySmallCountries = "MinCountryProvinces"
	keyMergeNatives   = "MergeNativeNations"
)

// optionHint explains the two options that have no list to explain them.
const optionHint = "Small countries: a country with fewer Victoria 3 provinces than this (a state has about 60) joins its overlord or biggest neighbour. " +
	"Merge native nations: neighbouring uncolonised states with the same culture form one nation."

var optionColumns = []optionColumn{
	{"People and culture", []*option{
		{Key: "PopulationMode", Label: "Population", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — your EU5 numbers 1 to 1 (default)"},
			{"blend", "blend — between vanilla 1836 and your EU5 numbers"},
			{"vanilla", "vanilla — vanilla 1836 totals, EU5 culture and religion mix"},
		}},
		{Key: "Cultures", Label: "Cultures", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — every EU5 culture its own Victoria 3 culture (default)"},
			{"vanilla", "vanilla — matched to the closest Victoria 3 culture"},
		}},
		{Key: "CK3Cultures", Label: "CK3 cultures", Default: "closest", Choices: []choice{
			{"closest", "closest — cultures from a CK3 campaign take after the Victoria 3 culture closest to them (default)"},
			{"language", "language — they go by their rough EU5 language, so Anglo-Saxons are Dutch (V1.24)"},
		}},
		{Key: "AcceptedCultures", Label: "Accepted cultures", Default: "all", Choices: []choice{
			{"all", "all — every EU5 accepted culture is primary; tolerated get some acceptance (default)"},
			{"primary", "primary — up to three accepted cultures are primary (V1.24)"},
			{"share", "share — primary only with 15% of the population"},
			{"modifier", "modifier — accepted cultures get acceptance instead"},
		}},
		{Key: "Homelands", Label: "Homelands", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — where the culture lived in EU5; fewer malaria deaths (default)"},
			{"share", "share — vanilla homelands and 25% of a state (V1.24)"},
		}},
		{Key: "CultureGoods", Label: "Culture obsessions", Default: "new", Choices: []choice{
			{"off", "off — obsessions of the Victoria 3 culture (V1.24)"},
			{"new", "new — plus goods the EU5 culture demands a lot (default)"},
		}},
		{Key: "ColonyConversion", Label: "Colonies", Default: "fading", Choices: []choice{
			{"off", "off — no boost (V1.24)"},
			{"fading", "fading — recent EU5 colonies take on their rulers' culture and religion faster for 20 years (default)"},
		}},
		{Key: "LiteracyEffects", Label: "Literacy effects", Default: "adapted", Choices: []choice{
			{"adapted", "adapted — unrest from high EU5 literacy starts as in a normal game and grows over the years (default)"},
			{"vanilla", "vanilla — the normal rules; most people can read, so they want change from the first day (V1.24)"},
		}},
		{Key: "TabooSource", Label: "Religious taboos", Default: "group", Choices: []choice{
			{"group", "group — taboos of the Victoria 3 religion group (default)"},
			{"eu5", "eu5 — from the EU5 religion and its goods rules"},
			{"ck3", "ck3 — from the faith tenets in a CK3 save"},
		}},
		{Key: keyCK3Save, Label: "CK3 save", Needs: &need{"TabooSource", "ck3"}},
		{Key: "UnclothedPortraits", Label: "Unclothed", Default: "on", Choices: []choice{
			{"on", "on — followers of unclothed EU5 religions (the Adamites) go unclothed (default)"},
			{"off", "off — everyone dressed, as in Victoria 3"},
		}},
		{Key: "CityNames", Label: "City names", Default: "owner", Choices: []choice{
			{"owner", "eu5 — EU5 names, in the owner's language (default)"},
			{"location", "eu5 local — EU5 names, in the local language"},
			{"vanilla", "vanilla — the Victoria 3 city names"},
		}},
		{Key: "Flags", Label: "Flags", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — the flag each nation has in EU5 (default)"},
			{"plain", "plain — a simple flag in the nation's map colours"},
		}},
	}},
	{"Economy, technology and power", []*option{
		{Key: "Economy", Label: "Economy", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — buildings from the EU5 buildings and RGOs (default)"},
			{"vanilla", "vanilla — the Victoria 3 1836 buildings"},
		}},
		{Key: "EconomySize", Label: "Economy size", Default: "1", Needs: &need{"Economy", "eu5"}, Choices: []choice{
			{"0.75", "x0.75"},
			{"1", "x1 — the size worked out from your EU5 save (default)"},
			{"1.25", "x1.25"},
			{"1.5", "x1.5"},
			{"2", "x2"},
		}},
		{Key: "WealthBase", Label: "Wealth", Default: "economic", Needs: &need{"Economy", "eu5"}, Choices: []choice{
			{"economic", "economic — the EU5 economic base, without control (default)"},
			{"tax", "tax — the EU5 tax base, lowered by control (V1.24)"},
		}},
		{Key: "IndustryWeight", Label: "Industry", Default: "tier", Needs: &need{"Economy", "eu5"}, Choices: []choice{
			{"tier", "tier — by how advanced EU5 production was: mills, manufactories, workshops (default)"},
			{"level", "level — every EU5 building by its level (V1.24)"},
		}},
		{Key: "ProductionMethods", Label: "Production methods", Default: "vanilla", Choices: []choice{
			{"vanilla", "vanilla — buildings start on better methods as often as in 1836 (default)"},
			{"first", "first — every building starts on its simplest methods (V1.24)"},
		}},
		{Key: "Universities", Label: "Universities", Default: "countries", Needs: &need{"Economy", "eu5"}, Choices: []choice{
			{"countries", "countries — by each country's EU5 universities, with the tech for them (default)"},
			{"states", "states — shared between all states, so scattered ones are lost (V1.24)"},
		}},
		{Key: "TradeCenters", Label: "Trade centers", Default: "eu5", Needs: &need{"Economy", "eu5"}, Choices: []choice{
			{"eu5", "eu5 — by each country's foreign trade and wealth in EU5 (default)"},
			{"vanilla", "vanilla — in the states that had them in 1836 (V1.24)"},
		}},
		{Key: "StartingTrade", Label: "Starting trade", Default: "needs", Choices: []choice{
			{"needs", "needs — imports of what industries lack; landlocked traders use a neighbour's ports (default)"},
			{"off", "off — trade centers start empty; landlocked countries can't trade (V1.24)"},
		}},
		{Key: "Canals", Label: "Canals", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — a Suez or Panama Canal dug in EU5 is there from the start (default)"},
			{"vanilla", "vanilla — neither is there at the start, as in 1836 (V1.24)"},
		}},
		{Key: "Taxation", Label: "Taxation", Default: "eu5", Choices: []choice{
			{"off", "off — tax law from EU5 laws and government (V1.24)"},
			{"eu5", "eu5 — tax law from who paid EU5's taxes, tax level from how much they paid (default)"},
		}},
		{Key: "Bureaucracy", Label: "Bureaucracy", Default: "enough", Choices: []choice{
			{"enough", "enough — administrations for the bureaucracy a country uses, with the paper and wood they need (default)"},
			{"control", "control — administrations from EU5 control only; big countries can start without taxes (V1.24)"},
		}},
		{Key: "StartingTech", Label: "Starting tech", Default: "vanilla", Choices: []choice{
			{"off", "off — technologies from EU5 advances only (V1.24)"},
			{"vanilla", "vanilla — also the basic technologies vanilla starts almost every country with (default)"},
		}},
		{Key: "TechRanking", Label: "Technology ranking", Default: "size", Choices: []choice{
			{"size", "size — big countries compared with big ones, small ones with small ones (default)"},
			{"world", "world — every country compared with all others (V1.24)"},
		}},
		{Key: "ArmySize", Label: "Army size", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — men, EU5 expected army size or manpower; levies become conscripts (default)"},
			{"regiments", "regiments — every EU5 regiment counts once (V1.24)"},
		}},
		{Key: "Sailors", Label: "Sailors", Default: "fleets", Choices: []choice{
			{"fleets", "fleets — naval bases for the crews each fleet needs (default)"},
			{"vanilla", "vanilla — naval bases where they stood in 1836; many fleets lack crews (V1.24)"},
		}},
		{Key: "RankThresholds", Label: "Great power bar", Default: "scaled", Choices: []choice{
			{"vanilla", "vanilla — the Victoria 3 rule (V1.24)"},
			{"scaled", "scaled — bar raised to the 1836 level, so fewer great powers (default)"},
		}},
		{Key: "GreatPowerLegacy", Label: "Great power legacy", Default: "8", Choices: []choice{
			{"0", "off (V1.24)"},
			{"4", "top 4 EU5 great powers"},
			{"8", "top 8, as many as Victoria 3 has in 1836 (default)"},
			{"12", "top 12"},
		}},
	}},
	{"Countries and laws", []*option{
		{Key: "SocietalValues", Label: "Societal values", Default: "weighted", Choices: []choice{
			{"off", "off — EU5 societal values mostly unread (V1.24)"},
			{"weighted", "weighted — EU5 values vote by strength on most laws: farming, trade, economy, migration, power, army, colonies (default)"},
		}},
		{Key: "SlaveryLaw", Label: "Slavery", Default: "slaves", Needs: &need{"SocietalValues", "weighted"}, Choices: []choice{
			{"slaves", "slaves — banned in countries where nobody is a slave in EU5 (default)"},
			{"legacy", "legacy — those countries get legacy slavery"},
		}},
		{Key: "SlavePops", Label: "Slaves", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — EU5's slaves stay slaves where the law allows slavery (default)"},
			{"free", "free — they become free people"},
		}},
		{Key: "WorkerLaws", Label: "Worker laws", Default: "eu5", Needs: &need{"SocietalValues", "weighted"}, Choices: []choice{
			{"eu5", "eu5 — guilds, but combination acts with interventionism or where EU5 outlaws unions (default)"},
			{"unions", "unions — combination acts only where EU5 outlaws unions"},
			{"votes", "votes — combination acts also from EU5's free trade and land ownership laws"},
		}},
		{Key: "Bureaucrats", Label: "Bureaucrats", Default: "eu5", Needs: &need{"SocietalValues", "weighted"}, Choices: []choice{
			{"eu5", "eu5 — appointed or hereditary by EU5's exam and cabinet laws, else by the nobles' power (default)"},
			{"votes", "votes — always by the votes and the nobles' power"},
		}},
		{Key: "Elections", Label: "Elections", Default: "eu5", Needs: &need{"SocietalValues", "weighted"}, Choices: []choice{
			{"eu5", "eu5 — who elects a ruler in EU5 votes; kingdoms stay kingdoms, liberal ones get freer laws (default)"},
			{"votes", "votes — a liberal leaning alone turns a kingdom into a parliamentary republic (V1.24)"},
		}},
		{Key: "RulingGroups", Label: "Ruling groups", Default: "estates", Choices: []choice{
			{"off", "off — Victoria 3 forms the first government"},
			{"estates", "estates — the strongest EU5 estates rule: nobles as landowners, clergy as devout and so on (default)"},
		}},
		{Key: "StrongCrown", Label: "Strong crown", Default: "on", Choices: []choice{
			{"off", "off — no strong crown modifier"},
			{"on", "on — absolute rule or 65%+ crown power in EU5: weaker armed forces, easier reforms for 20 years (default)"},
		}},
		{Key: "FormableCountries", Label: "Nations to form", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — cultures from EU5 count, so Bavarians and Saxons can form Germany (default)"},
			{"vanilla", "vanilla — only for Victoria 3's own cultures (V1.24)"},
		}},
		{Key: "Unions", Label: "Unions", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — countries with one king become personal unions, leagues and guarantees treaties (default)"},
			{"off", "off — nothing holds them together (V1.24)"},
		}},
		{Key: "Relations", Label: "Relations", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — from EU5's opinions, marriages, rivalries and wars (default)"},
			{"allies", "allies — allies like each other, all others are neutral (V1.24)"},
		}},
		{Key: "Truces", Label: "Truces", Default: "eu5", Choices: []choice{
			{"eu5", "eu5 — countries that made peace not long ago start with a truce, up to five years (default)"},
			{"off", "off — nobody starts with a truce (V1.24)"},
		}},
		{Key: "HolyRomanEmpire", Label: "Holy Roman Empire", Default: "power_bloc", Choices: []choice{
			{"power_bloc", "power bloc — the emperor leads a power bloc of all princes; loose ties break in the first years (default)"},
			{"off", "off — the princes start without ties to each other (V1.24)"},
		}},
		{Key: "HistoricalEvents", Label: "Historical events", Default: "adapted", Choices: []choice{
			{"adapted", "adapted — unifications, civil war, Opium Wars and more for EU5's countries (default)"},
			{"vanilla", "vanilla — only for Victoria 3's own countries and cultures (V1.24)"},
		}},
		{Key: "UnownedLand", Label: "Tribal land", Default: "natives", Choices: []choice{
			{"natives", "natives — tribal nations unless a country holds half the state (default)"},
			{"neighbours", "neighbours — the nearest country with land in the same state"},
		}},
		{Key: "TrainedAI", Label: "AI", Default: "off", Choices: []choice{
			{"auto", "trained — the trained economic AI, if its file is found"},
			{"off", "vanilla — the normal Victoria 3 AI (default)"},
		}},
		{Key: keySmallCountries, Label: "Small countries", Default: "0"},
		{Key: keyMergeNatives, Label: "Merge native nations (off by default)", Default: "no"},
	}},
}

// allOptions are the options of all columns, in order.
func allOptions() []*option {
	var out []*option
	for _, c := range optionColumns {
		out = append(out, c.Options...)
	}
	return out
}

// texts are the choices as the list shows them.
func (o *option) texts() []string {
	var out []string
	for _, c := range o.Choices {
		out = append(out, c.Text)
	}
	return out
}

// find is the place of a value in the choices, -1 when it isn't there.
func (o *option) find(value string) int {
	return slices.IndexFunc(o.Choices, func(c choice) bool { return strings.EqualFold(c.Value, value) })
}

// withValue adds a value that somebody typed into configuration.txt (the top 6
// great powers, a folder with a trained AI) to the choices, so that the
// launcher shows and keeps it.
func (o *option) withValue(value string) {
	if len(o.Choices) > 0 && value != "" && o.find(value) < 0 {
		o.Choices = append(o.Choices, choice{value, value + " (from configuration.txt)"})
	}
}

// useful tells whether the option does something, given the values of the others.
func (o *option) useful(value func(key string) string) bool {
	return o.Needs == nil || strings.EqualFold(value(o.Needs.Key), o.Needs.Value)
}

// folderKeys are the settings of the launcher outside the options.
var folderKeys = []string{"SaveGame", "OutputName", "EU5Directory", "Vic3Directory", "EU5SaveDirectory",
	"V3ModDirectory", "InstallMod", "EnableModInVic3", "EU5ModDirectory"}

// settingKeys are the configuration.txt keys the launcher edits.
var settingKeys = func() []string {
	keys := slices.Clone(folderKeys)
	for _, o := range allOptions() {
		keys = append(keys, o.Key)
	}
	return keys
}()

// defaults are the values the launcher shows for settings that are not set.
var defaults = func() map[string]string {
	d := map[string]string{"InstallMod": "yes", "EnableModInVic3": "yes"}
	for _, o := range allOptions() {
		if o.Default != "" {
			d[o.Key] = o.Default
		}
	}
	return d
}()
