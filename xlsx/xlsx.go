// Package xlsx reads the cell text of Excel workbooks (.xlsx, .xlsm) with the
// standard library only.
//
// It is conservative about what becomes a number. A cell holding a plain number
// gives its digits. Anything that would look like a count but is not one keeps a
// form the table engine refuses to read as a count, so a person is asked: dates
// become ISO dates, percentages keep their sign, error values keep their name,
// and a formula with no saved result becomes its own text.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// Limits against files built to exhaust memory. Variables so tests can lower them.
var (
	maxUnpacked int64 = 256 << 20 // bytes of XML read from one workbook
	maxCells          = 2_000_000 // cells in the returned grids, blanks included
	maxText           = 64 << 20  // bytes of text in the returned grids
)

const (
	maxRow = 1 << 20 // Excel's own sheet size
	maxCol = 1 << 14
)

// Sheet is one visible worksheet that has something in it. Rows keep their
// place: Rows[0] is Excel's row 1, and a blank row is an empty slice. The other
// rows are all as wide as the widest, so a blank at the end of a row is a cell.
type Sheet struct {
	Name  string
	Rows  [][]string
	Notes []string // things a person should know about how the sheet was read
}

// Workbook is the result of Read.
type Workbook struct {
	Sheets []Sheet
	Hidden []string // names of hidden worksheets, which are not read
}

// Is reports whether data starts like a zip file, as every .xlsx does.
func Is(data []byte) bool { return bytes.HasPrefix(data, []byte("PK\x03\x04")) }

// IsOld reports whether data is in the container used by .xls files and by
// password-protected .xlsx files.
func IsOld(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"))
}

// ErrOld is returned for a file that IsOld.
var ErrOld = errors.New("this is an older .xls file or a password-protected workbook: open it in Excel and save it as an .xlsx file without a password")

type book struct {
	files   map[string]*zip.File
	left    int64
	cells   int
	text    int
	shared  []string
	formats []format
	date904 bool
}

// Read returns the visible worksheets of a workbook, in order.
func Read(data []byte) (*Workbook, error) {
	if IsOld(data) {
		return nil, ErrOld
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("not a readable Excel file: it may be damaged or incomplete")
	}
	b := &book{files: map[string]*zip.File{}, left: maxUnpacked}
	for _, f := range zr.File {
		// Some writers use backslashes or a leading slash, and names ignore case.
		b.files[key(f.Name)] = f
	}
	main, err := b.mainPart()
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(main, ".bin") {
		return nil, errors.New("this is a binary Excel workbook (.xlsb): save it as .xlsx")
	}
	sheets, err := b.workbook(main)
	if err != nil {
		return nil, err
	}
	rels, err := b.rels(main)
	if err != nil {
		return nil, err
	}
	for _, r := range rels {
		switch r.kind {
		case "sharedStrings":
			err = b.readShared(r.target)
		case "styles":
			err = b.readStyles(r.target)
		}
		if err != nil {
			return nil, err
		}
	}
	wb := &Workbook{}
	for _, s := range sheets {
		r, ok := rels[s.rel]
		if !ok || r.kind != "worksheet" { // a chart sheet or a macro sheet
			continue
		}
		if s.hidden {
			wb.Hidden = append(wb.Hidden, s.name)
			continue
		}
		rows, notes, err := b.sheet(r.target)
		if err != nil {
			return nil, fmt.Errorf("sheet %q: %w", s.name, err)
		}
		if len(rows) > 0 {
			wb.Sheets = append(wb.Sheets, Sheet{s.name, rows, notes})
		}
	}
	if len(wb.Sheets) == 0 {
		return nil, errors.New("no rows found: the workbook's visible sheets are empty")
	}
	return wb, nil
}

