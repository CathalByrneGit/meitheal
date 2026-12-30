package returns

// CellStatus is what the engine concluded about one cell of a table.
type CellStatus string

const (
	CellOK         CellStatus = "ok"         // a plain number
	CellBlank      CellStatus = "blank"      // the source has nothing there
	CellRepaired   CellStatus = "repaired"   // read after fixing look-alike characters; needs review
	CellInferred   CellStatus = "inferred"   // unreadable, recovered from the arithmetic; needs review
	CellUnreadable CellStatus = "unreadable" // text is present but is not a number
)

// CellResult is one cell of an input row. Key is the canonical column key; it
// is empty for the entity column and for columns the package does not know, and
// those cells have no Status.
type CellResult struct {
	Raw    string     `json:"raw"`
	Key    string     `json:"key,omitempty"`
	Status CellStatus `json:"status,omitempty"`
	Value  *int       `json:"value,omitempty"`
	Note   string     `json:"note,omitempty"`
}

// RowResult is one input row below the header. Index is the 0-based index in the
// input rows. Recognised is false when the label is not a known entity; such a
// row produces no Record.
type RowResult struct {
	Index      int          `json:"index"`
	Label      string       `json:"label"`
	Entity     string       `json:"entity,omitempty"`
	EntityID   string       `json:"entity_id,omitempty"`
	Total      bool         `json:"total,omitempty"`
	Recognised bool         `json:"recognised"`
	Cells      []CellResult `json:"cells"`
}

// HeadingResult is how one cell of the header row was mapped.
type HeadingResult struct {
	Index  int     `json:"index"`
	Raw    string  `json:"raw"`
	Code   string  `json:"code,omitempty"`
	Key    string  `json:"key,omitempty"`
	Mapped bool    `json:"mapped"`
	Fuzzy  bool    `json:"fuzzy,omitempty"`
	Pinned bool    `json:"pinned,omitempty"`
	Score  float64 `json:"score,omitempty"`
}

func cellStatus(s Status) CellStatus {
	switch s {
	case Ok:
		return CellOK
	case Blank:
		return CellBlank
	case Repaired:
		return CellRepaired
	}
	return CellUnreadable
}
