package pack_test

import (
	"encoding/json"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/CathalByrneGit/meitheal/pack"
)

// What does similarity alone do on the real headings if the planning package had
// no rules and no aliases? Wrong mappings are the costly outcome; unmapped ones are
// only reported. Measured: 19 right, 0 wrong, 4 unmapped of 23. The test holds that line.
func TestFuzzyAloneNeverMapsWrongOnRealHeadings(t *testing.T) {
	dir := fstest.MapFS{}
	for _, n := range []string{"manifest.json", "headings.json", "entities.json"} {
		b, err := fs.ReadFile(readPlanning(t), n)
		if err != nil {
			t.Fatal(err)
		}
		if n == "headings.json" {
			var v map[string]any
			json.Unmarshal(b, &v)
			v["rules"] = []any{}
			b, _ = json.Marshal(v)
		}
		dir[n] = &fstest.MapFile{Data: b}
	}
	p, err := pack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{ // heading as printed -> expected code
		"Planning Authority": "authority", "Dwellings rec": "dwellings", "Commercial buildings": "commercial_buildings",
		"Agricultural buildings": "agricultural_buildings", "Industrial buildings": "industrial_buildings",
		"Govt, health, education": "govt_health_education", "Other social use": "other_social_use",
		"Civil engineering": "civil_engineering", "Other categories": "other_categories",
		"All valid received": "all_valid_received", "Invalid": "invalid", "All refused": "all_refused",
		"Decided within 8 weeks": "decided_8_weeks", "Deferred": "deferred",
		"Dwellings_rec": "dwellings", "CommercialBuildings_rec": "commercial_buildings", "BuildingsforAgriculture_rec": "agricultural_buildings",
		"IndustrialBuildings_rec": "industrial_buildings", "GovHealthandEducation_rec": "govt_health_education",
		"OtherBuildingsforSocialUse_rec": "other_social_use", "CivilEngineering_rec": "civil_engineering",
		"OtherFunctionalCategories_rec": "other_categories", "decided_8_weeks": "decided_8_weeks",
	}
	right, wrong, none := 0, 0, 0
	for h, want := range cases {
		m, ok := p.MapHeading(h)
		switch {
		case !ok:
			none++
			t.Logf("unmapped: %q (want %s)", h, want)
		case m.Code == want:
			right++
		default:
			wrong++
			t.Logf("WRONG: %q -> %s (%.2f), want %s", h, m.Code, m.Score, want)
		}
	}
	t.Logf("no rules, no aliases: right=%d wrong=%d unmapped=%d of %d", right, wrong, none, len(cases))
	if wrong != 0 || right < 19 {
		t.Fatalf("fuzzy alone must never map wrongly and should map at least 19 of %d: right=%d wrong=%d", len(cases), right, wrong)
	}
}
