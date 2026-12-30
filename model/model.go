// Package model is the canonical Irish planning application record.
//
// Controlled fields hold a canonical code (see package vocab) and keep the
// authority's original label alongside in a *_raw field, so nothing is lost and
// every mapping can be audited.
package model

import (
	"regexp"
	"strings"
)

// Version of the schema. Bump on any change to fields or vocabularies.
const Version = "0.1.0"

// Application is one planning application.
type Application struct {
	ApplicationID     string `json:"application_id"` // authority-slug/NORMALISEDNUMBER
	PlanningAuthority string `json:"planning_authority"`
	ApplicationNumber string `json:"application_number"`

	Description string `json:"development_description,omitempty"`
	Address     string `json:"development_address,omitempty"`
	Postcode    string `json:"development_postcode,omitempty"`

	ITMEasting  *float64 `json:"itm_easting,omitempty"`
	ITMNorthing *float64 `json:"itm_northing,omitempty"`

	Status      string `json:"status,omitempty"`
	StatusRaw   string `json:"status_raw,omitempty"`
	Type        string `json:"application_type,omitempty"`
	TypeRaw     string `json:"application_type_raw,omitempty"`
	Decision    string `json:"decision,omitempty"`
	DecisionRaw string `json:"decision_raw,omitempty"`

	LandUseCode         string   `json:"land_use_code,omitempty"`
	SiteArea            *float64 `json:"site_area,omitempty"`
	NumResidentialUnits *int     `json:"num_residential_units,omitempty"`
	OneOffHouse         string   `json:"one_off_house,omitempty"`
	FloorArea           *float64 `json:"floor_area,omitempty"`

	ReceivedDate    string `json:"received_date,omitempty"`
	WithdrawnDate   string `json:"withdrawn_date,omitempty"`
	DecisionDate    string `json:"decision_date,omitempty"`
	DecisionDueDate string `json:"decision_due_date,omitempty"`
	GrantDate       string `json:"grant_date,omitempty"`
	ExpiryDate      string `json:"expiry_date,omitempty"`
	FIRequestDate   string `json:"fi_request_date,omitempty"`
	FIReceivedDate  string `json:"fi_received_date,omitempty"`

	Appeal *Appeal `json:"appeal,omitempty"`

	// Personal data: restrict to the authority; never publish.
	Applicant *Applicant `json:"applicant,omitempty"`

	DetailsURL string `json:"details_url,omitempty"`
	Source     string `json:"source,omitempty"`
	SourceDate string `json:"source_etl_date,omitempty"`
}

// Appeal to the appeals body (An Bord Pleanála / An Coimisiún Pleanála).
type Appeal struct {
	Ref           string `json:"ref,omitempty"`
	Status        string `json:"status,omitempty"`
	Decision      string `json:"decision,omitempty"`
	SubmittedDate string `json:"submitted_date,omitempty"`
	DecisionDate  string `json:"decision_date,omitempty"`
}

// Applicant details. Personal data.
type Applicant struct {
	Forename string `json:"forename,omitempty"`
	Surname  string `json:"surname,omitempty"`
	Address  string `json:"address,omitempty"`
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// Slug turns an authority name into a stable identifier part.
func Slug(authority string) string {
	return strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(authority), "-"), "-")
}

// MakeID builds the stable application id: authority slug and the application
// number without spaces, upper case. Numbers are unique within an authority.
func MakeID(authority, number string) string {
	n := strings.ToUpper(strings.Join(strings.Fields(number), ""))
	if authority == "" || n == "" {
		return ""
	}
	return Slug(authority) + "/" + n
}
