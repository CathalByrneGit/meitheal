package model

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func schemaProps(t *testing.T) map[string]any {
	b, err := JSONSchema()
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	return s["properties"].(map[string]any)
}

// Every json key of the Go struct must be a property of the schema, and the
// other way round, so the two cannot drift.
func TestStructAndSchemaAgree(t *testing.T) {
	props := schemaProps(t)
	var walk func(rt reflect.Type, props map[string]any, path string)
	walk = func(rt reflect.Type, props map[string]any, path string) {
		seen := map[string]bool{}
		for i := 0; i < rt.NumField(); i++ {
			key := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
			p, ok := props[key]
			if !ok {
				t.Errorf("%s%s is in the struct but not the schema", path, key)
				continue
			}
			seen[key] = true
			ft := rt.Field(i).Type
			if ft.Kind() == reflect.Ptr && ft.Elem().Kind() == reflect.Struct {
				walk(ft.Elem(), p.(map[string]any)["properties"].(map[string]any), path+key+".")
			}
		}
		for k := range props {
			if !seen[k] {
				t.Errorf("%s%s is in the schema but not the struct", path, k)
			}
		}
	}
	walk(reflect.TypeOf(Application{}), props, "")
}

func TestEnumsComeFromVocab(t *testing.T) {
	d := schemaProps(t)["decision"].(map[string]any)["enum"].([]any)
	if len(d) != 10 {
		t.Fatalf("decision enum has %d codes, want 10 (NONE excluded)", len(d))
	}
	for _, e := range d {
		if e == "NONE" {
			t.Fatal("NONE must not be a record value")
		}
	}
}

func TestValidate(t *testing.T) {
	good := Application{PlanningAuthority: "Fingal County Council", ApplicationNumber: "FW21A/0001", ReceivedDate: "2021-01-05", DecisionDate: "2021-03-01", Decision: "GRANTED_CONDITIONAL"}
	good.ApplicationID = MakeID(good.PlanningAuthority, good.ApplicationNumber)
	if is := good.Validate(); len(is) != 0 {
		t.Fatalf("good record has issues: %v", is)
	}
	bad := good
	bad.ApplicationID = "x"
	bad.Decision = "MAYBE"
	bad.DecisionDate = "2020-01-01"
	bad.ReceivedDate = "05/01/2021"
	e := 0
	for _, is := range bad.Validate() {
		if is.Severity == Error {
			e++
		}
	}
	if e != 3 { // wrong id, non-canonical code, non-ISO date
		t.Fatalf("got %d errors, want 3: %v", e, bad.Validate())
	}
	bad = good
	bad.DecisionDate = "2020-01-01"
	if is := bad.Validate(); len(is) != 1 || is[0].Severity != Warning {
		t.Fatalf("decision before receipt should be one warning: %v", is)
	}
}

func TestMakeID(t *testing.T) {
	if got := MakeID("Dun Laoghaire Rathdown County Council", " 21 / 0123 "); got != "dun-laoghaire-rathdown-county-council/21/0123" {
		t.Fatal(got)
	}
}
