// Minimal Chrome DevTools Protocol driver (Node 24 global WebSocket). Verification harness only.
import { spawn } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export async function launch(port) {
  const dir = mkdtempSync(join(tmpdir(), "chrome-e2e-"));
  const proc = spawn(process.env.CHROME ?? "google-chrome", ["--headless=new", "--disable-gpu", "--no-sandbox", `--remote-debugging-port=${port}`, `--user-data-dir=${dir}`, "--window-size=1400,900", "about:blank"], { stdio: "ignore" });
  for (let i = 0; i < 50; i++) {
    try { const r = await fetch(`http://127.0.0.1:${port}/json/version`); if (r.ok) break; } catch {}
    await new Promise((r) => setTimeout(r, 200));
  }
  const targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
  const page = targets.find((t) => t.type === "page");
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  let id = 0; const pending = new Map(); const errors = []; const listeners = [];
  ws.onmessage = (m) => {
    const msg = JSON.parse(m.data);
    if (msg.id && pending.has(msg.id)) { const { res, rej } = pending.get(msg.id); pending.delete(msg.id); msg.error ? rej(new Error(msg.error.message)) : res(msg.result); }
    else if (msg.method) {
      if (msg.method === "Runtime.exceptionThrown") errors.push(msg.params.exceptionDetails.exception?.description ?? msg.params.exceptionDetails.text);
      if (msg.method === "Runtime.consoleAPICalled" && msg.params.type === "error") errors.push("console.error: " + msg.params.args.map((a) => a.value ?? a.description).join(" "));
      listeners.forEach((l) => l(msg));
    }
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pending.set(i, { res, rej }); ws.send(JSON.stringify({ id: i, method, params })); });
  await send("Page.enable"); await send("Runtime.enable"); await send("DOM.enable");
  await send("Emulation.setDeviceMetricsOverride", { width: 1400, height: 900, deviceScaleFactor: 1, mobile: false });
  const api = {
    errors,
    async goto(url) { const loaded = new Promise((r) => { const l = (m) => { if (m.method === "Page.loadEventFired") r(); }; listeners.push(l); }); await send("Page.navigate", { url }); await loaded; await new Promise((r) => setTimeout(r, 400)); },
    async eval(expr) { const r = await send("Runtime.evaluate", { expression: expr, returnByValue: true, awaitPromise: true }); if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? "eval failed"); return r.result.value; },
    async waitFor(expr, what, ms = 30000) { const t = Date.now(); while (Date.now() - t < ms) { try { if (await api.eval(expr)) return; } catch {} await new Promise((r) => setTimeout(r, 150)); } throw new Error("timed out waiting for " + what); },
    async upload(path) { const { root } = await send("DOM.getDocument"); const { nodeId } = await send("DOM.querySelector", { nodeId: root.nodeId, selector: "input[type=file]" }); await send("DOM.setFileInputFiles", { files: [path], nodeId }); },
    async shot(path) { const r = await send("Page.captureScreenshot", { format: "png" }); writeFileSync(path, Buffer.from(r.data, "base64")); },
    // A real key press (keydown + keyup). `text` is what a printable key types.
    async press(key, { text, ctrl = false, shift = false } = {}) {
      const codes = { Enter: 13, Tab: 9, Escape: 27, Delete: 46, Backspace: 8, ArrowUp: 38, ArrowDown: 40, ArrowLeft: 37, ArrowRight: 39, F2: 113 };
      const vk = codes[key] ?? (key.length === 1 ? key.toUpperCase().charCodeAt(0) : 0);
      const modifiers = (ctrl ? 2 : 0) | (shift ? 8 : 0);
      await send("Input.dispatchKeyEvent", { type: text ? "keyDown" : "rawKeyDown", key, text, windowsVirtualKeyCode: vk, modifiers });
      await send("Input.dispatchKeyEvent", { type: "keyUp", key, windowsVirtualKeyCode: vk, modifiers });
      await new Promise((r) => setTimeout(r, 60));
    },
    async type(text) { await send("Input.insertText", { text }); await new Promise((r) => setTimeout(r, 60)); },
    async close() { try { ws.close(); } catch {} proc.kill("SIGTERM"); },
  };
  return api;
}
