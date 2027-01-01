# Web app

← [Back to index](index.md)

`meitheal serve` runs a local web page for checking a return before delivering it: open a table (or a scan of one), see every number as read, repaired or inferred, edit it like a spreadsheet, and export only when no errors remain. It is the review step that `meitheal returns` implies, for people who will not use a command line.

There is also a [browser version](browser-version.md) with nothing to install, for Excel and CSV files only.

---

## Run it

```bash
meitheal serve                                   # http://127.0.0.1:8080
meitheal serve -addr 127.0.0.1:9000 -pkg ./my-package -ocrkit ~/sdk/bin/ocrkit
```

| Flag | Default | Meaning |
|---|---|---|
| `-addr` | `127.0.0.1:8080` | Address to listen on. **Loopback only**: any other address is refused |
| `-pkg dir` | none | Offer a package directory besides the built-in `planning-returns` (repeatable) |
| `-ocrkit path` | `ocrkit` on `PATH`, if found | The ocrkit binary used to read images and PDFs |

Nothing is stored. The server keeps no state and writes nothing to disk except a short-lived private temporary file while a scan is being read. Nothing leaves the machine.

## The screen

Before anything is open, the page is a drop zone: drop a file anywhere on it, or choose one.

![The empty screen: drop a table here](screenshots/00-empty.png)

Once a table is open:

![A clean return: 0 errors, 0 warnings](screenshots/01-real-clean.png)

The top bar picks the **package** and the **period**, and switches between **Check** and **Package**. Check has four parts:

| Part | What it shows |
|---|---|
| Toolbar | Open another file, the file's name, the error and warning counts, and the two export buttons. *Export CSV* is the solid button once the table is clean |
| Heading strip | How the table's headings were mapped. Only headings that need attention are shown; *Show all* lists the rest |
| Table | Every cell as read, coloured by state, with counts right-aligned. Edit it in place (see below). Under it: *Add row*, what the selected cell is and why it was flagged, and a key to the marks. Hover a heading to read it in full |
| Issues | Errors first, then warnings. Clicking one selects its cell; *Next issue* steps through them in order |

### Cell states

A state is always shown with a glyph as well as a colour.

| State | Glyph | Meaning | Review? |
|---|---|---|---|
| ok | none | A plain number | no |
| blank | – | Nothing in the source; **not** zero | no |
| repaired | ↻ | Look-alike characters read as digits (`46o` is 460) | yes, warning |
| inferred | ∑ | Unreadable, recovered from a total | yes, warning |
| unreadable | ✕ | Text that is not a number and could not be recovered | yes, error |

### Excel files

Each visible sheet with something in it gets its own button, and the first one with a recognisable header opens. Edits to one sheet are kept while you look at another. Cells are read as follows, so that nothing which is not a count is read as one:

| In the sheet | Read as |
|---|---|
| Number | Its digits, whatever the number format shows. Excel's 15 digits are kept, so a sum stored as `158.99999999999997` is 159 |
| Formula | The result Excel last saved. With no saved result, the formula's text, which is flagged as unreadable |
| Date, time or percentage | `2025-01-05`, `12:00:00`, `50%`, which are flagged as unreadable in a count column |
| Error such as `#REF!` | The error's name, flagged as unreadable |
| Merged cells | The value is in the first cell of the group; the others are blank |
| Hidden rows and columns | Read like the rest, with a note |
| Hidden sheets | Not read, with a note |

### Editing the table

Select a cell and the line under the table says what it is and why it was flagged. Every edit re-runs the whole check straight away, so you see the effect on the totals as you type.

![Editing a repaired cell in place](screenshots/02-editing-a-cell.png)

| To | Do |
|---|---|
| Edit a cell | Click it and type (replaces the cell), or press Enter or F2 (keeps the text), or double-click |
| Save and move | Enter saves and moves down; Tab saves and moves right; Shift+Tab moves left |
| Cancel | Esc |
| Move | Arrow keys |
| Clear a cell | Delete or Backspace |
| Fill several cells | Paste from a spreadsheet: the block is written from the selected cell, growing the table if needed |
| Fix a heading | Double-click it (or Enter on it), type, Enter. The headings are re-mapped |
| Delete a row | The ✕ at the end of the row. Use it for page footers and stray scan rows |
| Add a row | *Add row* under the table |
| Undo, redo | Ctrl+Z, Ctrl+Y (or Ctrl+Shift+Z), or the buttons. A paste is one step. Undo also takes back a confirmed heading |

