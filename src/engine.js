// Bridge to the Go/WebAssembly engine (public/engine.wasm, built from cmd/wasm).
//
// The Go runtime registers these JSON-string functions on globalThis:
//   initReferenceData(plantsJson, munsellJson, subregionsJson)
//   searchPlants(query, region, limit)
//   evaluateWetlandSheet(stateJson)
//   applyToggle(stateJson, actionJson)
//   getCatalog()
// Every function returns JSON; a failure comes back as {"error": "..."}.
//   exportXlsm(stateJson, templateBytes), exportPdf(stateJson, layoutJson)
// return { bytes: Uint8Array, warnings } or { error }.

import { useEffect, useState } from 'react';

const BASE = import.meta.env.BASE_URL || '/';
const url = (p) => `${BASE}${p}`;

let loading = null;
let catalog = null;

function call(name, ...args) {
  const fn = globalThis[name];
  if (typeof fn !== 'function') throw new Error(`Engine function ${name} is not available`);
  const out = JSON.parse(fn(...args));
  if (out && typeof out === 'object' && !Array.isArray(out) && out.error) {
    throw new Error(out.error);
  }
  return out;
}

async function instantiate(go) {
  const res = await fetch(url('engine.wasm'));
  if (!res.ok) throw new Error(`engine.wasm: HTTP ${res.status}`);
  if (WebAssembly.instantiateStreaming && res.headers.get('content-type')?.includes('application/wasm')) {
    return WebAssembly.instantiateStreaming(res, go.importObject);
  }
  // Some static hosts serve .wasm with the wrong MIME type.
  return WebAssembly.instantiate(await res.arrayBuffer(), go.importObject);
}

async function fetchText(path) {
  const res = await fetch(url(path));
  if (!res.ok) throw new Error(`${path}: HTTP ${res.status}`);
  return res.text();
}

function waitForReady() {
  if (globalThis.wasmEngineReady) return Promise.resolve();
  return new Promise((resolve) => {
    globalThis.onWasmEngineReady = resolve;
  });
}

/** Loads the wasm engine and reference data once. Resolves to the catalog. */
export function loadEngine() {
  if (loading) return loading;
  loading = (async () => {
    if (typeof globalThis.Go !== 'function') {
      throw new Error('wasm_exec.js did not load (run scripts/build_wasm.sh)');
    }
    const go = new globalThis.Go();
    const [{ instance }, plants, munsell, subregions] = await Promise.all([
      instantiate(go),
      fetchText('data/plants.json'),
      fetchText('data/munsell.json'),
      fetchText('data/subregions.json'),
    ]);
    const ready = waitForReady();
    go.run(instance); // resolves only when the Go program exits; it never does
    await ready;
    call('initReferenceData', plants, munsell, subregions);
    catalog = call('getCatalog');
    return catalog;
  })();
  loading.catch(() => {
    loading = null; // allow a retry
  });
  return loading;
}

export const getCatalog = () => catalog;

/** Evaluates the whole data sheet: { region, veg, soil, hydro, determination, soilRemarks, soilRemarksChanged, warnings }. */
export function evaluate(state) {
  return call('evaluateWetlandSheet', JSON.stringify(state));
}

/** Plant search: [{ name, common, status, ncne, ncgl, sel }]. */
export function searchPlants(query, region, limit = 30) {
  return call('searchPlants', query || '', region || '', limit);
}

/**
 * Applies a checkbox tap with its linked effects.
 * action = { page: 'hydrology' | 'soil' | 'vegetation', key, op: 'toggle' | 'reset' }
 * Returns { hydrologyOverrides, soilOverrides, vegetation: {rapidTest, ...}, warnings }.
 */
export function applyToggle(state, action) {
  return call('applyToggle', JSON.stringify(state), JSON.stringify(action));
}

async function exportFile(name, state, resource) {
  const out = globalThis[name](JSON.stringify(state), resource);
  if (out.error) throw new Error(out.error);
  return out;
}

/** The official USACE workbook, filled in: { bytes, warnings }. */
export async function exportXlsm(state) {
  const res = await fetch(url('form-template.xlsm'));
  if (!res.ok) throw new Error(`form-template.xlsm: HTTP ${res.status}`);
  return exportFile('exportXlsm', state, new Uint8Array(await res.arrayBuffer()));
}

/** The printed form as a PDF: { bytes, warnings }. */
export async function exportPdf(state) {
  return exportFile('exportPdf', state, await fetchText('data/form_layout.json'));
}

/** React hook: { status: 'loading' | 'ready' | 'error', error, catalog, retry }. */
export function useEngine() {
  const [st, setSt] = useState(() =>
    catalog ? { status: 'ready', error: null, catalog } : { status: 'loading', error: null, catalog: null }
  );
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (catalog) return undefined;
    let alive = true;
    setSt({ status: 'loading', error: null, catalog: null });
    loadEngine().then(
      (c) => alive && setSt({ status: 'ready', error: null, catalog: c }),
      (err) => alive && setSt({ status: 'error', error: err, catalog: null })
    );
    return () => {
      alive = false;
    };
  }, [attempt]);
  return { ...st, retry: () => setAttempt((n) => n + 1) };
}
