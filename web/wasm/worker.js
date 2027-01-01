// Runs the checker (meitheal.wasm) off the main thread and answers the
// requests that loader.js passes on. Messages in: {id, method, path, type, body}.
// Messages out: {progress}, {ready}, {fatal}, or {id, status, headers, body}.
"use strict";
const version = self.location.search; // ?v=..., so a cached file never meets a newer one
const here = (name) => new URL(name + version, self.location.href).href;

async function load() {
  if (typeof WebAssembly !== "object") throw new Error("WebAssembly is switched off or not supported");
  if (typeof DecompressionStream !== "function") throw new Error("this browser is too old");
  importScripts(here("wasm_exec.js"));
  const res = await fetch(here("meitheal.wasm.gz"));
  if (!res.ok) throw new Error(`meitheal.wasm.gz: HTTP ${res.status}`);

  const total = Number(res.headers.get("Content-Length")) || 0;
  let got = 0;
  const reader = res.body.getReader();
  const chunks = [];
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    got += value.length;
    if (total) postMessage({ progress: Math.min(1, got / total) });
  }
  let blob = new Blob(chunks);
  // Some hosts mark .gz files as compressed in transit, and the browser has then
  // already unpacked them.
  const head = new Uint8Array(await blob.slice(0, 2).arrayBuffer());
  if (head[0] === 0x1f && head[1] === 0x8b) {
    blob = await new Response(blob.stream().pipeThrough(new DecompressionStream("gzip"))).blob();
  }
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(await blob.arrayBuffer(), go.importObject);

  // Everything is loaded. From here on the checker sees people's files, so take
  // away every way this worker has to reach the network.
  for (const name of ["fetch", "XMLHttpRequest", "WebSocket", "EventSource", "WebTransport", "importScripts"]) {
    Object.defineProperty(self, name, { value: undefined, writable: false, configurable: false });
  }

  const stopped = go.run(instance); // runs up to the point where main waits for calls
  stopped.then(() => postMessage({ fatal: "the checker stopped" }), (e) => postMessage({ fatal: String(e) }));
  if (typeof self.meithealCall !== "function") throw new Error("the checker did not start");
}

self.onmessage = async ({ data: { id, method, path, type, body } }) => {
  try {
    const res = await self.meithealCall(method, path, type, new Uint8Array(body));
    postMessage({ id, status: res.status, headers: res.headers, body: res.body }, [res.body.buffer]);
  } catch (e) {
    postMessage({ fatal: String(e) });
  }
};

load().then(() => postMessage({ ready: true }), (e) => postMessage({ fatal: e.message || String(e) }));
