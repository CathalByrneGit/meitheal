# Web app

← [Back to index](index.md)

`meitheal serve` runs a local web page for checking a return before delivering it: open a table (or a scan of one), see every number as read, repaired or inferred, fix what is wrong, and export only when no errors remain. It is the review step that `meitheal returns` implies, for people who will not use a command line.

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
| Table | Every cell as read, coloured by state, with counts right-aligned and a key to the marks underneath. Click a cell for its detail; hover a heading to read it in full |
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

Clicking a cell opens a drawer with the raw text, the reading, the state and why. Typing a new value and pressing *Apply* edits the table and re-runs the whole check.

![The detail drawer for a repaired cell](screenshots/02-repaired-cell-drawer.png)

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

- CSV and ocrkit-read images or PDFs only. No Excel files.
- One table at a time; tables split across pages and multi-level headers are not supported.
- Packages are loaded at start (`-pkg`), not edited in the browser.
- A confirmed heading lasts for the session.
- Reading a scan costs one extra ocrkit run (about a second) to find out that there are no more tables.

---

← [Back to index](index.md) | [Next: Interfaces →](interfaces.md)
