// Smoke test for public/engine.wasm under Node 22: loads the real reference data,
// searches the plant list and evaluates the sample wetland sheet.
// Usage: node scripts/wasm_smoke.mjs   (after scripts/build_wasm.sh)
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import assert from 'node:assert/strict';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const pub = (p) => join(root, 'public', p);

// wasm_exec.js defines globalThis.Go.
await import(pub('wasm_exec.js'));
const go = new globalThis.Go();
const ready = new Promise((resolve) => (globalThis.onWasmEngineReady = resolve));
const { instance } = await WebAssembly.instantiate(await readFile(pub('engine.wasm')), go.importObject);
go.run(instance);
await ready;

const call = (name, ...args) => {
  const out = JSON.parse(globalThis[name](...args));
  if (out && out.error) throw new Error(`${name}: ${out.error}`);
  return out;
};

const [plants, munsell, subregions] = await Promise.all(
  ['plants', 'munsell', 'subregions'].map((n) => readFile(pub(`data/${n}.json`), 'utf8'))
);
const init = call('initReferenceData', plants, munsell, subregions);
console.log('counts', init.counts);

const hits = call('searchPlants', 'acer rub', 'NCNE', 5);
const acer = hits.find((h) => h.name === 'Acer rubrum');
assert.ok(acer, 'Acer rubrum found');
assert.equal(acer.status, 'FAC');
console.log('searchPlants ok:', hits.map((h) => `${h.name} ${h.status}`).join(', '));

const catalog = call('getCatalog');
assert.equal(catalog.subregions.length, 32);
assert.equal(catalog.colors.length, 436);

// Small forested-wetland sheet: depleted matrix (F3), FACW/OBL dominants, water table at 8 in.
const sheet = {
  site: { state: 'MA', subregion: 'LRR R, MLRA 144A' },
  overrides: {},
  hydrology: {
    surfaceWaterPresent: 'No', waterTablePresent: 'Yes', waterTableDepth: '8',
    saturationPresent: 'Yes', saturationDepth: '4', indicatorOverrides: {},
  },
  vegetation: {
    entries: {
      tree: [{ id: 't1', species: 'Acer rubrum', cover: '60' }, { id: 't2', species: 'Fraxinus pennsylvanica', cover: '20' }],
      sapling: [],
      herb: [{ id: 'h1', species: 'Onoclea sensibilis', cover: '40' }],
      vine: [],
    },
  },
  soil: {
    layers: [
      { id: 'l1', depthStart: '0', depthEnd: '4', matrixColor: '10YR 2/1', matrixPct: '100', texture: 'Loamy/Clayey', redoxFeatures: [] },
      {
        id: 'l2', depthStart: '4', depthEnd: '16', matrixColor: '10YR 5/2', matrixPct: '85', texture: 'Loamy/Clayey',
        redoxFeatures: [{ id: 'r1', color: '7.5YR 5/6', pct: '15', type: 'C', location: 'M' }],
      },
    ],
    indicatorOverrides: {},
  },
};
const res = call('evaluateWetlandSheet', JSON.stringify(sheet));
console.log('determination', res.determination);
console.log('soil indicators', Object.entries(res.soil.resolvedIndicators).filter(([, v]) => v).map(([k, v]) => `${k}=${v}`).join(' '));
console.log('hydrology', Object.entries(res.hydro.resolved).filter(([, v]) => v).map(([k, v]) => `${k}=${v}`).join(' '));
assert.equal(res.region, 'NCNE');
assert.equal(res.soil.resolvedIndicators.F3, 'X', 'F3 depleted matrix');
assert.equal(res.hydro.resolved.A2, 'X', 'A2 high water table');
assert.equal(res.veg.dominanceTestPassed, true, 'dominance test');
assert.equal(res.determination.wetlandStatus, 'Yes');

for (const [name, resource, magic] of [
  ['exportXlsm', new Uint8Array(await readFile(pub('form-template.xlsm'))), 'PK'],
  ['exportPdf', await readFile(pub('data/form_layout.json'), 'utf8'), '%PDF-'],
]) {
  const t0 = performance.now();
  const out = globalThis[name](JSON.stringify(sheet), resource);
  assert.equal(out.error, undefined, `${name}: ${out.error}`);
  assert.deepEqual(out.warnings, []);
  assert.equal(Buffer.from(out.bytes.slice(0, magic.length)).toString('latin1'), magic);
  console.log(`${name} ok: ${out.bytes.length} bytes in ${Math.round(performance.now() - t0)} ms`);
}
console.log('wasm smoke test passed');
process.exit(0);
