// Lets the web UI run without a server. The UI calls fetch("/api/...") as it does
// under `meitheal serve`; here those calls go to a Web Worker running the same Go
// code as WebAssembly. Nothing else is intercepted, and nothing is uploaded.
"use strict";
(() => {
  const script = new URL(document.currentScript.src);
  const waiting = new Map(); // request id -> {resolve, reject}
  let nextId = 0;
  let failure = ""; // what the page's top bar says once the checker cannot run
  const notRunning = new Error("The checker is not running: see the message at the top of this page.");
  let worker = null;
  let settle;
  const ready = new Promise((resolve, reject) => (settle = { resolve, reject }));
  ready.catch(() => {}); // each request reports it; an unused promise must not

  const status = () => document.getElementById("checker-status");

  function fail(reason) {
    if (failure) return;
    failure = `The checker could not run in this browser (${reason}). Reload the page to try again. If that does not help, use a current version of Edge, Chrome, Firefox or Safari, or ask your IT team whether WebAssembly is blocked.`;
    settle.reject(notRunning);
    for (const w of waiting.values()) w.reject(notRunning);
    waiting.clear();
    worker?.terminate();
    showFailure();
  }

  function showFailure() {
    const el = status();
    if (!failure || !el) return;
    el.setAttribute("role", "alert");
    el.textContent = failure;
    el.className = "failed";
    el.hidden = false;
  }

  function onMessage({ data }) {
    if (data.fatal) return fail(data.fatal);
    if (data.ready) {
      settle.resolve();
      const el = status();
      if (el) el.hidden = true;
      return;
    }
    if (data.progress !== undefined) {
      const el = status();
      if (el) el.textContent = data.progress < 1 ? `Loading the checker… ${Math.floor(data.progress * 100)}%` : "Starting the checker…";
      return;
    }
    const w = waiting.get(data.id);
    waiting.delete(data.id);
    w?.resolve(new Response(data.body, { status: data.status, headers: data.headers }));
  }

  try {
    worker = new Worker(new URL("worker.js" + script.search, script));
    worker.onmessage = onMessage;
    worker.onerror = (e) => { e.preventDefault(); fail(e.message || "its files could not be loaded"); };
  } catch (e) {
    fail(e.message);
  }

  async function callWorker(request) {
    await ready;
    const body = await request.arrayBuffer();
    if (failure) throw notRunning;
    const url = new URL(request.url);
    return new Promise((resolve, reject) => {
      const id = nextId++;
      waiting.set(id, { resolve, reject });
      worker.postMessage({ id, method: request.method, path: url.pathname + url.search, type: request.headers.get("Content-Type") ?? "", body }, [body]);
    });
  }

  const network = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, location.href);
    if (url.origin === location.origin && url.pathname.startsWith("/api/")) return callWorker(new Request(input, init));
    return network(input, init);
  };
  // A failure can come before the page has been parsed.
  document.addEventListener("DOMContentLoaded", showFailure);
})();
