package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/returns"
	"github.com/CathalByrneGit/meitheal/xlsx"
)

// readTable reads a table from CSV or an Excel workbook, told apart by content.
// The notes say what a person should know about how a workbook was read.
func readTable(r io.Reader, pkg *pack.Package, sheet string) (rows [][]string, notes []string, err error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	if xlsx.Is(data) || xlsx.IsOld(data) {
		wb, err := xlsx.Read(data)
		if err != nil {
			return nil, nil, err
		}
		s, err := pickSheet(wb, pkg, sheet)
		if err != nil {
			return nil, nil, err
		}
		notes = append(notes, fmt.Sprintf("read sheet %q", s.Name))
		for _, n := range s.Notes {
			notes = append(notes, fmt.Sprintf("sheet %q %s", s.Name, n))
		}
		if len(wb.Hidden) > 0 {
			notes = append(notes, "hidden sheets not read: "+strings.Join(wb.Hidden, ", "))
		}
		return s.Rows, notes, nil
	}
	if sheet != "" {
		return nil, nil, errors.New("-sheet is for Excel files, and this is a CSV")
	}
	cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err = cr.ReadAll()
	return rows, nil, err
}

// pickSheet returns the sheet asked for, or the only one with a table in it. It
// does not choose between two: reading the wrong one would go unnoticed.
func pickSheet(wb *xlsx.Workbook, pkg *pack.Package, want string) (*xlsx.Sheet, error) {
	var names []string
	for i := range wb.Sheets {
		names = append(names, strconv.Quote(wb.Sheets[i].Name))
		if strings.EqualFold(wb.Sheets[i].Name, want) {
			return &wb.Sheets[i], nil
		}
	}
	all := strings.Join(names, ", ")
	if want != "" {
		if n, err := strconv.Atoi(want); err == nil && n >= 1 && n <= len(wb.Sheets) {
			return &wb.Sheets[n-1], nil
		}
		return nil, fmt.Errorf("no sheet %q; the visible sheets with something in them are: %s", want, all)
	}
	if len(wb.Sheets) == 1 {
		return &wb.Sheets[0], nil
	}
	var found []*xlsx.Sheet
	names = nil
	for i := range wb.Sheets {
		if _, err := returns.Parse(pkg, wb.Sheets[i].Rows, returns.Options{}); err == nil {
			found = append(found, &wb.Sheets[i])
			names = append(names, strconv.Quote(wb.Sheets[i].Name))
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no header row found on any sheet (%s)", all)
	case 1:
		return found[0], nil
	}
	return nil, fmt.Errorf("more than one sheet has a table: %s; choose one with -sheet", strings.Join(names, ", "))
}
