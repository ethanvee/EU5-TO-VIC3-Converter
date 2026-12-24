package output

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"eu5tovic3/convert"
	"eu5tovic3/pdx"
)

// Victoria 3's historical events in the converted world (HistoricalEvents =
// adapted; see convert/historical.go for who takes which part).
//
// The changes are made in copies of the installed game's own files, so the mod
// follows the game's version. Everything a chain doesn't need stays as it is. A
// chain whose files don't look as expected (another game version) is left out as
// a whole, with a line in the log.

// eventFiles holds the text of the game files a chain changes.
type eventFiles struct {
	gameDir string
	modDir  string            // the mod, when its own copies of the files come first ("" = none yet)
	text    map[string]string // changed files, by path under the game folder
	crlf    map[string]bool
	err     error
}

func changedFiles(gameDir, modDir string) *eventFiles {
	return &eventFiles{gameDir: gameDir, modDir: modDir, text: map[string]string{}, crlf: map[string]bool{}}
}

func (e *eventFiles) get(rel string) string {
	if t, ok := e.text[rel]; ok {
		return t
	}
	b, err := []byte(nil), os.ErrNotExist
	if e.modDir != "" {
		b, err = os.ReadFile(filepath.Join(e.modDir, filepath.FromSlash(rel)))
	}
	if err != nil {
		b, err = os.ReadFile(filepath.Join(e.gameDir, filepath.FromSlash(rel)))
	}
	if err != nil {
		e.fail("%s can't be read", rel)
		return ""
	}
	s := strings.TrimPrefix(string(b), bom)
	if strings.Contains(s, "\r\n") {
		e.crlf[rel] = true
		s = strings.ReplaceAll(s, "\r\n", "\n")
	}
	return s
}

func (e *eventFiles) set(rel, text string) { e.text[rel] = text }

func (e *eventFiles) fail(format string, a ...any) {
	if e.err == nil {
		e.err = fmt.Errorf(format, a...)
	}
}

// replace changes a passage that must be in the file exactly n times. Spaces,
// tabs and line ends count as one space in old, so that the passage can be
// written on one line here.
func (e *eventFiles) replace(rel string, n int, old, new string) {
	re := looseRe(old)
	t := e.get(rel)
	if got := len(re.FindAllStringIndex(t, -1)); got != n {
		e.fail("%s: %q is there %d times, not %d", rel, old, got, n)
		return
	}
	e.set(rel, re.ReplaceAllLiteralString(t, new))
}

// either lets a condition that is in the file exactly n times be met in another
// way as well.
func (e *eventFiles) either(rel string, n int, cond, other string) {
	t := e.get(rel)
	at := looseRe(cond).FindAllStringIndex(t, -1)
	if len(at) != n {
		e.fail("%s: %q is there %d times, not %d", rel, cond, len(at), n)
		return
	}
	var sb strings.Builder
	from := 0
	for _, m := range at {
		line := t[strings.LastIndexByte(t[:m[0]], '\n')+1 : m[0]]
		in := "\n" + line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		sb.WriteString(t[from:m[0]] + "OR = {" + in + "\t" + cond + in + "\t" + other + in + "}")
		from = m[1]
	}
	e.set(rel, sb.String()+t[from:])
}

func looseRe(s string) *regexp.Regexp {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	return regexp.MustCompile(strings.Join(words, `\s+`))
}

// changed lists the files with changes, in order.
func (e *eventFiles) changed() []string { return keys(e.text) }

// try makes changes that belong together, or none of them when a file isn't as
// expected.
func (e *eventFiles) try(change func(e *eventFiles)) error {
	n := &eventFiles{gameDir: e.gameDir, modDir: e.modDir, text: maps.Clone(e.text), crlf: e.crlf}
	change(n)
	for _, f := range n.changed() {
		if n.err == nil && !balanced(n.text[f]) {
			n.fail("%s: the braces don't match", f)
		}
	}
	if n.err == nil {
		e.text = n.text
	}
	return n.err
}

// writeChanged writes the changed files into the mod.
func (wr *writer) writeChanged(e *eventFiles) error {
	for _, rel := range e.changed() {
		t := e.text[rel]
		if e.crlf[rel] {
			t = strings.ReplaceAll(t, "\n", "\r\n")
		}
		if err := wr.write(rel, bom+t); err != nil {
			return err
		}
	}
	return nil
}

