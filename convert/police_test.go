package convert

import "testing"

func TestBetterPolice(t *testing.T) {
	for _, c := range []struct{ pick, rule, want string }{
		{"law_no_police", "law_local_police", "law_local_police"},
		{"law_dedicated_police", "law_local_police", "law_dedicated_police"},
		{"law_militarized_police", "law_dedicated_police", "law_militarized_police"},
		{"law_local_police", "law_dedicated_police", "law_dedicated_police"},
		{"", "law_local_police", "law_local_police"},
		{"law_dedicated_police", "", ""},
	} {
		if got := betterPolice(c.pick, c.rule); got != c.want {
			t.Errorf("betterPolice(%q, %q) = %q, want %q", c.pick, c.rule, got, c.want)
		}
	}
}
