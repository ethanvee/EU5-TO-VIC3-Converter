package main

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every option of the converter has a place in the launcher, with the default
// that configuration.txt explains and choices that it names.
func TestOptionsMatchConfiguration(t *testing.T) {
	b, err := os.ReadFile("../../dist/configuration.txt")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	conf := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^([A-Za-z0-9]+) *= *"?([^"\n]*)"?$`).FindAllStringSubmatch(text, -1) {
		conf[m[1]] = strings.TrimSpace(m[2])
	}
	if len(conf) < 40 {
		t.Fatalf("only %d settings in configuration.txt", len(conf))
	}
	for k := range conf {
		if k != "RakalyDLL" && !slices.Contains(settingKeys, k) {
			t.Errorf("%s is in configuration.txt but not in the launcher", k)
		}
	}
	labels := map[string]bool{}
	for _, o := range allOptions() {
		v, ok := conf[o.Key]
		if !ok {
			t.Errorf("%s is not in configuration.txt", o.Key)
			continue
		}
		if v != o.Default {
			t.Errorf("%s: the launcher's default is %q, configuration.txt has %q", o.Key, o.Default, v)
		}
		if labels[o.Label] {
			t.Errorf("two options are called %q", o.Label)
		}
		labels[o.Label] = true
		if o.Choices == nil {
			continue
		}
		marked := 0
		for _, c := range o.Choices {
			if strings.Contains(c.Text, "(default)") {
				marked++
				if c.Value != o.Default {
					t.Errorf("%s: %q is marked as the default", o.Key, c.Value)
				}
			}
			if _, err := strconv.ParseFloat(c.Value, 64); err != nil && !strings.Contains(text, c.Value) {
				t.Errorf("%s: configuration.txt doesn't explain %q", o.Key, c.Value)
			}
		}
		if marked != 1 || o.find(o.Default) < 0 {
			t.Errorf("%s: %d choices marked as the default, want 1", o.Key, marked)
		}
		if n := o.Needs; n != nil {
			i := slices.IndexFunc(allOptions(), func(x *option) bool { return x.Key == n.Key })
			if i < 0 || allOptions()[i].find(n.Value) < 0 {
				t.Errorf("%s needs %s = %s, which can't be chosen", o.Key, n.Key, n.Value)
			}
		}
	}
	for _, k := range folderKeys {
		if _, ok := conf[k]; !ok {
			t.Errorf("%s is not in configuration.txt", k)
		}
	}
}

func TestOptionValues(t *testing.T) {
	o := &option{Key: "X", Default: "8", Choices: []choice{{"0", "off"}, {"8", "top 8"}}}
	o.withValue("8")
	o.withValue("")
	if len(o.Choices) != 2 {
		t.Errorf("choices = %v", o.Choices)
	}
	o.withValue("6")
	if i := o.find("6"); i != 2 || o.Choices[i].Text != "6 (from configuration.txt)" {
		t.Errorf("choices = %v", o.Choices)
	}
	box := &option{Key: "Y"} // no list
	box.withValue("a.ck3")
	if box.Choices != nil {
		t.Error("a box got choices")
	}
	n := &option{Needs: &need{"Economy", "eu5"}}
	if !n.useful(func(string) string { return "EU5" }) || n.useful(func(string) string { return "vanilla" }) {
		t.Error("useful is wrong")
	}
}
