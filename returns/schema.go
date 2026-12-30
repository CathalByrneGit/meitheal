package returns

import (
	"encoding/json"
	"strings"

	"github.com/CathalByrneGit/meitheal/pack"
)

// Schema returns the JSON Schema (draft 2020-12) of a Record for the package:
// the value keys, their meaning and the constraints, all taken from the package
// definition so the schema cannot drift from the checks.
func Schema(p *pack.Package) ([]byte, error) {
	desc := map[string]string{}
	for _, c := range p.Headings.Codes {
		desc[c.Code] = c.Description
	}
	nonNeg := false
	var rules []string
	for _, c := range p.Constraints {
		if c.Type == "nonNegative" && c.Severity == "error" {
			nonNeg = true
		}
		rules = append(rules, c.ID+" ("+c.Severity+"): "+c.Description)
	}
	props := map[string]any{}
	for _, k := range p.Keys() {
		code, measure := k, ""
		if m, c, ok := strings.Cut(k, "."); ok {
			measure, code = m, c
		}
		d := desc[code]
		if measure != "" {
			d = measure + ": " + d
		}
		prop := map[string]any{"type": "integer", "description": d}
		if nonNeg {
			prop["minimum"] = 0
		}
		props[k] = prop
	}
	root := map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"title":       p.Name + " " + p.Version,
		"description": p.Description + " Constraints: " + strings.Join(rules, " | "),
		"type":        "object",
		"required":    []string{"package", "entity", "entity_id", "values"},
		"properties": map[string]any{
			"package":   map[string]any{"const": p.Name},
			"entity":    map[string]any{"type": "string", "description": "Canonical name of the row's entity."},
			"entity_id": map[string]any{"type": "string"},
			"period":    map[string]any{"type": "string"},
			"total":     map[string]any{"type": "boolean", "description": "True for the total row."},
			"values": map[string]any{
				"type":                 "object",
				"description":          "Only numbers that were read; a missing key means no readable number, not zero.",
				"properties":           props,
				"additionalProperties": false,
			},
			"source": map[string]any{"type": "string"},
		},
	}
	return json.MarshalIndent(root, "", "  ")
}