var (
	primaryRe = regexp.MustCompile(`country_has_primary_culture\s*=\s*cu:(\w+)`)
	fervorRe  = regexp.MustCompile(`cu:(\w+)\.culture_current_fervor(\s*)(>=|>)(\s*)([\d.]+)`)
	addFervor = regexp.MustCompile(`add\s*=\s*cu:(\w+)\.culture_current_fervor`)
	effectRe  = regexp.MustCompile(`\b(add_radicals|add_loyalists)\s*=\s*\{`)
	cultureEq = regexp.MustCompile(`\bculture\s*=\s*cu:(\w+)`)
)

// widen makes the converted cultures count as the vanilla culture they are
// closest to in a game file: where it asks for a primary culture, how fervent a
// culture is, and whose people become radicals or loyalists. Every condition
// stays on its line, so the comments behind it still end there.
func widen(text string, cultures []string, kin map[string][]string) string {
	in := map[string]bool{}
	for _, cu := range cultures {
		in[cu] = len(kin[cu]) > 0
	}
	each := func(cu, format string, a ...any) string {
		var sb strings.Builder
		for _, k := range append([]string{cu}, kin[cu]...) {
			sb.WriteString(" " + fmt.Sprintf(format, append([]any{k}, a...)...))
		}
		return sb.String()
	}
	text = primaryRe.ReplaceAllStringFunc(text, func(s string) string {
		cu := primaryRe.FindStringSubmatch(s)[1]
		if !in[cu] {
			return s
		}
		return "OR = {" + each(cu, "country_has_primary_culture = cu:%s") + " }"
	})
	text = fervorRe.ReplaceAllStringFunc(text, func(s string) string {
		m := fervorRe.FindStringSubmatch(s)
		if !in[m[1]] {
			return s
		}
		return "OR = {" + each(m[1], "cu:%s.culture_current_fervor %s %s", m[3], m[5]) + " }"
	})
	// in a sum: the most fervent of them
	text = addFervor.ReplaceAllStringFunc(text, func(s string) string {
		cu := addFervor.FindStringSubmatch(s)[1]
		if !in[cu] {
			return s
		}
		return "add = { value = 0" + each(cu, "min = cu:%s.culture_current_fervor") + " }"
	})
	return repeatEffects(text, in, kin)
}

// repeatEffects adds the effects on the people of a vanilla culture once more
// for each converted culture that counts as it.
func repeatEffects(text string, in map[string]bool, kin map[string][]string) string {
	var sb strings.Builder
	for {
		m := effectRe.FindStringIndex(text)
		if m == nil {
			break
		}
		end := matchBrace(text, m[1]-1)
		if end < 0 {
			break
		}
		one := text[m[0] : end+1]
		sb.WriteString(text[:end+1])
		if cu := cultureEq.FindStringSubmatch(one); cu != nil && in[cu[1]] {
			for _, k := range kin[cu[1]] {
				sb.WriteString(" " + cultureEq.ReplaceAllString(one, "culture = cu:"+k))
			}
		}
		text = text[end+1:]
	}
	sb.WriteString(text)
	return sb.String()
}

// entry finds one entry of a file: t[from:to], empty when it isn't there.
func (e *eventFiles) entry(rel, key string) (t string, from, to int) {
	t = e.get(rel)
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `\s*=\s*\{`).FindStringIndex(t)
	if m == nil {
		e.fail("%s: %s is not there", rel, key)
		return t, 0, 0
	}
	end := matchBrace(t, m[1]-1)
	if end < 0 {
		e.fail("%s: %s has no end", rel, key)
		return t, 0, 0
	}
	return t, m[0], end + 1
}

// within changes one entry of a file.
func (e *eventFiles) within(rel, key string, change func(string) string) {
	if t, from, to := e.entry(rel, key); to > 0 {
		e.set(rel, t[:from]+change(t[from:to])+t[to:])
	}
}

// number reads a number in one entry of a file.
func (e *eventFiles) number(rel, key, name string) float64 {
	t, from, to := e.entry(rel, key)
	m := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(name) + `[ \t]*=[ \t]*(-?[\d.]+)`).FindStringSubmatch(t[from:to])
	if m == nil {
		e.fail("%s: %s has no %s", rel, key, name)
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		e.fail("%s: %s = %s is not a number", rel, name, m[1])
	}
	return v
}

