package model

import (
	"fmt"
	"time"

	"github.com/CathalByrneGit/meitheal/vocab"
)

// Severity of a validation issue.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Issue is one problem found in a record.
type Issue struct {
	Severity Severity `json:"severity"`
	Field    string   `json:"field"`
	Message  string   `json:"message"`
}

// Rough bounding box of the island of Ireland in ITM (EPSG:2157), with margin.
const (
	minE, maxE = 400000.0, 800000.0
	minN, maxN = 500000.0, 980000.0
)

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// Validate checks one record. Errors mean the record breaks the schema;
// warnings mean it is suspect (unmapped label, dates out of order).
func (a *Application) Validate() []Issue {
	var out []Issue
	add := func(s Severity, f, format string, args ...any) {
		out = append(out, Issue{s, f, fmt.Sprintf(format, args...)})
	}
	if a.PlanningAuthority == "" {
		add(Error, "planning_authority", "required")
	}
	if a.ApplicationNumber == "" {
		add(Error, "application_number", "required")
	}
	if a.ApplicationID != MakeID(a.PlanningAuthority, a.ApplicationNumber) {
		add(Error, "application_id", "does not match authority and number (want %q)", MakeID(a.PlanningAuthority, a.ApplicationNumber))
	}

	for _, c := range []struct{ field, vocabName, code, raw string }{
		{"status", "ApplicationStatus", a.Status, a.StatusRaw},
		{"application_type", "ApplicationType", a.Type, a.TypeRaw},
		{"decision", "Decision", a.Decision, a.DecisionRaw},
	} {
		v, err := vocab.Load(c.vocabName)
		if err != nil {
			add(Error, c.field, "%v", err)
			continue
		}
		if c.code == "" {
			if c.raw != "" && v.Normalise(c.raw).Code != vocab.None {
				add(Warning, c.field, "unmapped label %q", c.raw)
			}
			continue
		}
		ok := false
		for _, e := range v.Enum() {
			ok = ok || e == c.code
		}
		if !ok {
			add(Error, c.field, "%q is not a canonical code", c.code)
		}
	}

	dates := map[string]string{
		"received_date": a.ReceivedDate, "withdrawn_date": a.WithdrawnDate, "decision_date": a.DecisionDate,
		"decision_due_date": a.DecisionDueDate, "grant_date": a.GrantDate, "expiry_date": a.ExpiryDate,
		"fi_request_date": a.FIRequestDate, "fi_received_date": a.FIReceivedDate,
	}
	if a.Appeal != nil {
		dates["appeal.submitted_date"] = a.Appeal.SubmittedDate
		dates["appeal.decision_date"] = a.Appeal.DecisionDate
	}
	parsed := map[string]time.Time{}
	for f, s := range dates {
		if s == "" {
			continue
		}
		t, ok := parseDate(s)
		if !ok {
			add(Error, f, "%q is not an ISO date (YYYY-MM-DD)", s)
			continue
		}
		parsed[f] = t
	}
	for _, p := range [][2]string{
		{"received_date", "decision_date"}, {"received_date", "withdrawn_date"},
		{"fi_request_date", "fi_received_date"}, {"appeal.submitted_date", "appeal.decision_date"},
	} {
		x, okx := parsed[p[0]]
		y, oky := parsed[p[1]]
		if okx && oky && y.Before(x) {
			add(Warning, p[1], "%s is before %s", p[1], p[0])
		}
	}

	if (a.ITMEasting == nil) != (a.ITMNorthing == nil) {
		add(Error, "itm_easting", "easting and northing must both be present or both absent")
	} else if a.ITMEasting != nil {
		if *a.ITMEasting < minE || *a.ITMEasting > maxE || *a.ITMNorthing < minN || *a.ITMNorthing > maxN {
			add(Warning, "itm_easting", "coordinates (%.0f, %.0f) are outside Ireland in ITM", *a.ITMEasting, *a.ITMNorthing)
		}
	}
	if a.NumResidentialUnits != nil && *a.NumResidentialUnits < 0 {
		add(Error, "num_residential_units", "must not be negative")
	}
	if a.SiteArea != nil && *a.SiteArea < 0 {
		add(Error, "site_area", "must not be negative")
	}
	if a.FloorArea != nil && *a.FloorArea < 0 {
		add(Error, "floor_area", "must not be negative")
	}
	return out
}
