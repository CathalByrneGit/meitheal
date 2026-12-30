package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/CathalByrneGit/meitheal/model"
	"github.com/CathalByrneGit/meitheal/returns"
)

const maxJSONBody = 16 << 20

// checkRequest is the body of /api/check and /api/export. Pin keys are header
// column indexes written as decimal strings.
type checkRequest struct {
	Package string            `json:"package"`
	Rows    [][]string        `json:"rows"`
	Period  string            `json:"period"`
	Pin     map[string]string `json:"pin"`
	Format  string            `json:"format,omitempty"`
}

type checkResponse struct {
	Header   int                     `json:"header"`
	Headings []returns.HeadingResult `json:"headings"`
	Rows     []returns.RowResult     `json:"rows"`
	Records  []returns.Record        `json:"records"`
	Issues   []model.Issue           `json:"issues"`
	Errors   int                     `json:"errors"`
	Warnings int                     `json:"warnings"`
}

// httpError carries a status code with a plain message.
type httpError struct {
	code int
	msg  string
}

func (e *httpError) Error() string { return e.msg }

func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &httpError{http.StatusRequestEntityTooLarge, "request body too large"}
		}
		return &httpError{http.StatusBadRequest, "bad request: " + err.Error()}
	}
	return nil
}

func replyErr(w http.ResponseWriter, err error) {
	var he *httpError
	if errors.As(err, &he) {
		fail(w, he.code, he.msg)
		return
	}
	fail(w, http.StatusInternalServerError, err.Error())
}

// runCheck runs the engine for a request; shared by /api/check and /api/export.
func (s *server) runCheck(req *checkRequest) (*returns.Result, error) {
	p, ok := s.pkgs[req.Package]
	if !ok {
		return nil, &httpError{http.StatusNotFound, fmt.Sprintf("unknown package %q", req.Package)}
	}
	pin := map[int]string{}
	for k, code := range req.Pin {
		i, err := strconv.Atoi(k)
		if err != nil || i < 0 {
			return nil, &httpError{http.StatusBadRequest, fmt.Sprintf("bad pin column %q", k)}
		}
		pin[i] = code
	}
	res, err := returns.Parse(p, req.Rows, returns.Options{Period: req.Period, Pin: pin})
	if err != nil {
		return nil, &httpError{http.StatusUnprocessableEntity, err.Error()}
	}
	return res, nil
}

func (s *server) check(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if err := readJSON(w, r, &req); err != nil {
		replyErr(w, err)
		return
	}
	res, err := s.runCheck(&req)
	if err != nil {
		replyErr(w, err)
		return
	}
	out := checkResponse{Header: res.Header, Headings: res.Headings, Rows: res.Rows, Records: res.Records, Issues: res.Issues, Errors: res.Errors()}
	for _, i := range res.Issues {
		if i.Severity == model.Warning {
			out.Warnings++
		}
	}
	if out.Rows == nil {
		out.Rows = []returns.RowResult{}
	}
	if out.Records == nil {
		out.Records = []returns.Record{}
	}
	if out.Issues == nil {
		out.Issues = []model.Issue{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) packageDetail(w http.ResponseWriter, r *http.Request) {
	p, ok := s.pkgs[r.PathValue("id")]
	if !ok {
		fail(w, http.StatusNotFound, "unknown package")
		return
	}
	type code struct {
		Code        string `json:"code"`
		Description string `json:"description"`
	}
	out := struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Version     string   `json:"version"`
		Description string   `json:"description"`
		Columns     []string `json:"columns"`
		Codes       []code   `json:"codes"`
		Constraints any      `json:"constraints"`
		NotChecked  any      `json:"notChecked"`
		Entities    []string `json:"entities"`
	}{ID: p.Name, Name: p.Name, Version: p.Version, Description: p.Description, Columns: p.Keys(), Constraints: p.Constraints, NotChecked: p.NotChecked, Entities: []string{}}
	for _, c := range p.Headings.Codes {
		out.Codes = append(out.Codes, code{c.Code, c.Description})
	}
	for _, e := range p.Entities {
		out.Entities = append(out.Entities, e.Name)
	}
	if p.Total != nil {
		out.Entities = append(out.Entities, p.Total.Name)
	}
	if out.NotChecked == nil {
		out.NotChecked = []any{}
	}
	writeJSON(w, http.StatusOK, out)
}
