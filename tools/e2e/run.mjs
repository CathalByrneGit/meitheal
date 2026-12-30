// End-to-end check of the web app in headless Chrome, over the DevTools protocol (Node 24, no packages).
// usage: node run.mjs URL_WITH_OCRKIT URL_WITHOUT_OCRKIT INPUT_DIR SCREENSHOT_DIR   (CHROME=/path/to/chrome if needed)
// Start two servers first: `meitheal serve -ocrkit /path/to/ocrkit -addr 127.0.0.1:18090` and
// `meitheal serve -addr 127.0.0.1:18091` (with ocrkit not on PATH). Inputs: tools/e2e/mkinputs.py.
import { launch } from "./cdp.mjs";
const [A, B, IN, SHOTS] = process.argv.slice(2); // server with ocrkit, server without, input dir, screenshot dir
const b = await launch(9333);
let fails = 0;
const ok = (cond, msg, extra = "") => { console.log((cond ? "PASS" : "FAIL") + "  " + msg + (extra && !cond ? "  -> " + extra : "")); if (!cond) fails++; };
const bar = () => b.eval(`document.querySelector('.review .bar')?.innerText ?? ''`);
const exportState = () => b.eval(`[...document.querySelectorAll('.review .bar button')].filter(x=>x.innerText.includes('Export')).map(x=>({t:x.innerText.trim(), disabled:x.disabled||x.getAttribute('aria-disabled')==='true', title:x.title}))`);
const clickText = (sel, text) => b.eval(`(()=>{const e=[...document.querySelectorAll(${JSON.stringify(sel)})].find(x=>x.innerText.trim().includes(${JSON.stringify(text)})); if(!e) return false; e.click(); return true})()`);
const open = async (name) => { await b.upload(`${IN}/${name}`); };
const fresh = async (base) => { await b.goto(base); await b.waitFor(`!!document.querySelector('input[type=file]') && document.body.innerText.includes('planning-returns')`, "page ready"); };
try {
  // 1. the real table
  await fresh(A);
  ok((await b.eval(`document.body.innerText`)).includes("Drop a table here"), "empty state invites a drop");
  await b.shot(`${SHOTS}/00-empty.png`);
  // a real drop event carrying a file opens it
  await b.eval(`(async()=>{const csv=await (await fetch('data:text/csv,'+encodeURIComponent('Planning Authority,Dwellings rec\\nCarlow County Council,159'))).text();
    const dt=new DataTransfer(); dt.items.add(new File([csv],'dropped.csv',{type:'text/csv'}));
    window.dispatchEvent(new DragEvent('dragover',{dataTransfer:dt,bubbles:true,cancelable:true}));
    window.dispatchEvent(new DragEvent('drop',{dataTransfer:dt,bubbles:true,cancelable:true}));})()`);
  await b.waitFor(`document.querySelectorAll('.review tbody tr').length===1`, "dropped file opened");
  ok((await b.eval(`document.querySelector('.review .bar').innerText`)).includes("dropped.csv"), "dropping a file anywhere opens it");
  await fresh(A);
  await open("real.csv");
  await b.waitFor(`document.querySelectorAll('.review tbody tr').length>0 && /0 errors/.test(document.querySelector('.review .bar').innerText)`, "real table checked");
  let t = await bar();
  ok(/0 errors/.test(t) && /0 warnings/.test(t), "real table: 0 errors, 0 warnings", t);
  ok(await b.eval(`document.querySelectorAll('.review tbody tr').length`) === 32, "real table: 32 rows shown");
  let ex = await exportState();
  ok(ex.length === 2 && ex.every((x) => !x.disabled), "real table: both export buttons enabled", JSON.stringify(ex));
  await b.eval(`window.__dl=[]; HTMLAnchorElement.prototype.click=function(){window.__dl.push(this.download)}; URL.createObjectURL=()=>'blob:x'; 0`);
  await clickText(".review .bar button", "Export CSV");
  await b.waitFor(`window.__dl.length===1`, "export download");
  ok((await b.eval(`window.__dl[0]`)).endsWith(".csv"), "export CSV triggers a download named *.csv", await b.eval(`window.__dl[0]`));
  ok(await b.eval(`document.querySelectorAll('.review section[aria-label="Heading mapping"] li').length`) <= 2, "real table: the heading strip shows only what needs attention by default");
  const align = await b.eval(`(()=>{const td=[...document.querySelectorAll('.review tbody tr:first-child td')].find(x=>x.className.includes('num')); return td? getComputedStyle(td).textAlign : 'none'})()`);
  ok(align === "right", "numbers are right-aligned", align);
  ok((await b.eval(`document.querySelector('.legend')?.innerText ?? ''`)).includes("repaired"), "a key explains the cell marks");
  ok(await b.eval(`(()=>{const p=[...document.querySelectorAll('.review .bar button')]; const o=p.find(x=>x.innerText.includes('Open another')); const e=p.find(x=>x.innerText.includes('Export CSV')); return !!o && !!e && getComputedStyle(e).backgroundColor!==getComputedStyle(o).backgroundColor})()`), "after loading, Export CSV is the solid action and Open is secondary");
  await b.shot(`${SHOTS}/01-real-clean.png`);
  await clickText(".review .link", "Show all");
  ok(await b.eval(`document.querySelectorAll('.review section[aria-label="Heading mapping"] li').length`) === 23, "real table: Show all lists all 23 headings");
  await clickText(".review .link", "Show only");

  // 2. look-alike digit: repaired, flagged, fixable
  await fresh(A);
  await open("lookalike.csv");
  await b.waitFor(`/1 warning/.test(document.querySelector('.review .bar')?.innerText ?? '')`, "repair warning");
  ok(await b.eval(`document.querySelectorAll('.review td.tone-warning').length`) === 1, "look-alike: exactly one cell marked repaired");
  ok((await b.eval(`document.querySelector('.review td.tone-warning').innerText`)).includes("↻"), "look-alike: the repaired cell has a glyph, not only a colour");
  await b.eval(`document.querySelector('.review td.tone-warning button').click()`);
  await b.waitFor(`document.querySelector('.selection')?.innerText.includes('repaired')`, "selected cell is described under the table");
  ok(true, "look-alike: selecting the cell says why it was flagged");
  await b.press("Enter");
  await b.waitFor(`document.querySelector('.review td input.edit')`, "inline editor");
  await b.shot(`${SHOTS}/02-editing-a-cell.png`);
  await b.eval(`document.querySelector('.review td input.edit').select()`);
  await b.type("0");
  await b.press("Enter");
  await b.waitFor(`/0 warnings/.test(document.querySelector('.review .bar').innerText)`, "warning cleared after fix");
  ok(true, "look-alike: editing the cell in place re-runs the check and clears the warning");

  // 3. fuzzy heading: confirm it
  await fresh(A);
  await open("fuzzy.csv");
  await b.waitFor(`document.body.innerText.includes('to confirm')`, "fuzzy heading flagged");
  ok((await b.eval(`document.body.innerText`)).includes("1 to confirm"), "fuzzy: one heading to confirm");
  await b.shot(`${SHOTS}/03-fuzzy-heading.png`);
  await clickText("button", "Confirm");
  await b.waitFor(`!document.body.innerText.includes('to confirm')`, "confirmed");
  await b.waitFor(`/0 warnings/.test(document.querySelector('.review .bar').innerText)`, "warning gone");
  ok(true, "fuzzy: Confirm pins the heading and the warning clears");

  // 4. two unreadable cells: errors block export
  await fresh(A);
  await open("two_unreadable.csv");
  await b.waitFor(`/2 errors/.test(document.querySelector('.review .bar')?.innerText ?? '')`, "two errors");
  ex = await exportState();
  ok(ex.every((x) => x.disabled) && ex.every((x) => /Fix the 2 error/.test(x.title)), "two unreadable: export disabled and says why", JSON.stringify(ex));
  ok(await b.eval(`document.querySelectorAll('.review td.tone-danger').length`) === 2, "two unreadable: both cells marked");
  await clickText("button", "Next issue");
  await b.waitFor(`document.querySelector('.selection')?.innerText.includes('Row')`, "next issue selects its cell");
  const first = await b.eval(`document.querySelector('.selection').innerText`);
  await clickText("button", "Next issue");
  await new Promise((r) => setTimeout(r, 200));
  const second = await b.eval(`document.querySelector('.selection').innerText`);
  ok(first !== second, "Next issue moves to a different cell each time", first + " / " + second);
  await b.shot(`${SHOTS}/04-errors-block-export.png`);

  // 5. no header: raw table still shown
  await fresh(A);
  await open("no_header.csv");
  await b.waitFor(`document.querySelector('[role=alert]')`, "alert");
  ok((await b.eval(`document.querySelector('[role=alert]').innerText`)).includes("no header row"), "no header: clear message in a kit-ui notice");
  ok(await b.eval(`document.querySelectorAll('.review tbody tr').length`) === 1, "no header: the raw table is still shown");

  // 6. scans through the real ocrkit
  for (const f of ["t11_degraded.jpg", "t11p-1.png"]) {
    await fresh(A);
    ok((await b.eval(`document.querySelector('input[type=file]').accept`)).includes(".png"), "ocrkit present: file picker accepts images");
    await open(f);
    await b.waitFor(`/\\d+ errors?/.test(document.querySelector('.review .bar')?.innerText ?? '') || document.querySelector('[role=alert]')`, f + " read", 60000);
    t = await bar();
    ok(/ocrkit/.test(t) && await b.eval(`document.querySelectorAll('.review tbody tr').length`) === 14, `scan ${f}: 14 rows read through ocrkit`, t + " rows=" + await b.eval(`document.querySelectorAll('.review tbody tr').length`));
    ok(/0 errors/.test(t), `scan ${f}: 0 errors`, t);
    if (f.endsWith(".jpg")) await b.shot(`${SHOTS}/05-scan-degraded.png`);
  }

  // 7. no ocrkit
  await fresh(B);
  t = await b.eval(`document.body.innerText`);
  ok(/ocrkit, which was not found/.test(t), "no ocrkit: the empty state says why scans are unavailable");
  ok(!(await b.eval(`document.querySelector('input[type=file]').accept`)).includes(".png"), "no ocrkit: file picker offers only CSV");

  // 8. themes and package tab
  await fresh(A);
  await open("real.csv");
  await b.waitFor(`document.querySelectorAll('.review tbody tr').length>0`, "table");
  const isDark = () => b.eval(`document.documentElement.classList.contains('dark')`);
  const before = await isDark();
  let after = before, clicks = 0;
  for (; clicks < 3 && after === before; clicks++) {
    await b.eval(`document.querySelector('header button[aria-label^="Change theme"]').click()`);
    await new Promise((r) => setTimeout(r, 300));
    after = await isDark();
  }
  ok(before !== after, `theme toggle cycles to a different theme (${clicks} click(s))`, `before=${before} after=${after}`);
  await b.shot(`${SHOTS}/06-${after ? "dark" : "light"}.png`);
  await clickText("header button, header [role=tab]", "Package");
  await b.waitFor(`document.body.innerText.includes('Checks deliberately not made')`, "package tab");
  const pkg = await b.eval(`document.body.innerText`);
  ok(pkg.includes("national-total-equals-sum") && pkg.includes("received-sum"), "package tab: lists rules and the checks not made");
  await b.shot(`${SHOTS}/07-package-tab.png`);

  // 9. discard prompt
  await clickText("header button, header [role=tab]", "Check");
  await fresh(A);
  await open("lookalike.csv");
  await b.waitFor(`document.querySelector('.review td.tone-warning')`, "table");
  await b.eval(`document.querySelector('.review td.tone-warning button').click()`);
  await b.press("Enter");
  await b.eval(`document.querySelector('.review td input.edit').select()`);
  await b.type("7");
  await b.press("Enter");
  await b.waitFor(`/\\d+ warnings?/.test(document.querySelector('.review .bar').innerText)`, "edit applied");
  await open("real.csv");
  await b.waitFor(`document.body.innerText.includes('Discard your edits?')`, "discard prompt");
  ok(true, "editing then opening another file asks before discarding");
  await clickText("button", "Keep editing");
  await b.waitFor(`!document.body.innerText.includes('Discard your edits?')`, "prompt closed");

  // 10. editing the table
  const R = ".review";
  const cellText = (r, c) => b.eval(`document.querySelector('${R} button[data-r="${r}"][data-c="${c}"] .text')?.innerText ?? null`);
  const focused = () => b.eval(`(()=>{const e=document.activeElement; return e&&e.dataset? e.dataset.r+','+e.dataset.c : ''})()`);
  const rowCount = () => b.eval(`document.querySelectorAll('${R} tbody tr').length`);
  const barText = () => b.eval(`document.querySelector('${R} .bar').innerText`);
  await fresh(A);
  await b.eval(`window.__blobs=[]; window.__dl=[]; HTMLAnchorElement.prototype.click=function(){window.__dl.push(this.download)}; URL.createObjectURL=(x)=>{window.__blobs.push(x); return 'blob:x'}; 0`);
  await open("real.csv");
  await b.waitFor(`document.querySelectorAll('${R} tbody tr').length===32 && /0 errors/.test(document.querySelector('${R} .bar').innerText)`, "table");
  ok((await cellText(0, 2)) === "159", "editing: Carlow dwellings starts at 159");
  await b.eval(`document.querySelector('${R} button[data-r="0"][data-c="2"]').click()`);
  // typing a character starts an edit that replaces the cell
  await b.press("9", { text: "9" });
  ok(await b.eval(`document.querySelector('${R} td input.edit')?.value`) === "9", "editing: typing on a selected cell starts an edit with that character");
  await b.type("9");
  await b.press("Enter");
  ok((await cellText(0, 2)) === "99", "editing: Enter saves the new value");
  ok((await focused()) === "1,2", "editing: Enter moves down to the next row", await focused());
  await b.waitFor(`/1 error/.test(document.querySelector('${R} .bar').innerText)`, "re-check after edit");
  ok(true, "editing: the check re-runs and finds the sum no longer adds up");
  // undo and redo, by keyboard and by button
  await b.press("z", { ctrl: true });
  await b.waitFor(`/0 errors/.test(document.querySelector('${R} .bar').innerText)`, "undone");
  ok((await cellText(0, 2)) === "159", "editing: Ctrl+Z restores the value and the clean result");
  await clickText(`${R} .bar button`, "Redo");
  await b.waitFor(`/1 error/.test(document.querySelector('${R} .bar').innerText)`, "redone");
  ok((await cellText(0, 2)) === "99", "editing: the Redo button re-applies it");
  await b.shot(`${SHOTS}/08-edited-table.png`);
  // download as edited works even while the table has errors
  const dlState = await b.eval(`[...document.querySelectorAll('${R} .bar button')].find(x=>x.innerText.includes('Download as edited'))?.disabled`);
  ok(dlState === false, "download as edited: available while errors remain");
  await clickText(`${R} .bar button`, "Download as edited");
  await b.waitFor(`window.__blobs.length>0`, "edited file");
  const edited = await b.eval(`window.__blobs[window.__blobs.length-1].text()`);
  const bom = await b.eval(`window.__blobs[window.__blobs.length-1].arrayBuffer().then(a=>Array.from(new Uint8Array(a).slice(0,3)).join())`);
  ok(bom === "239,187,191" && edited.includes("Planning.Authority") && edited.includes("Carlow County Council,99,") , "download as edited: the CSV holds the edited value", edited.slice(0, 120));
  ok((await b.eval(`window.__dl[window.__dl.length-1]`)) === "real-edited.csv", "download as edited: named <file>-edited.csv");
  await clickText(`${R} .bar button`, "Undo");
  await b.waitFor(`/0 errors/.test(document.querySelector('${R} .bar').innerText)`, "undone via button");
  // escape cancels
  await b.eval(`document.querySelector('${R} button[data-r="0"][data-c="2"]').focus()`);
  await b.press("Enter");
  await b.eval(`document.querySelector('${R} td input.edit').select()`);
  await b.type("5");
  await b.press("Escape");
  ok((await cellText(0, 2)) === "159" && !(await b.eval(`!!document.querySelector('${R} td input.edit')`)), "editing: Esc cancels and leaves the value alone");
  // tab moves right
  await b.press("Enter");
  await b.eval(`document.querySelector('${R} td input.edit').select()`);
  await b.type("160");
  await b.press("Tab");
  ok((await focused()) === "0,3" && (await cellText(0, 2)) === "160", "editing: Tab saves and moves right", await focused());
  await b.press("z", { ctrl: true });
  // arrows and delete
  await b.eval(`document.querySelector('${R} button[data-r="0"][data-c="2"]').focus()`);
  await b.press("ArrowDown"); await b.press("ArrowRight");
  ok((await focused()) === "1,3", "editing: arrow keys move between cells", await focused());
  await b.press("Delete");
  ok((await cellText(1, 3)) === "", "editing: Delete clears the cell");
  await b.press("z", { ctrl: true });
  ok((await cellText(1, 3)) === "31", "editing: undo brings the cleared value back", String(await cellText(1, 3)));
  // paste from a spreadsheet
  await b.eval(`document.querySelector('${R} button[data-r="0"][data-c="2"]').focus()`);
  await b.eval(`(()=>{const dt=new DataTransfer(); dt.setData('text/plain','1\\t2\\n3\\t4'); document.activeElement.dispatchEvent(new ClipboardEvent('paste',{clipboardData:dt,bubbles:true,cancelable:true}))})()`);
  await new Promise((r) => setTimeout(r, 200));
  const pasted = [await cellText(0, 2), await cellText(0, 3), await cellText(1, 2), await cellText(1, 3)].join(",");
  ok(pasted === "1,2,3,4", "editing: pasting a block fills the cells from the selected one", pasted);
  await b.press("z", { ctrl: true });
  ok((await cellText(0, 2)) === "159", "editing: one undo reverses the whole paste");
  // delete and add rows
  ok((await rowCount()) === 32, "rows: 32 to start");
  await b.eval(`document.querySelector('${R} button[aria-label="Delete row 2"]').click()`);
  await b.waitFor(`document.querySelectorAll('${R} tbody tr').length===31`, "row deleted");
  ok(!(await b.eval(`document.querySelector('${R} tbody').innerText.includes('Carlow County Council')`)), "rows: the deleted row is gone");
  await clickText(`${R} .foot button`, "Add row");
  await b.waitFor(`document.querySelectorAll('${R} tbody tr').length===32`, "row added");
  ok((await b.eval(`document.querySelector('${R} tbody tr:last-child td:nth-child(3) .text').innerText`)) === "", "rows: Add row appends a blank row");
  await b.press("z", { ctrl: true }); await b.press("z", { ctrl: true });
  await b.waitFor(`document.querySelectorAll('${R} tbody tr').length===32 && document.querySelector('${R} tbody').innerText.includes('Carlow County Council')`, "undo of row changes");
  ok(true, "rows: two undos put the table back");
  await b.waitFor(`/0 errors/.test(document.querySelector('${R} .bar').innerText)`, "clean again");

  // heading edit fixes a misread heading
  await fresh(A);
  await open("fuzzy.csv");
  await b.waitFor(`document.body.innerText.includes('1 to confirm')`, "fuzzy");
  await b.eval(`document.querySelector('${R} thead button.h[aria-label*="Dwelings"]').dispatchEvent(new MouseEvent('dblclick',{bubbles:true}))`);
  await b.waitFor(`document.querySelector('${R} thead input.edit')`, "heading editor");
  await b.eval(`document.querySelector('${R} thead input.edit').select()`);
  await b.type("Dwellings");
  await b.press("Enter");
  await b.waitFor(`!document.body.innerText.includes('to confirm')`, "heading fixed");
  ok(true, "headings: editing a misread heading re-maps it with nothing left to confirm");
} catch (e) {
  console.log("FAIL  harness error: " + e.message); fails++;
  try { await b.shot(`${SHOTS}/zz-failure.png`); } catch {}
}
const errs = b.errors.filter((e) => !/favicon/.test(e));
ok(errs.length === 0, "no console errors or exceptions in the page", errs.join(" | ").slice(0, 400));
await b.close();
console.log(fails ? `\n${fails} FAILED` : "\nall passed");
process.exit(fails ? 1 : 0);
