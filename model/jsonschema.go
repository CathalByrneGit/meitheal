package model

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/CathalByrneGit/meitheal/vocab"
)

// omap is a JSON object that keeps insertion order, so the schema reads in a
// sensible order and tools that care about field order (ocrkit does) get it.
type omap struct {
	keys []string
	vals map[string]any
}

func newOmap() *omap { return &omap{vals: map[string]any{}} }

func (o *omap) set(k string, v any) *omap {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
	return o
}

func (o *omap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(o.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

type opt func(*omap)

// forOCR is set while building the ocrkit variant: its parser rejects extension
// keywords it does not know, so x-personal-data is left out there.
var forOCR bool

func personal() opt {
	return func(o *omap) {
		if !forOCR {
			o.set("x-personal-data", true)
		}
	}
}
func format(f string) opt   { return func(o *omap) { o.set("format", f) } }
func minimum(m float64) opt { return func(o *omap) { o.set("minimum", m) } }
func enum(e []string) opt   { return func(o *omap) { o.set("enum", e) } }

func prop(typ, desc string, opts ...opt) *omap {
	o := newOmap().set("type", typ).set("description", desc)
	for _, f := range opts {
		f(o)
	}
	return o
}

func vocabProp(field, desc string, opts ...opt) (*omap, error) {
	v, err := vocab.Load(field)
	if err != nil {
		return nil, err
	}
	var meaning string
	for _, c := range v.Codes {
		if c.Code != vocab.None {
			meaning += fmt.Sprintf(" %s: %s", c.Code, c.Description)
		}
	}
	return prop("string", desc+meaning, append(opts, enum(v.Enum()))...), nil
}

// JSONSchema returns the schema for one Application as JSON Schema (draft
// 2020-12). The vocabularies become enums, so the schema and the crosswalks
// cannot drift apart. ocrkit accepts this JSON Schema directly (`ocrkit extract -schema`).
// Printed form labels (x-labels) are deliberately absent until taken from real forms.
func JSONSchema() ([]byte, error) { return build(false) }

// OCRKitSchema is the same schema without extension keywords ocrkit rejects.
func OCRKitSchema() ([]byte, error) { return build(true) }

func build(ocr bool) ([]byte, error) {
	forOCR = ocr
	defer func() { forOCR = false }()
	props := newOmap()
	props.set("application_id", prop("string", "Stable id: authority slug, '/', application number without spaces, upper case."))
	props.set("planning_authority", prop("string", "Planning authority name."))
	props.set("application_number", prop("string", "Application number, unique within the authority."))
	props.set("development_description", prop("string", "Description of the proposed development."))
	props.set("development_address", prop("string", "Site address."))
	props.set("development_postcode", prop("string", "Eircode or postcode of the site."))
	props.set("itm_easting", prop("number", "Irish Transverse Mercator easting (EPSG:2157), metres.", minimum(0)))
	props.set("itm_northing", prop("number", "Irish Transverse Mercator northing (EPSG:2157), metres.", minimum(0)))

	for _, v := range []struct{ key, field, desc, raw string }{
		{"status", "ApplicationStatus", "Lifecycle stage.", "status_raw"},
		{"application_type", "ApplicationType", "Kind of application.", "application_type_raw"},
		{"decision", "Decision", "Decision outcome.", "decision_raw"},
	} {
		p, err := vocabProp(v.field, v.desc)
		if err != nil {
			return nil, err
		}
		props.set(v.key, p)
		props.set(v.raw, prop("string", "The authority's original label, kept for audit."))
	}

	props.set("land_use_code", prop("string", "Land use code as recorded."))
	props.set("site_area", prop("number", "Site area. Unit is not documented in NPAD.", minimum(0)))
	props.set("num_residential_units", prop("integer", "Number of residential units.", minimum(0)))
	props.set("one_off_house", prop("string", "One-off house flag as recorded."))
	props.set("floor_area", prop("number", "Floor area. Unit is not documented in NPAD.", minimum(0)))

	for _, d := range [][2]string{
		{"received_date", "Date the application was received."},
		{"withdrawn_date", "Date the application was withdrawn."},
		{"decision_date", "Date of the decision."},
		{"decision_due_date", "Statutory decision due date."},
		{"grant_date", "Date permission was granted."},
		{"expiry_date", "Date the permission expires."},
		{"fi_request_date", "Date further information was requested."},
		{"fi_received_date", "Date further information was received."},
	} {
		props.set(d[0], prop("string", d[1], format("date")))
	}

	appeal := newOmap().set("type", "object").set("description", "Appeal to the appeals body.").set("properties",
		newOmap().
			set("ref", prop("string", "Appeal reference.")).
			set("status", prop("string", "Appeal status as recorded.")).
			set("decision", prop("string", "Appeal decision as recorded.")).
			set("submitted_date", prop("string", "Date the appeal was lodged.", format("date"))).
			set("decision_date", prop("string", "Date the appeal was decided.", format("date"))))
	props.set("appeal", appeal)

	applicant := newOmap().set("type", "object").set("description", "Applicant details. Personal data: every field below is flagged x-personal-data.").set("properties",
		newOmap().
			set("forename", prop("string", "Applicant forename.", personal())).
			set("surname", prop("string", "Applicant surname.", personal())).
			set("address", prop("string", "Applicant address.", personal())))
	props.set("applicant", applicant)

	props.set("details_url", prop("string", "Link to the application on the authority's site.", format("uri")))
	props.set("source", prop("string", "Where this record came from."))
	props.set("source_etl_date", prop("string", "Date the source system last loaded this record.", format("date")))

	root := newOmap().
		set("$schema", "https://json-schema.org/draft/2020-12/schema").
		set("$id", "https://github.com/CathalByrneGit/meitheal/planning-application.schema.json").
		set("title", "Irish planning application").
		set("description", "Version "+Version+". Canonical record for a planning application, with controlled vocabularies. Draft, not reviewed by a planner.").
		set("type", "object").
		set("required", []string{"application_id", "planning_authority", "application_number"}).
		set("properties", props)
	return json.MarshalIndent(root, "", "  ")
}
