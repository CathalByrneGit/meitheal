package web

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
)

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// export returns the checked records as JSONL or CSV. It refuses while the
// check has errors: a return with errors must not be delivered as if clean.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if err := readJSON(w, r, &req); err != nil {
		replyErr(w, err)
		return
	}
	if req.Format != "jsonl" && req.Format != "csv" {
		fail(w, http.StatusBadRequest, `format must be "jsonl" or "csv"`)
		return
	}
	res, err := s.runCheck(&req)
	if err != nil {
		replyErr(w, err)
		return
	}
	if n := res.Errors(); n > 0 {
		fail(w, http.StatusConflict, fmt.Sprintf("%d errors remain; fix them before exporting", n))
		return
	}
	name := unsafeName.ReplaceAllString(req.Package, "_")
	if req.Period != "" {
		name += "-" + unsafeName.ReplaceAllString(req.Period, "_")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+"."+req.Format))
	if req.Format == "jsonl" {
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		for _, rec := range res.Records {
			enc.Encode(rec)
		}
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	keys := s.pkgs[req.Package].Keys()
	cw := csv.NewWriter(w)
	cw.Write(append([]string{"entity"}, keys...))
	for _, rec := range res.Records {
		line := []string{rec.Entity}
		for _, k := range keys {
			if v, ok := rec.Values[k]; ok {
				line = append(line, strconv.Itoa(v))
			} else {
				line = append(line, "")
			}
		}
		cw.Write(line)
	}
	cw.Flush()
}
