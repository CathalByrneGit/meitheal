package xlsx

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
	"time"
)

// format is what a cell's number format says its number means.
type format int

const (
	plain format = iota
	percent
	date // a date, a time or a duration
)

// readStyles works out the format of each cell style.
func (b *book) readStyles(part string) error {
	custom := map[string]string{}
	inCellXfs := false
	return b.walk(part, func(_ *xml.Decoder, e xml.StartElement) error {
		switch e.Name.Local {
		case "numFmt":
			if _, seen := custom[attr(e, "numFmtId")]; !seen { // later ones belong to conditional formats
				custom[attr(e, "numFmtId")] = attr(e, "formatCode")
			}
		case "cellXfs":
			inCellXfs = true
		case "cellStyles", "dxfs":
			inCellXfs = false
		case "xf":
			if inCellXfs {
				b.formats = append(b.formats, formatOf(attr(e, "numFmtId"), custom))
			}
		}
		return nil
	})
}

func formatOf(id string, custom map[string]string) format {
	if code, ok := custom[id]; ok {
		return classify(code)
	}
	n, _ := strconv.Atoi(id)
	switch {
	case n == 9 || n == 10:
		return percent
	case n >= 14 && n <= 22, n >= 27 && n <= 36, n >= 45 && n <= 47, n >= 50 && n <= 58:
		return date
	}
	return plain
}

// classify reads the first section of a custom format code, skipping quoted
// text, escaped characters, and [colours] and [conditions].
func classify(code string) format {
	for i := 0; i < len(code); i++ {
		switch ch := code[i]; ch {
		case '"':
			j := strings.IndexByte(code[i+1:], '"')
			if j < 0 {
				return plain
			}
			i += j + 1
		case '\\', '_', '*':
			i++
		case '[':
			j := strings.IndexByte(code[i:], ']')
			if j < 0 {
				return plain
			}
			switch strings.ToLower(code[i+1 : i+j]) {
			case "h", "hh", "m", "mm", "s", "ss":
				return date
			}
			i += j
		case ';':
			return plain
		case '%':
			return percent
		case 'G', 'g': // "General"
			if len(code) >= i+7 && strings.EqualFold(code[i:i+7], "general") {
				i += 6
			}
		case 'd', 'D', 'm', 'M', 'y', 'Y', 'h', 'H', 's', 'S':
			return date
		}
	}
	return plain
}

// numberText writes a stored number. Excel keeps 15 significant digits, so a sum
// stored as 158.99999999999997 is 159, as Excel shows it.
func numberText(s string, f format, date904 bool) string {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return s
	}
	switch f {
	case percent:
		return digits15(v*100) + "%"
	case date:
		return dateText(v, date904)
	}
	return digits15(v)
}

func digits15(v float64) string {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 15, 64), 64)
	if r == 0 {
		return "0"
	}
	if a := math.Abs(r); a >= 1e21 || a < 1e-9 {
		return strconv.FormatFloat(r, 'g', -1, 64)
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// dateText turns a date serial into ISO form. Serials count days from 1900, with
// a 29 February 1900 that never happened, or from 1904 in some Mac workbooks.
func dateText(v float64, date904 bool) string {
	const lastSerial = 2958466 // 1 January 10000
	if v < 0 || v >= lastSerial {
		return "date " + digits15(v)
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if v >= 1 && v < 60 {
		base = base.AddDate(0, 0, 1)
	}
	secs := math.Round((v - math.Floor(v)) * 86400)
	t := base.AddDate(0, 0, int(v)).Add(time.Duration(secs) * time.Second)
	switch {
	case v < 1:
		return t.Format("15:04:05")
	case secs == 0:
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04:05")
}
