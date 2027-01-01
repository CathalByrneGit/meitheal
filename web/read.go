package web

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CathalByrneGit/meitheal/xlsx"
)

const (
	maxUpload = 64 << 20
	maxTables = 8
	ocrModel  = "pleias-document"
)

// ocrTimeout bounds each ocrkit run. A variable so tests can shorten it.
var ocrTimeout = 120 * time.Second

type readTable struct {
	Name string     `json:"name,omitempty"` // the worksheet, for an Excel file
	Rows [][]string `json:"rows"`
}

type readResponse struct {
	Kind   string      `json:"kind"`
	Tables []readTable `json:"tables"`
	Note   string      `json:"note,omitempty"`
}

// read turns an uploaded file into tables of raw cell text: a CSV or an Excel
// workbook is parsed (one table per visible sheet), an image or PDF is read through ocrkit. The file type is decided from the
// extension and confirmed from the content; neither alone is trusted.
func (s *server) read(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	inMemory := int64(8 << 20) // larger uploads spill to a temporary file
	if s.cfg.Browser {
		inMemory = maxUpload // there is no disk
	}
	if err := r.ParseMultipartForm(inMemory); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "file too large (limit 64 MB)")
			return
		}
		fail(w, http.StatusBadRequest, "bad upload: "+err.Error())
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		fail(w, http.StatusBadRequest, "missing file")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(data) > maxUpload {
		fail(w, http.StatusRequestEntityTooLarge, "file too large (limit 64 MB)")
		return
	}
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".csv", ".txt":
		if len(bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))) == 0 {
			fail(w, http.StatusUnprocessableEntity, "no rows found: the file is empty")
			return
		}
		if !strings.HasPrefix(http.DetectContentType(data), "text/") {
			fail(w, http.StatusUnsupportedMediaType, "the file does not look like text")
			return
		}
		rows, err := parseCSV(data)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, readResponse{Kind: "csv", Tables: []readTable{{Rows: rows}}})
	case ".xlsx", ".xlsm", ".xls":
		if !xlsx.Is(data) && !xlsx.IsOld(data) {
			fail(w, http.StatusUnsupportedMediaType, "the file content is not an Excel workbook: open it in Excel and save it as .xlsx")
			return
		}
		wb, err := xlsx.Read(data)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		out := readResponse{Kind: "xlsx"}
		var notes []string
		for _, sh := range wb.Sheets {
			out.Tables = append(out.Tables, readTable{sh.Name, sh.Rows})
			for _, n := range sh.Notes {
				if len(wb.Sheets) > 1 {
					n = fmt.Sprintf("sheet %q %s", sh.Name, n)
				}
				notes = append(notes, n)
			}
		}
		if len(wb.Hidden) > 0 {
			notes = append(notes, "hidden sheets not read: "+strings.Join(wb.Hidden, ", "))
		}
		out.Note = strings.Join(notes, "; ")
		writeJSON(w, http.StatusOK, out)
	case ".png", ".jpg", ".jpeg", ".pdf", ".tif", ".tiff":
		if !isScan(data) {
			fail(w, http.StatusUnsupportedMediaType, "the file content is not an image or PDF")
			return
		}
		if s.cfg.Browser {
			fail(w, http.StatusNotImplemented, "photos, scans and PDFs cannot be read in the browser version: use an Excel (.xlsx) or CSV file, or the installed version of meitheal with ocrkit")
			return
		}
		if s.cfg.OCRKit == "" {
			fail(w, http.StatusNotImplemented, "ocrkit was not found on PATH; use an Excel (.xlsx) or CSV file, or start with -ocrkit")
			return
		}
		tables, err := runOCR(r.Context(), s.cfg.OCRKit, data, ext)
		if err != nil {
			replyErr(w, err)
			return
		}
		out := readResponse{Kind: "ocr", Note: fmt.Sprintf("read %d table(s) with ocrkit (%s)", len(tables), ocrModel)}
		for _, t := range tables {
			out.Tables = append(out.Tables, readTable{Rows: t})
		}
		writeJSON(w, http.StatusOK, out)
	default:
		if s.cfg.Browser {
			fail(w, http.StatusUnsupportedMediaType, "unsupported file type "+strconv.Quote(ext)+": the browser version reads .xlsx and .csv files")
			return
		}
		fail(w, http.StatusUnsupportedMediaType, "unsupported file type "+strconv.Quote(ext)+": use .xlsx or .csv, or an image or PDF")
	}
}

func isScan(b []byte) bool {
	if len(b) > 512 {
		b = b[:512]
	}
	switch http.DetectContentType(b) {
	case "image/png", "image/jpeg", "application/pdf":
		return true
	}
	return bytes.HasPrefix(b, []byte("II*\x00")) || bytes.HasPrefix(b, []byte("MM\x00*"))
}

func parseCSV(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("could not read the CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("no rows found")
	}
	return rows, nil
}

// runOCR writes the scan to a private temporary directory and asks ocrkit for
// its tables one at a time (-table N, 0-based) until it reports that N is out
// of range. The directory is removed on every path.
func runOCR(ctx context.Context, bin string, data []byte, ext string) ([][][]string, error) {
	dir, err := os.MkdirTemp("", "meitheal-ocr-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "scan"+ext)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	var tables [][][]string
	for n := 0; n < maxTables; n++ {
		out, stderr, err := runOnce(ctx, bin, path, n)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, &httpError{http.StatusGatewayTimeout, fmt.Sprintf("ocrkit took longer than %s", ocrTimeout)}
			}
			if strings.Contains(stderr, "out of range") {
				if n == 0 {
					return nil, &httpError{http.StatusUnprocessableEntity, "no table found in the scan"}
				}
				break
			}
			return nil, &httpError{http.StatusBadGateway, "ocrkit failed: " + clip(stderr, 300)}
		}
		rows, err := parseCSV(out)
		if err != nil {
			return nil, &httpError{http.StatusBadGateway, "ocrkit returned something that is not a table: " + err.Error()}
		}
		// Where a page has no table, ocrkit gives its lines of text, and gives the
		// same lines for every -table N instead of running out. Lines of text are
		// not a table, and a table that repeats the last one means there are no more.
		if isLineText(rows) {
			if len(tables) == 0 {
				return nil, &httpError{http.StatusUnprocessableEntity, "no table found in the scan: it looks like a plain document, not a table"}
			}
			break
		}
		if len(tables) > 0 && sameRows(rows, tables[len(tables)-1]) {
			break
		}
		tables = append(tables, rows)
	}
	return tables, nil
}

// isLineText reports whether rows are ocrkit's line-by-line text output
// (page, line, text, confidence, ...) rather than a table.
func isLineText(rows [][]string) bool {
	if len(rows) == 0 || len(rows[0]) < 4 {
		return false
	}
	want := []string{"page", "line", "text", "confidence"}
	for i, w := range want {
		if strings.ToLower(strings.TrimSpace(rows[0][i])) != w {
			return false
		}
	}
	return true
}

func sameRows(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

func runOnce(ctx context.Context, bin, path string, n int) (stdout []byte, stderr string, err error) {
	ctx, cancel := context.WithTimeout(ctx, ocrTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "csv", "-what", "tables", "-model", ocrModel, "-table", strconv.Itoa(n), path)
	cmd.WaitDelay = 2 * time.Second
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return so.Bytes(), se.String(), err
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
