package convert

import (
	"path/filepath"
	"strings"

	"eu5tovic3/mapping"
)

// Cultures from a CK3 campaign.
//
// The CK3 to EU5 converter gives every culture it makes an EU5 language, but a
// rough one: all Italian cultures speak Sicilian, all peoples of the Malay
// islands Achenese, Anglo-Saxons Frisian and the Türkish of one campaign
// Persian. The culture table goes by language, so they became South Italians,
// Sumatrans, Dutch and Persians: 59 million Türkish had Persian names and faces,
// and England could not form Great Britain.
//
// With CK3Cultures = closest (the default) the vanilla culture these are closest to is
//  1. the one data/ck3_cultures.txt names,
//  2. the one with the same display name (Türkish -> turkish),
//  3. else, of the cultures with the heritage the table finds, the one that
//     lives where they live (cisalpine: Lombardy -> north_italian).
//
// CK3Cultures = language goes by the language alone (V1.24).

// For step 3, kinShare of a culture's people must live among a vanilla culture
// (weighted by its share of each state), and kinClear times as many as among
// the culture the table found.
const (
	kinShare = 0.05
	kinClear = 2.0
)

// ck3Culture corrects the vanilla culture found by the culture table for a
// culture the CK3 to EU5 converter made. It also says how it was found.
func (c *converter) ck3Culture(id int, found, how string) (string, string) {
	name := c.cultName(id)
	d := c.opt.Defs.Cultures[name]
	if d == nil || !d.FromCK3 || c.opt.CK3Cultures == "language" {
		return found, how
	}
	if c.ck3Cultures == nil {
		c.ck3Cultures, _ = mapping.LoadKV(filepath.Join(c.opt.DataDir, "ck3_cultures.txt"))
		if c.ck3Cultures == nil {
			c.ck3Cultures = map[string]string{}
		}
	}
	if v := c.ck3Cultures[name]; v != "" && c.g.CultureNodes[v] != nil {
		return v, "ck3_cultures"
	}
	if v := strings.ReplaceAll(foldLetters(strings.ToLower(c.w.Names[name])), " ", "_"); c.g.CultureNodes[v] != nil {
		return v, "same display name"
	}
	if v := c.kinWhereTheyLive(id, found); v != found {
		return v, "heritage and geography"
	}
	return found, how
}

// kinWhereTheyLive is the vanilla culture of the same heritage as v that lives
// where most people of an EU5 culture live, or v itself.
func (c *converter) kinWhereTheyLive(id int, v string) string {
	heritage := c.g.CultureHeritage[v]
	if heritage == "" {
		return v
	}
	score := c.geoScore[id]
	best, most := v, kinClear*score[v]
	for _, cu := range sortedKeys(score) {
		if c.g.CultureHeritage[cu] == heritage && score[cu] > most {
			best, most = cu, score[cu]
		}
	}
	people := 0.0
	for _, n := range c.cultRelPeople[id] {
		people += n
	}
	if most < kinShare*people {
		return v
	}
	return best
}

var letterFold = strings.NewReplacer("à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a", "ă", "a", "ą", "a", "æ", "ae", "ç", "c", "ć", "c", "č", "c",
	"ď", "d", "đ", "d", "ð", "d", "è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e", "ę", "e", "ě", "e", "ğ", "g", "ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i", "ı", "i", "i̇", "i",
	"ł", "l", "ñ", "n", "ń", "n", "ň", "n", "ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ø", "o", "ō", "o", "ő", "o", "œ", "oe", "ř", "r", "ś", "s", "ş", "s", "š", "s", "ß", "ss",
	"ť", "t", "þ", "th", "ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u", "ů", "u", "ű", "u", "ý", "y", "ÿ", "y", "ź", "z", "ż", "z", "ž", "z")

// foldLetters writes lower-case letters with accents without them.
func foldLetters(s string) string { return letterFold.Replace(s) }