// orCultures turns "cu:X ?= { ... }" conditions into one that a converted
// culture can meet as well; each must be there n times.
func (e *eventFiles) orCultures(rel, cu string, n int, kin map[string][]string) {
	if len(kin[cu]) == 0 {
		return
	}
	re := regexp.MustCompile(`cu:` + cu + `\s*\?=\s*\{`)
	t, found := e.get(rel), 0
	var sb strings.Builder
	for {
		m := re.FindStringIndex(t)
		if m == nil {
			break
		}
		end := matchBrace(t, m[1]-1)
		if end < 0 {
			break
		}
		found++
		body := t[m[1]-1 : end+1]
		sb.WriteString(t[:m[0]] + "OR = {")
		for _, k := range append([]string{cu}, kin[cu]...) {
			sb.WriteString(" cu:" + k + " ?= " + body)
		}
		sb.WriteString(" }")
		t = t[end+1:]
	}
	if found != n {
		e.fail("%s: cu:%s ?= { ... } is there %d times, not %d", rel, cu, found, n)
		return
	}
	e.set(rel, sb.String()+t)
}

// historicalEvents writes the adapted files. It runs before the rest of the mod
// is written, which leaves out what a chain needs when its files don't fit.
func (wr *writer) historicalEvents() error {
	ev := wr.w.Events
	if ev == nil || wr.w.Game == nil || wr.w.Game.Dir == "" {
		return nil
	}
	all := changedFiles(wr.w.Game.Dir, "")
	chain := func(what string, change func(e *eventFiles)) bool {
		if err := all.try(change); err != nil {
			wr.logf("Historical events: %s is left as in the normal game, because its files are not as expected (%v). Another version of Victoria 3?", what, err)
			return false
		}
		return true
	}
	var globals []string
	var able []*convert.Unification
	for _, u := range ev.Unifications {
		if !chain("the unification of "+u.Name, func(e *eventFiles) { e.unification(u, ev.Kin) }) {
			continue
		}
		able = append(able, u)
		if u.Tag == "GER" && !u.DanishSchleswig {
			globals = append(globals, "schleswig_holstein_question_solved")
		}
	}
	ev.Unifications = able
	if w := ev.CivilWar; w != nil && !chain("the American Civil War", func(e *eventFiles) { e.civilWar(w) }) {
		ev.CivilWar = nil
	}
	if o := ev.OpiumWars; o != nil && !chain("the Opium Wars", func(e *eventFiles) { e.opiumWars(o) }) {
		ev.OpiumWars = nil
	}
	if h := ev.Heaven; h != nil && !chain("the Heavenly Kingdom", func(e *eventFiles) { e.heavenlyKingdom(h) }) {
		ev.Heaven = nil
	}
	if ev.Native != nil && !chain("Turtle Island", func(e *eventFiles) { e.turtleIsland() }) {
		ev.Native = nil
	}
	if d := ev.Destiny; d != nil {
		if !chain("Manifest Destiny", func(e *eventFiles) { e.manifestDestiny(d) }) {
			d.Frontier, d.Beyond = nil, nil
		}
		if d.Route != nil && !chain("the railway from coast to coast", func(e *eventFiles) { e.railway(d) }) {
			d.Route = nil
		}
	}
	if err := wr.writeChanged(all); err != nil {
		return err
	}
	if ev.Heaven != nil {
		if err := wr.write(hardTimesFile, bom+hardTimesTrigger); err != nil {
			return err
		}
	}
	if ev.Native != nil {
		if err := wr.write(nativeFile, bom+nativeTriggers(ev.Native)); err != nil {
			return err
		}
	}
	if ev.Destiny != nil {
		own := destinyOwn(ev.Destiny)
		for _, rel := range keys(own) {
			if err := wr.write(rel, own[rel]); err != nil {
				return err
			}
		}
	}
	if len(globals) > 0 {
		var sb strings.Builder
		sb.WriteString(bom + "# Historical events that can't happen here because their countries don't exist (EU5 to Victoria 3 converter)\nGLOBAL = {\n")
		for _, g := range globals {
			fmt.Fprintf(&sb, "\tset_global_variable = %s\n", g)
		}
		sb.WriteString("}\n")
		if err := wr.write("common/history/global/zz_eu5tovic3_events.txt", sb.String()); err != nil {
			return err
		}
	}
	wr.logf("Historical events: %d of the game's files are in the mod with changes.", len(all.text))
	return nil
}

func balanced(s string) bool {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		n += strings.Count(line, "{") - strings.Count(line, "}")
		if n < 0 {
			return false
		}
	}
	return n == 0
}