func key(name string) string {
	return strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(name, `\`, "/"), "/"))
}

// walk streams one XML part, calling start for each opening tag.
func (b *book) walk(name string, start func(*xml.Decoder, xml.StartElement) error) error {
	f, ok := b.files[key(name)]
	if !ok {
		return fmt.Errorf("damaged workbook: %s is missing", path.Base(name))
	}
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("damaged workbook: %s: %w", path.Base(name), err)
	}
	defer rc.Close()
	d := xml.NewDecoder(&capped{rc, &b.left})
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err == nil {
			if se, ok := t.(xml.StartElement); ok {
				err = start(d, se)
			}
		}
		if err != nil {
			if errors.Is(err, errTooBig) {
				return errTooBig
			}
			return fmt.Errorf("damaged workbook: %s: %w", path.Base(name), err)
		}
	}
}

var errTooBig = errors.New("the workbook is too large to read: copy the table into a new workbook")

type capped struct {
	r    io.Reader
	left *int64
}

func (c *capped) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if *c.left -= int64(n); *c.left < 0 {
		return 0, errTooBig
	}
	return n, err
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name && a.Name.Space == "" {
			return a.Value
		}
	}
	return ""
}

func truthy(s string) bool { return s == "1" || s == "true" || s == "on" }

type rel struct{ kind, target string }

// rels reads the relationships of a part; targets are resolved to full names.
func (b *book) rels(part string) (map[string]rel, error) {
	out := map[string]rel{}
	dir, file := path.Split(part)
	err := b.walk(dir+"_rels/"+file+".rels", func(_ *xml.Decoder, e xml.StartElement) error {
		if e.Name.Local != "Relationship" || attr(e, "TargetMode") == "External" {
			return nil
		}
		t := strings.ReplaceAll(attr(e, "Target"), `\`, "/")
		if !strings.HasPrefix(t, "/") {
			t = path.Join(dir, t)
		}
		out[attr(e, "Id")] = rel{path.Base(attr(e, "Type")), strings.TrimPrefix(path.Clean(t), "/")}
		return nil
	})
	return out, err
}

func (b *book) mainPart() (string, error) {
	if _, ok := b.files["_rels/.rels"]; ok {
		rels, err := b.rels("")
		if err != nil {
			return "", err
		}
		for _, r := range rels {
			if r.kind == "officeDocument" && (strings.HasSuffix(r.target, ".xml") || strings.HasSuffix(r.target, ".bin")) && strings.Contains(key(r.target), "workbook") {
				return r.target, nil
			}
		}
	}
	return "", errors.New("not an Excel workbook: save it as .xlsx from Excel, or use a CSV")
}

type sheetRef struct {
	name, rel string
	hidden    bool
}

func (b *book) workbook(part string) ([]sheetRef, error) {
	var out []sheetRef
	err := b.walk(part, func(_ *xml.Decoder, e xml.StartElement) error {
		switch e.Name.Local {
		case "workbookPr":
			b.date904 = truthy(attr(e, "date1904"))
		case "sheet":
			s := sheetRef{name: attr(e, "name"), hidden: attr(e, "state") == "hidden" || attr(e, "state") == "veryHidden"}
			for _, a := range e.Attr {
				if a.Name.Local == "id" && a.Name.Space != "" {
					s.rel = a.Value
				}
			}
			out = append(out, s)
		}
		return nil
	})
	return out, err
}

// richText collects the text of an element, leaving out phonetic guides.
func richText(d *xml.Decoder) (string, error) {
	var sb strings.Builder
	for depth, inT := 1, false; depth > 0; {
		t, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if t.Name.Local == "rPh" {
				if err := d.Skip(); err != nil {
					return "", err
				}
				continue
			}
			inT = t.Name.Local == "t"
			depth++
		case xml.EndElement:
			inT = false
			depth--
		case xml.CharData:
			if inT {
				sb.Write(t)
			}
		}
	}
	return unescape(sb.String()), nil
}

// unescape undoes Excel's _xHHHH_ escapes, e.g. _x000D_ for a carriage return.
func unescape(s string) string {
	if !strings.Contains(s, "_x") {
		return s
	}
	var sb strings.Builder
	for i := 0; i < len(s); {
		if i+7 <= len(s) && s[i:i+2] == "_x" && s[i+6] == '_' {
			if n, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				sb.WriteRune(rune(n))
				i += 7
				continue
			}
		}
		sb.WriteByte(s[i])
		i++
	}
	return sb.String()
}

func (b *book) readShared(part string) error {
	return b.walk(part, func(d *xml.Decoder, e xml.StartElement) error {
		if e.Name.Local != "si" {
			return nil
		}
		s, err := richText(d)
		b.shared = append(b.shared, s)
		return err
	})
}

type cellXML struct {
	typ, style string
	value      string
	hasValue   bool
	formula    string
	hasFormula bool
}

// sheet reads one worksheet into rows of text.
func (b *book) sheet(part string) ([][]string, []string, error) {
	var rows [][]string
	row, col := -1, -1
	hiddenRows, hiddenCols, merged, uncalculated := 0, false, false, 0
	rowHidden := false
	err := b.walk(part, func(d *xml.Decoder, e xml.StartElement) error {
		switch e.Name.Local {
		case "col":
			hiddenCols = hiddenCols || truthy(attr(e, "hidden"))
		case "mergeCell":
			merged = true
		case "row":
			row, col = row+1, -1
			if r := attr(e, "r"); r != "" {
				n, err := strconv.Atoi(r)
				if err != nil || n < 1 || n > maxRow {
					return fmt.Errorf("bad row number %q", r)
				}
				row = n - 1
			}
			rowHidden = truthy(attr(e, "hidden"))
		case "c":
			col++
			if r := attr(e, "r"); r != "" {
				var err error
				if row, col, err = cellRef(r); err != nil {
					return err
				}
			}
			if row < 0 || row >= maxRow || col >= maxCol {
				return errors.New("cell outside the sheet")
			}
			c, err := readCell(d, e)
			if err != nil {
				return err
			}
			// Programs that write formulas without working them out leave the
			// result empty. An empty text result ("") is a real one.
			if c.hasFormula && c.value == "" && c.typ != "str" {
				c.hasValue = false
				uncalculated++
			}
			text, err := b.cellText(c)
			if err != nil {
				return err
			}
			if strings.TrimSpace(text) == "" {
				return nil
			}
			if rowHidden {
				hiddenRows++
				rowHidden = false // count the row once
			}
			for len(rows) <= row {
				rows = append(rows, []string{}) // not nil, which is null in JSON
			}
			if grow := col + 1 - len(rows[row]); grow > 0 {
				if b.cells += grow; b.cells > maxCells {
					return errTooBig
				}
				rows[row] = append(rows[row], make([]string, grow)...)
			}
			if b.text += len(text); b.text > maxText {
				return errTooBig
			}
			rows[row][col] = text
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	b.pad(rows)
	var notes []string
	if hiddenRows > 0 {
		notes = append(notes, fmt.Sprintf("includes %d hidden or filtered-out row(s)", hiddenRows))
	}
	if hiddenCols {
		notes = append(notes, "includes hidden columns")
	}
	if merged {
		notes = append(notes, "has merged cells: each value is in the first cell of its group")
	}
	if uncalculated > 0 {
		notes = append(notes, fmt.Sprintf("%d formula(s) have no saved result: open and save the file in Excel", uncalculated))
	}
	return rows, notes, nil
}

// pad makes every row that has text as wide as the widest. One stray cell far to
// the right can make that huge, and then the rows are left as they are.
func (b *book) pad(rows [][]string) {
	width, add := 0, 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	for _, r := range rows {
		if len(r) > 0 {
			add += width - len(r)
		}
	}
	if b.cells+add > maxCells {
		return
	}
	b.cells += add
	for i, r := range rows {
		if len(r) > 0 {
			rows[i] = append(r, make([]string, width-len(r))...)
		}
	}
}

func readCell(d *xml.Decoder, e xml.StartElement) (cellXML, error) {
	c := cellXML{typ: attr(e, "t"), style: attr(e, "s")}
	for {
		t, err := d.Token()
		if err != nil {
			return c, err
		}
		switch t := t.(type) {
		case xml.EndElement:
			return c, nil
		case xml.StartElement:
			switch t.Name.Local {
			case "v":
				c.hasValue = true
				err = d.DecodeElement(&c.value, &t)
			case "f":
				c.hasFormula = true
				err = d.DecodeElement(&c.formula, &t)
			case "is":
				c.hasValue = true
				c.value, err = richText(d)
			default:
				err = d.Skip()
			}
			if err != nil {
				return c, err
			}
		}
	}
}

// cellRef parses "BC12" into zero-based row and column.
func cellRef(s string) (row, col int, err error) {
	i := 0
	for ; i < len(s) && i < 4; i++ {
		ch := s[i] &^ 0x20
		if ch < 'A' || ch > 'Z' {
			break
		}
		col = col*26 + int(ch-'A') + 1
	}
	row, err = strconv.Atoi(s[i:])
	if i == 0 || err != nil || row < 1 || row > maxRow || col > maxCol {
		return 0, 0, fmt.Errorf("bad cell reference %q", s)
	}
	return row - 1, col - 1, nil
}

func (b *book) cellText(c cellXML) (string, error) {
	if !c.hasValue {
		if c.hasFormula {
			return "=" + c.formula, nil
		}
		return "", nil
	}
	switch c.typ {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(c.value))
		if err != nil || i < 0 || i >= len(b.shared) {
			return "", fmt.Errorf("bad shared string %q", c.value)
		}
		return b.shared[i], nil
	case "inlineStr", "e", "d":
		return c.value, nil
	case "str":
		return unescape(c.value), nil
	case "b":
		if truthy(strings.TrimSpace(c.value)) {
			return "TRUE", nil
		}
		return "FALSE", nil
	}
	f := plain
	if i, err := strconv.Atoi(c.style); err == nil && i >= 0 && i < len(b.formats) {
		f = b.formats[i]
	}
	return numberText(strings.TrimSpace(c.value), f, b.date904), nil
}
