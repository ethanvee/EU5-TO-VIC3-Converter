package eu5

import (
	"reflect"
	"testing"

	"eu5tovic3/pdx"
)

func TestReadOrganizations(t *testing.T) {
	text := []byte("international_organization_manager={\n\tdatabase={\n\t\t0={\n\t\t\ttype=hre\n\t\t\tmap_color=rgb\n\t\t\t{\n\t\t\t\t178 148 89\n\t\t\t}\n\t\t\tcreation_date=962.2.2\n" +
		"\t\t\tall_members={\n\t\t\t\t56 2655 50334436\n\t\t\t}\n\t\t\tleader=56\n\t\t\timplemented_laws={\n\t\t\t\tlandfriede_law={\n\t\t\t\t\tdate=1379.10.8\n\t\t\t\t\tobject=no_landfriede_policy\n\t\t\t\t}\n\t\t\t}\n\t\t}\n" +
		"\t\t1=none\n\t\t2={ type=league }\n" +
		"\t\t3={ type=union all_members={ 7 0 } special_statuses={ senior_partner junior_partner } countries_with_special_status_v2={ senior_partner={ 0 } junior_partner={ 7 } } }\n\t}\n}\nother=1\n")
	s := &Save{}
	s.readOrganizations(text, pdx.IndexTopLevel(text))
	want := []Organization{
		{Type: "hre", Leader: 56, Senior: -1, Members: []int64{56, 2655, 50334436}, Color: [3]int{178, 148, 89}, Created: "962.2.2", Laws: map[string]string{"landfriede_law": "no_landfriede_policy"}},
		{Type: "league", Leader: -1, Senior: -1, Laws: map[string]string{}},
		{Type: "union", Leader: -1, Senior: 0, Members: []int64{7, 0}, Laws: map[string]string{}},
	}
	if !reflect.DeepEqual(s.Organizations, want) {
		t.Errorf("got  %+v\nwant %+v", s.Organizations, want)
	}
	// a save without organizations
	s = &Save{}
	s.readOrganizations([]byte("a=1\n"), pdx.IndexTopLevel([]byte("a=1\n")))
	if s.Organizations != nil {
		t.Error("organizations from nowhere")
	}
}
