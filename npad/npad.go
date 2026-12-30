// Package npad reads the National Planning Application Database, published as
// open data (CC-BY 4.0) at
// https://data.gov.ie/dataset/national-planning-applications, and converts its
// records to the canonical model.
package npad

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/CathalByrneGit/meitheal/model"
	"github.com/CathalByrneGit/meitheal/vocab"
)

// Endpoint is the points layer of the NPAD feature service.
const Endpoint = "https://services.arcgis.com/NzlPQPKn5QF9v2US/arcgis/rest/services/IrishPlanningApplications/FeatureServer/0/query"

// SourceName is written to each converted record.
const SourceName = "NPAD (data.gov.ie, CC-BY 4.0)"

// VocabFields are the NPAD fields we build vocabularies for.
var VocabFields = []string{"ApplicationStatus", "ApplicationType", "Decision", "AppealStatus", "AppealDecision"}

var client = &http.Client{Timeout: 2 * time.Minute}

func get(ctx context.Context, params url.Values) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("npad: HTTP %d", resp.StatusCode)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("npad: %w", err)
	}
	if e, ok := out["error"]; ok {
		return nil, fmt.Errorf("npad: %v", e)
	}
	return out, nil
}

// Count is how many records one authority has with one raw value.
type Count struct {
	Authority string
	Raw       string
	N         int
}

// FetchCounts counts records by (authority, field value) on the server, so the
// 500,000-record table is never downloaded.
func FetchCounts(ctx context.Context, field string) ([]Count, error) {
	stats := `[{"statisticType":"count","onStatisticField":"OBJECTID","outStatisticFieldName":"n"}]`
	out, err := get(ctx, url.Values{
		"where": {"1=1"}, "groupByFieldsForStatistics": {"PlanningAuthority," + field},
		"outStatistics": {stats}, "f": {"json"},
	})
	if err != nil {
		return nil, err
	}
	if t, _ := out["exceededTransferLimit"].(bool); t {
		return nil, fmt.Errorf("npad: result for %s exceeded the transfer limit and is incomplete", field)
	}
	feats, _ := out["features"].([]any)
	var rows []Count
	for _, f := range feats {
		attrs, _ := f.(map[string]any)["attributes"].(map[string]any)
		auth, _ := attrs["PlanningAuthority"].(string)
		raw, _ := attrs[field].(string)
		n, _ := attrs["n"].(float64)
		rows = append(rows, Count{auth, raw, int(n)})
	}
	return rows, nil
}

// FetchSample returns up to n raw attribute records (no geometry), starting at offset.
func FetchSample(ctx context.Context, n, offset int) ([]map[string]any, error) {
	out, err := get(ctx, url.Values{
		"where": {"1=1"}, "outFields": {"*"}, "returnGeometry": {"false"},
		"resultRecordCount": {fmt.Sprint(n)}, "resultOffset": {fmt.Sprint(offset)}, "orderByFields": {"OBJECTID"}, "f": {"json"},
	})
	if err != nil {
		return nil, err
	}
	feats, _ := out["features"].([]any)
	var recs []map[string]any
	for _, f := range feats {
		if attrs, ok := f.(map[string]any)["attributes"].(map[string]any); ok {
			recs = append(recs, attrs)
		}
	}
	return recs, nil
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func num(m map[string]any, k string) *float64 {
	if f, ok := m[k].(float64); ok {
		return &f
	}
	return nil
}

// date converts an ArcGIS epoch-millisecond timestamp to an ISO date (UTC).
func date(m map[string]any, k string) string {
	f, ok := m[k].(float64)
	if !ok {
		return ""
	}
	return time.UnixMilli(int64(f)).UTC().Format("2006-01-02")
}

// Convert maps one NPAD attribute record to the canonical model. Labels that no
// vocabulary rule matches are left out of the canonical field and kept in *_raw,
// so Validate reports them.
func Convert(a map[string]any) (model.Application, error) {
	out := model.Application{
		PlanningAuthority: str(a, "PlanningAuthority"),
		ApplicationNumber: str(a, "ApplicationNumber"),
		Description:       str(a, "DevelopmentDescription"),
		Address:           str(a, "DevelopmentAddress"),
		Postcode:          str(a, "DevelopmentPostcode"),
		ITMEasting:        num(a, "ITMEasting"),
		ITMNorthing:       num(a, "ITMNorthing"),
		LandUseCode:       str(a, "LandUseCode"),
		SiteArea:          num(a, "AreaofSite"),
		OneOffHouse:       str(a, "OneOffHouse"),
		FloorArea:         num(a, "FloorArea"),
		ReceivedDate:      date(a, "ReceivedDate"), WithdrawnDate: date(a, "WithdrawnDate"),
		DecisionDate: date(a, "DecisionDate"), DecisionDueDate: date(a, "DecisionDueDate"),
		GrantDate: date(a, "GrantDate"), ExpiryDate: date(a, "ExpiryDate"),
		FIRequestDate: date(a, "FIRequestDate"), FIReceivedDate: date(a, "FIRecDate"),
		DetailsURL: str(a, "LinkAppDetails"), Source: SourceName, SourceDate: date(a, "ETL_DATE"),
	}
	out.ApplicationID = model.MakeID(out.PlanningAuthority, out.ApplicationNumber)
	if u := num(a, "NumResidentialUnits"); u != nil {
		n := int(*u)
		out.NumResidentialUnits = &n
	}
	for _, f := range []struct {
		field string
		code  *string
		raw   *string
		key   string
	}{
		{"ApplicationStatus", &out.Status, &out.StatusRaw, "ApplicationStatus"},
		{"ApplicationType", &out.Type, &out.TypeRaw, "ApplicationType"},
		{"Decision", &out.Decision, &out.DecisionRaw, "Decision"},
	} {
		v, err := vocab.Load(f.field)
		if err != nil {
			return out, err
		}
		raw := str(a, f.key)
		if raw == "" {
			continue
		}
		r := v.Normalise(raw)
		if r.Mapped && r.Code != vocab.None {
			*f.code = r.Code
		}
		if !r.Mapped || r.Code != vocab.None {
			*f.raw = raw
		}
	}
	ap := model.Appeal{Ref: str(a, "AppealRefNumber"), Status: str(a, "AppealStatus"), Decision: str(a, "AppealDecision"),
		SubmittedDate: date(a, "AppealSubmittedDate"), DecisionDate: date(a, "AppealDecisionDate")}
	if ap != (model.Appeal{}) {
		out.Appeal = &ap
	}
	pe := model.Applicant{Forename: str(a, "ApplicantForename"), Surname: str(a, "ApplicantSurname"), Address: str(a, "ApplicantAddress")}
	if pe != (model.Applicant{}) {
		out.Applicant = &pe
	}
	return out, nil
}
