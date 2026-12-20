package eu5

import "testing"

func TestQuoteCustomNames(t *testing.T) {
	in := "country_name={\n\tname=\"aacistak_province\"\n\tkey={\n\t\tCustom_Name=New Korea\r\n\t}\n}\nb={ Custom_Name=Damiaan }\nc={ Custom_Name=\"Nieuw Utrecht\" }\n"
	want := "country_name={\n\tname=\"aacistak_province\"\n\tkey={\n\t\tCustom_Name=\"New Korea\"\r\n\t}\n}\nb={ Custom_Name=Damiaan }\nc={ Custom_Name=\"Nieuw Utrecht\" }\n"
	if got := string(quoteCustomNames([]byte(in))); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}
