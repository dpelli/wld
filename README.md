# Wetland Determination Data Sheet (NCNE): offline PWA

An offline web app for the **USACE Wetland Determination Data Sheet, Northcentral and Northeast Region** (ENG FORM 6116-8, NCNE Regional Supplement v2.0). It is deployed at **https://wetland.anonie.us** and can be installed on a phone's home screen. After the first visit it runs fully offline.

- **UI:** React + Tailwind (`src/App.jsx`).
- **Calculations:** every domain calculation, lookup and validation rule is written in **Go** and compiled to **WebAssembly** (`public/engine.wasm`). This covers:
  - the 50/20 dominance rule, Dominance Test, Prevalence Index and Rapid Test;
  - Munsell contrast and the hydric soil indicators with their LRR/MLRA rules;
  - hydrology indicators, gates, linked checkboxes and the summary of findings.
- **Reference data:** extracted from the Automated Data Sheet workbook `reference/3031.xlsm` (ADS v1.35) into `public/data/*.json`:
  - the plant list (about 22k names with NCNE/NCGL statuses);
  - the Master Soil List (436 Munsell colors) and the contrast table;
  - the subregions and the per-indicator eligibility rules.

## Prerequisites

| Tool | Version | Used for |
|---|---|---|
| Go | ≥ 1.24 (see `go.mod`) | engine, tests, `engine.wasm` |
| Node.js | 22 LTS (see `.nvmrc`) | Vite build, PWA, smoke test |
| Python | ≥ 3.9 with `openpyxl` | only to re-extract reference data |

## Commands

```sh
npm install            # once
npm run dev            # builds engine.wasm, then starts the Vite dev server
npm run build          # engine.wasm + production build in dist/
npm run preview        # serve dist/ locally (test install/offline here)

go test ./...          # engine unit tests (or: make test, which also runs go vet)
npm run build:wasm     # only rebuild public/engine.wasm + public/wasm_exec.js
npm run smoke          # load engine.wasm in Node with the real data and check a sample sheet
```

`scripts/build_wasm.sh` runs `GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o public/engine.wasm ./cmd/wasm`. It then copies `wasm_exec.js` from the installed Go toolchain (`$(go env GOROOT)/lib/wasm/`, or `misc/wasm/` before Go 1.24). The JS glue always matches the Go version that built the wasm, so both files are build outputs and are not committed.

## Re-extracting the reference data

When a new ADS workbook is released, re-run the extraction:

```sh
python3 -m venv scripts/.venv
scripts/.venv/bin/pip install -r scripts/requirements.txt
cp ~/Downloads/3031.xlsm reference/3031.xlsm      # new workbook
npm run extract        # = scripts/.venv/bin/python scripts/extract_reference_data.py
go test ./...          # tests load the real JSON
git add public/data reference/3031.xlsm
```

The script reads values with `data_only=True`. It also reads the workbook a second time with formulas, but only to derive the LRR/MLRA eligibility rules from `Page 3!BO20:BQ33`. If the extraction no longer matches the expected layout, the self-checks fail and the script exits non-zero. The checks are: more than 20k plants, 436 colors, 384 contrast rows, 32 subregions, and every eligibility formula parsed.

The workbook locations are documented in `reference/3031_ADS_workbook_spec.md` and at the top of the script.

## Architecture

```
src/App.jsx  ──JSON──▶  src/engine.js  ──syscall/js──▶  engine.wasm (cmd/wasm → internal/engine)
   UI state                 loader                         initReferenceData(plants, munsell, subregions)
   (localStorage)                                          searchPlants(query, region, limit)
                                                           evaluateWetlandSheet(stateJson)
                                                           applyToggle(stateJson, actionJson)
                                                           getCatalog()
```

- **`internal/model`:** the sheet structures, which match the UI's JSON state exactly, plus the reference-data types.
- **`internal/engine`:**
  - `vegetation.go`: NCNE/NCGL region (Ohio by subregion), 50/20, DT, PI with the 80% rule, Rapid Test, FAC-Neutral.
  - `soil.go`, `soil_indicators.go`, `soil_combos.go`: the profile model and hydric soil indicators A1–A5, A10–A12, A16–A18, S1, S3–S9, S11, F1–F3, F6–F8, F10, F12, F19, F21 and F22. Also the combination blocks, C4 (reduced matrix) and the eligibility rules.
  - `hydrology.go`: indicator suggestions (A1–A3, B8, C1, C2, C4, C7, D3, D5).
  - `determination.go`: the BS24/BP29 gates, the summary, the reduced-matrix remark and the linked checkboxes (A4 ⇄ C1).
- **`cmd/wasm`:** the JS bindings. Every function takes and returns JSON strings, and returns `{"error": …}` instead of throwing.

The reference JSON is served from `public/data/` rather than embedded with `go:embed`. This keeps `engine.wasm` small, and the service worker caches both separately.

## Deploying (GitHub Pages)

`.github/workflows/deploy.yml` runs on every push to `main`. It runs the Go tests, builds the wasm and the site, checks `dist/`, and deploys it with `actions/deploy-pages`.

