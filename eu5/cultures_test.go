package eu5

import "testing"

// A culture group unified in EU5 is a new culture with the definition of the
// culture that unified it.
func TestReadUnifiedCulture(t *testing.T) {
	save := `metadata={
	date=1837.2.15
	compatibility={
		locations={
			hangzhou
		}
	}
}
culture_manager={
	database={
		144={
			name="wu_culture"
			size=23281.24035
			culture_definition=wu_culture
			color=rgb
			{
				71 61 148
			}
			language=southern_mandarin_dialect
		}
		2272={
			name="chinese_group"
			key="chinese_group_merge"
			size=92940.57172
			culture_definition=wu_culture
			color=rgb
			{
				146 81 179
			}
			language=southern_mandarin_dialect
			merged_culture_group=chinese_group
		}
	}
}
`
	s, err := Load([]byte(save), func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]Culture{
		144:  {ID: 144, Name: "wu_culture", Color: [3]int{71, 61, 148}},
		2272: {ID: 2272, Name: "wu_culture", Color: [3]int{146, 81, 179}, Group: "chinese_group"},
	} {
		if c := s.Cultures[id]; c == nil || *c != want {
			t.Errorf("culture %d: %+v, want %+v", id, c, want)
		}
	}
}
