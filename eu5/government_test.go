package eu5

import "testing"

func TestReadGovernment(t *testing.T) {
	save := `metadata={
	date=1837.2.15
	compatibility={
		locations={
			stockholm uppsala
		}
	}
}
countries={
	database={
		7={
			definition=SWE
			owned_locations={
				1 2
			}
			government={
				type=monarchy
				heir_selection=elective_succession
				ruler=12
				implemented_laws={
					distribution_of_power_law={
						object=dop_favor_the_nobles
					}
				}
				societal_values={
					absolutism_vs_liberalism=33.5
				}
			}
		}
		8={
			definition=DAN
			owned_locations={
				3
			}
		}
	}
}
`
	s, err := Load([]byte(save), func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	c := s.Countries[7]
	if c == nil || s.Countries[8] == nil {
		t.Fatalf("countries %v", s.Countries)
	}
	if c.Government != "monarchy" || c.HeirSelection != "elective_succession" || c.Ruler != 12 {
		t.Errorf("government %q, succession %q, ruler %d", c.Government, c.HeirSelection, c.Ruler)
	}
	if c.Laws["distribution_of_power_law"] != "dop_favor_the_nobles" || c.Values["absolutism_vs_liberalism"] != 33.5 {
		t.Errorf("laws %v, values %v", c.Laws, c.Values)
	}
	if d := s.Countries[8]; d.Government != "" || d.HeirSelection != "" {
		t.Errorf("a country without a government has %q, %q", d.Government, d.HeirSelection)
	}
}