![An edit that breaks a total: the error appears at once, and Undo is available](screenshots/08-edited-table.png)

*Download as edited* saves the table exactly as it stands, edits included, as `<file>-edited.csv` (UTF-8 with a byte-order mark, so Excel reads accents correctly). It works while errors remain, so you can keep half-fixed work and come back to it. *Export CSV* and *Export JSONL* still need a clean table.

### Headings

A heading that matched only by similarity is marked ≈ with its score and a **Confirm** button. Confirming pins it for the session; it is not written back to the package. A heading that matched nothing has a *Map to…* menu of the package's columns.

![A fuzzy heading waiting for confirmation](screenshots/03-fuzzy-heading.png)

### Errors block export

Export is disabled while any error remains, and the button's tooltip says how many. Warnings do not block.

![Two unreadable cells: export is disabled](screenshots/04-errors-block-export.png)

### Scans

If `ocrkit` is available the file picker also accepts `.png`, `.jpg`, `.jpeg`, `.pdf`, `.tif` and `.tiff`. The scan is read with the `pleias-document` model, one table at a time, and the first table with a recognisable header opens; if there are several, a *Table N* switcher appears. Without ocrkit the empty screen says that photos, scans and PDFs are unavailable and how to point at ocrkit.

![A blurred, skewed scan read through ocrkit](screenshots/05-scan-degraded.png)

### Package tab

Lists what the package checks (with each rule's severity), the checks deliberately not made and why, its columns and its known rows.

![The Package tab, dark theme](screenshots/07-package-tab.png)

## How it works

```mermaid
sequenceDiagram
    participant B as Browser
    participant S as meitheal serve
    participant O as ocrkit
    B->>S: POST /api/read (file)
    opt image or PDF
        S->>O: csv -what tables -table N
        O-->>S: CSV per table
    end
    S-->>B: tables of raw cell text
    loop every edit, pin or period change (150 ms debounce)
        B->>S: POST /api/check (rows, pin, period)
        S-->>B: headings, cells, records, issues
    end
    B->>S: POST /api/export (format)
    S-->>B: file, or 409 while errors remain
```

The browser holds the table as rows of raw text. Every change sends the whole table back and the server answers with the annotated result, so the server needs no session.

## Security

The server is reachable only from the same computer, and refuses requests that could come from a web page you happen to have open.

| Protection | What it does |
|---|---|
| Loopback only | `-addr` must be `127.0.0.1`, `::1` or `localhost` |
| Host check | A request whose `Host` is not the listening address is refused (403), against DNS rebinding |
| Origin check | A state-changing request with a foreign `Origin` is refused (403), so another website cannot post to it |
| Limits | 64 MB per upload, 16 MB per JSON body |
| Uploads | The type comes from the extension **and** the content; the client's file name is never used in a path |
| Scans | Written to a private temporary directory, read by ocrkit run with fixed arguments and no shell (120 s timeout), and removed on every path |
| No cookies, no CORS, no telemetry, no outbound requests | |

## Limits

- Excel (`.xlsx`, `.xlsm`), CSV, and ocrkit-read images or PDFs only. Older `.xls`, binary `.xlsb` and password-protected workbooks are refused: save them as `.xlsx` without a password.
- *Export CSV* and *Download as edited* write CSV, not Excel.
- One table at a time; tables split across pages and multi-level headers are not supported.
- Packages are loaded at start (`-pkg`), not edited in the browser.
- A confirmed heading, and every edit, last until you open another file. Nothing is saved on the server: use *Download as edited* to keep your work.
- Columns cannot be added or removed; they come from the package. Fix a heading, or map it, instead.
- Edits are undone one at a time up to 200 steps.
- Reading a scan costs one extra ocrkit run (about a second) to find out that there are no more tables.
- A page with no table gives "no table found: it looks like a plain document", because ocrkit then returns lines of text, which are not a table. A picture with no table in it (a photo, say) can still produce an invented grid; the check then reports "no header row" and nothing can be exported from it.

---

← [Back to index](index.md) | [Next: Interfaces →](interfaces.md)
