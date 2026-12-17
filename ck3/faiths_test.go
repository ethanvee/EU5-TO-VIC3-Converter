package ck3

import "testing"

func TestLoad(t *testing.T) {
	save := []byte(`meta_data={
	meta_date=1188.2.12
}
faiths={
	database={
		7={
			faith_type=adamites			religion=1
			tag="adamites"
			tenets={ {
					tenet=tenet_natural_primitivism					status=core
				}
 {
					tenet=tenet_legalism					status=known
				}
 }
			doctrine=doctrine_gender_equal
		}
	}
}
rites={
	database={
		93={
			rite_type=adamites			faith=7
			data={
				tag="adamites"
				tenets={ {
						tenet=tenet_sanctity_of_nature						status=core
					}
 }
			}
		}
	}
}
`)
	d, err := Load(save)
	if err != nil {
		t.Fatal(err)
	}
	r := d.Rites["adamites"]
	// the rite lists its own tenets: Natural Primitivism of the faith does not count
	if r == nil || r.FaithTag != "adamites" || len(r.Tenets) != 1 || r.Tenets[0] != "tenet_sanctity_of_nature" {
		t.Fatalf("got %+v", r)
	}
	if d.Date != "1188.2.12" || len(r.Doctrines) != 1 {
		t.Fatalf("date %q doctrines %v", d.Date, r.Doctrines)
	}
}
