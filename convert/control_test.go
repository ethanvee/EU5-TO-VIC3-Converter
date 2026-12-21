package convert

import (
	"strings"
	"testing"

	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// Government Administrations start on the best method the owner's technologies
// allow; the levels are worked out for that method.
func TestAdministrationMethod(t *testing.T) {
	const admin = "building_government_administration"
	c := &converter{
		tech: &v3.TechData{
			BuildingPMGs:  map[string][]string{admin: {"pmg_base"}},
			PMGs:          map[string][]string{"pmg_base": {"pm_simple", "pm_drawers", "pm_filing"}},
			PMTaxCapacity: map[string]float64{"pm_simple": 2, "pm_drawers": 10, "pm_filing": 15},
			PMReq:         map[string][]string{"pm_drawers": {"centralization"}, "pm_filing": {"central_archives"}},
			Techs:         map[string]bool{"centralization": true, "central_archives": true},
		},
		w: &World{Countries: map[string]*Country{
			"AAA": {Tag: "AAA", Techs: map[string]bool{}},
			"BBB": {Tag: "BBB", Techs: map[string]bool{"centralization": true}},
			"CCC": {Tag: "CCC", Techs: map[string]bool{"centralization": true}, ExtraTechs: []string{"central_archives"}},
		}},
	}
	for tag, want := range map[string]string{"AAA": "pm_simple", "BBB": "pm_drawers", "CCC": "pm_filing"} {
		n := c.econBuilding(admin, "STATE_X", tag, 3)
		pms := n.Get("activate_production_methods")
		if pms == nil || len(pms.Children) != 1 || pms.Children[0].Value != want {
			t.Errorf("%s starts on %v, want %s", tag, pms, want)
		}
		if text := pdx.Write([]*pdx.Node{n}, 0); !strings.Contains(text, "activate_production_methods = { "+want+" }") || !strings.Contains(text, "levels = 3") {
			t.Errorf("%s is written as:\n%s", tag, text)
		}
	}
	if n := c.econBuilding("building_logging_camp", "STATE_X", "BBB", 1); n.Get("activate_production_methods") != nil {
		t.Error("a logging camp gets an administration method")
	}
}