// unificationFiles name the cultures of the nations: the events, the national
// movements and the plans of the computer.
var unificationFiles = []string{
	"common/ai_strategies/00_default_strategy.txt",
	"common/ai_strategies/02_diplomatic_strategies.txt",
	"common/diplomatic_catalysts/00_diplomatic_catalysts.txt",
	"common/journal_entries/00_peoples_springtime_je.txt",
	"common/political_movements/03_pan_national_movements.txt",
	"common/script_values/movement_values.txt",
	"common/scripted_effects/00_victoria_on_actions_effects.txt",
	"common/scripted_triggers/00_ip5_victoria_scripted_triggers.txt",
	"common/technology/technologies/30_society.txt",
}

// The files of one nation only.
var nationFiles = map[string][]string{
	"GER": {
		"common/journal_entries/00_german_unification.txt",
		"common/scripted_triggers/00_ip3_victoria_scripted_triggers.txt",
		"common/scripted_triggers/00_scripted_triggers.txt",
		"events/german_unification.txt",
	},
	"ITA": {
		"common/journal_entries/00_italian_unification.txt",
		"common/scripted_buttons/00_scripted_buttons.txt",
		"events/italian_unification.txt",
	},
}

func (e *eventFiles) unification(u *convert.Unification, kin map[string][]string) {
	if u.Tag == "GER" {
		je, events := "common/journal_entries/00_german_unification.txt", "events/german_unification.txt"
		// the idea of Germany: any of the German cultures can be fervent enough
		e.orCultures(je, "north_german", 1, kin)
		e.orCultures(je, "south_german", 1, kin)
		// the North or South German Confederation: grand duchies as well
		e.replace(events, 4, "country_tier = kingdom country_tier = principality",
			"country_tier = kingdom country_tier = grand_principality country_tier = principality")
		// from there to Germany: no need to be a major power when nobody there is one
		e.replace(je, 1, "hidden_trigger = { has_variable = je_german_confederate_unifier } country_rank >= rank_value:major_power",
			"hidden_trigger = { has_variable = je_german_confederate_unifier } country_rank >= rank_value:minor_power")
	}
	for _, rel := range append(append([]string{}, unificationFiles...), nationFiles[u.Tag]...) {
		e.set(rel, widen(e.get(rel), u.Cultures, kin))
	}
}

// nationsOnTheWay are the countries a unification passes through; countries
// with the cultures of the nation become them.
func (wr *writer) nationsOnTheWay() []string {
	if ev := wr.w.Events; ev != nil && ev.Unification("GER") != nil {
		return []string{"NGF", "SGF"}
	}
	return nil
}

// eventFormation changes who can form a nation the events are about.
func (wr *writer) eventFormation(tag string, n *pdx.Node) *pdx.Node {
	ev := wr.w.Events
	if ev == nil {
		return n
	}
	if u := ev.Unification(tag); u != nil && tag == "GER" {
		return unificationRank(n, wr.w.Formables.Cultures(u.Cultures), "german_confederation")
	}
	if u := ev.Unification(tag); u != nil && tag == "ITA" {
		// the game waits until every country in Italy knows nationalism, and
		// EU5's Italy can have twenty of them: half is enough
		n = n.Clone()
		if know := n.Get("can_be_formation_candidate").Get("any_country_in_italy_old"); know != nil && know.Str("percent", "") == "1" {
			setChild(know, val("percent", "0.5"))
		}
		return n
	}
	if tag == "FSA" && ev.CivilWar != nil {
		// a country of the civil war, not one to form with its new cultures
		n = n.Clone()
		setChild(n, block("potential", val("always", "no")))
	}
	return n
}

// unificationRank lets minor powers lead a unification when none of the
// nation's countries is a major power.
func unificationRank(n *pdx.Node, cultures []string, region string) *pdx.Node {
	c := n.Clone()
	can := c.Get("can_be_formation_candidate")
	if can == nil {
		return c
	}
	for i, ch := range can.Children {
		if ch.Key != "country_rank" || ch.Value != "rank_value:major_power" {
			continue
		}
		rank := func(r string) *pdx.Node { return &pdx.Node{Key: "country_rank", Op: ">=", Value: "rank_value:" + r} }
		share := block("OR")
		for _, cu := range cultures {
			share.Children = append(share.Children, val("country_has_primary_culture", "cu:"+cu))
		}
		can.Children[i] = block("OR", rank("major_power"),
			block("AND", rank("minor_power"), block("NOT", block("any_country_in_"+region, rank("major_power"), share))))
	}
	return c
}
