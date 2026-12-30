package returns

import (
	"regexp"
	"strconv"
	"strings"
)

// Status of one cell.
type Status int

const (
	Ok         Status = iota // a plain number
	Blank                    // the source has nothing there ("", "-", "n/a")
	Repaired                 // read after fixing look-alike characters; needs review
	Unreadable               // text is present but is not a number
)

// Cell is one parsed count.
type Cell struct {
	Value  *int
	Status Status
	Raw    string
	Note   string
}

var (
	plain     = regexp.MustCompile(`^\d+$`)
	grouped   = regexp.MustCompile(`^\d{1,3}([, \x{00a0}\x{2009}]\d{3})+$`)
	lookalike = regexp.MustCompile(`^[0-9oOlI|]+$`)
	blanks    = map[string]bool{"": true, "-": true, "–": true, "—": true, "n/a": true, "na": true, "nil": true}
)

// ParseCount reads a count from OCR or spreadsheet text. It accepts plain digits
// and thousands separators. Look-alike letters (o, O for 0; l, I, | for 1) are
// repaired only in tokens made entirely of digits and those letters, and the cell
// is marked Repaired so a person can check it. Anything else is Unreadable: a
// guess here would put a wrong number into a national statistic.
func ParseCount(raw string) Cell {
	s := strings.TrimSpace(raw)
	c := Cell{Raw: raw}
	if blanks[strings.ToLower(s)] {
		c.Status = Blank
		return c
	}
	digits := s
	switch {
	case plain.MatchString(s):
	case grouped.MatchString(s):
		digits = strings.NewReplacer(",", "", " ", "", "\u00a0", "", "\u2009", "").Replace(s)
	case lookalike.MatchString(s):
		digits = strings.NewReplacer("o", "0", "O", "0", "l", "1", "I", "1", "|", "1").Replace(s)
		c.Status = Repaired
		c.Note = "read " + strconv.Quote(s) + " as " + digits
	default:
		c.Status = Unreadable
		return c
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		c.Status = Unreadable
		return c
	}
	c.Value = &n
	return c
}