One-time setup:

1. In **Settings → Pages**, set **Source** to **GitHub Actions**.
2. Set the custom domain to `wetland.anonie.us` (`public/CNAME` is shipped in every build). Then enable **Enforce HTTPS** once the certificate is issued.
3. In DNS for `anonie.us`, add `CNAME wetland → <github-user>.github.io`.

CI installs with `npm ci`, so commit `package-lock.json` whenever dependencies change.

## Installing on a phone

- **iPhone/iPad (Safari):** open https://wetland.anonie.us, tap **Share**, then **Add to Home Screen**.
- **Android (Chrome):** open the site, then use the menu and choose **Install app** (or **Add to Home screen**).

Open the app once while online. The service worker then precaches the app shell, `engine.wasm`, `wasm_exec.js` and all reference data (about 2 MB of JSON), so the app works with no signal.

## Offline behaviour and updates

- Form data is saved automatically to `localStorage` on the device. Use **Export JSON** in the menu to keep a copy.
- The service worker uses `registerType: 'autoUpdate'`. A new deploy is downloaded in the background and takes effect on the next launch.

## Exporting a data sheet

The menu exports the current sampling point in three formats. All of them are made on the device and work offline.

- **Excel (USACE form):** the official ADS workbook (`.xlsm`), filled in. Its formulas stay live; a formula is replaced by a typed value only where you overrode the result in the app. Excel recalculates when the file opens, so a result covered by [Known workbook quirks](#known-workbook-quirks) can differ from the app. Excel may ask to enable macros. They are the workbook's own, and are needed only for its double-click checkboxes and pop-up help.
- **PDF (USACE form):** the printed form: Hydrology, Vegetation, Soil and the Privacy Act page. Vegetation Continued and a remarks page are added when needed. It shows the app's results, including `?` (possible; confirm).
- **Field record (JSON):** all data and results, for other software.

The form holds 14 tree, 14 sapling, 24 herb and 8 vine species, and 12 soil profile rows. Anything beyond that is listed in the page's Remarks, with a warning. Excel leaves those rows out of its calculations.

How it works (`internal/export`): `cells.go` maps the sheet to form cells, `xlsm.go` edits those cells inside `reference/3031.xlsm` (copied to `public/form-template.xlsm` by `scripts/build_wasm.sh`), and `pdf.go` draws the form from `public/data/form_layout.json`. After updating the workbook, regenerate the layout with `scripts/.venv/bin/python scripts/extract_form_layout.py` and check the cell map in `cells.go`.

## Known workbook quirks

The engine follows the workbook (ADS v1.35) except where noted:

- Redox contrast follows the Regional Supplement. If both colors have value ≤ 3 and chroma ≤ 2, the contrast is **Faint**. The workbook's formula tests the redox chroma twice and never the matrix chroma.
- Combination blocks (e.g. "S5 & S7") use each indicator's running total, as the workbook does, so each indicator's own start-depth limit still applies. The engine counts each layer once, though. The workbook adds the running totals row by row, so it can count the same layer twice and report a combination that is too thin.
- When a layer has several redox features, the workbook gives it one row per feature. Some of its checks then go wrong:
  - Interruption checks ("mineral layer with chroma > 2 above the indicator") add the layer's thickness once per row.
  - A3, A11, F2 and S4 look only at the row directly above. That row can be a continuation row with no texture.
  - S8 (Polyvalue Below Surface) accepts any continuation row as the underlying layer, even with no dark sandy layer above it.

  The engine treats each layer as one unit, so a layer with three redox features gives the same result as one with a single feature.
- Some eligibility lists name "MLRA 91A/91B" and "MLRA 95A/95B", which are not in the subregion dropdown. These entries never match, so the result is the same as in the workbook.
- A1 (Histosol) is only ever suggested as "?" ("confirm"), and A2 (Histic Epipedon) is gated by BS24, as in the workbook.
- Problematic soil overrides are stored as `P-<code>`, because S8, S9 and F21 appear on both lists. Data saved by earlier versions is migrated when it loads.

## Checking the soil engine against the workbook

`scripts/workbook_xcheck/run.sh` generates random but realistic soil profiles. It runs each one through the workbook's own formulas, using [pycel](https://github.com/dgorissen/pycel) on `reference/3031.xlsm`, and through the Go engine. It then compares the 37 indicator result cells (Page 3 row 18). Run it after updating the workbook:

```sh
scripts/workbook_xcheck/run.sh 2000 7                                     # as the workbook is
scripts/workbook_xcheck/run.sh 2000 7 --fix-faint --fix-continuation      # with the quirks above corrected
```

It needs Python ≥ 3.10; set `PYTHON=/path/to/python3` if `python3` is older. The first run creates `scripts/workbook_xcheck/.venv`.

On ADS v1.35 with 2,000 profiles:
- With both corrections, everything matches except the S8 continuation-row quirk and the combination double counting.
- With at most one redox feature per layer (no continuation rows), only the combination double counting remains: 3 of 74,000 cells.
