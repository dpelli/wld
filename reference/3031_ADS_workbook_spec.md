# Workbook spec: USACE Wetland Determination Data Sheet (ADS), NCNE region

Source file: `3031.xlsm`, the Northcentral and Northeast Region Automated Wetland Determination Data Sheet (ADS) v1.35. It implements ENG FORM 6116-8 (SEP 2024), Northcentral and Northeast – Version 2.0, following ERDC/EL TR-12-1.

This file describes how the workbook is built and how it behaves, so that an app can reproduce it. The workbook is a blank template: none of the form fields hold data. Cell references (e.g. `Page 1!Q12`) are given so behaviour can be traced back to the original.

---

## 1. Sheet structure

| Tab | Visible | Purpose |
|---|---|---|
| `Page 1 (Hydrology)` | yes | Site header, summary of findings, hydrology indicators, field observations |
| `Page 2 (Vegetation)` | yes | Species by stratum, dominance test, prevalence index, hydrophytic vegetation decision |
| `Page 3 (Soil)` | yes | Soil profile (up to 12 rows), hydric soil indicators (auto-detected), hydric soil decision |
| `Vegetation Continued` | shown only when needed | Overflow rows for Page 2, same layout as Page 2 |
| `Privacy Act Information` | yes | Static text |
| `Plant List` | very hidden | About 29,700 rows: `Name`, `NCNE` status, `NCGL` status (named range `Plant_List` = A3:C29710) |

Each page has two parts. The printable form is in roughly columns A–BN; columns to the right of that hold hidden helper calculations and lookup tables. Checkboxes are cells holding the text `"X"`.

### 1.1 Page 1: Hydrology (user inputs)

**Header fields:**
- Project/Site `G2`
- City/County `AC2`
- Sampling Date `AP2`
- Applicant/Owner `I3`
- State `AI3`: dropdown of CT, IL, IN, ME, MA, MI, MN, NH, NJ, NY, OH, PA, RI, VT, WI
- Sampling Point `AQ3`
- Investigator(s) `H4`
- Section/Township/Range `AI4`
- Landform `M5`
- Local relief `AH5`
- Slope % `AR5`
- Subregion `L6`: dropdown of 32 LRR/MLRA values, e.g. "LRR K", "LRR K, MLRA 57" … "LRR R, MLRA 146", "LRR S, MLRA 149B"
- Lat `S6`
- Long `AE6`
- Datum `AP6`
- Soil Map Unit Name `I7`
- NWI classification `AL7`

**Site conditions:**
- Climatic/hydrologic conditions typical? Yes `AD8` / No `AH8`
- Vegetation / Soil / Hydrology "significantly disturbed": `H9` / `L9` / `Q9`
- Vegetation / Soil / Hydrology "naturally problematic": `H10` / `L10` / `Q10`
- "Normal Circumstances" present? Yes `AO9` / No `AR9`

**Summary of Findings** (Yes/No pairs; these are computed but can be overridden):
- Hydrophytic Vegetation `Q12`/`S12`
- Hydric Soil `Q13`/`S13`
- Wetland Hydrology `Q14`/`S14`
- Sampled area within a wetland? `AJ13`/`AN13`
- Optional Wetland Site ID `AI14`
- Remarks `B17`

**Primary hydrology indicators** (at least 1 required):

| Indicator | Cell |
|---|---|
| A1 Surface Water | `B26` |
| A2 High Water Table | `B27` |
| A3 Saturation | `B28` |
| B1 Water Marks | `B29` |
| B2 Sediment Deposits | `B30` |
| B3 Drift Deposits | `B31` |
| B4 Algal Mat or Crust | `B32` |
| B5 Iron Deposits | `B33` |
| B7 Inundation on Aerial Imagery | `B34` |
| B8 Sparsely Vegetated Concave Surface | `B35` |
| B9 Water-Stained Leaves | `P26` |
| B13 Aquatic Fauna | `P27` |
| B15 Marl Deposits | `P28` |
| C1 Hydrogen Sulfide Odor | `P29` |
| C3 Oxidized Rhizospheres | `P30` |
| C4 Reduced Iron | `P31` |
| C6 Recent Iron Reduction in Tilled Soils | `P32` |
| C7 Thin Muck Surface | `P33` |
| Other | `P34` |

**Secondary hydrology indicators** (at least 2 required):

| Indicator | Cell |
|---|---|
| B6 Surface Soil Cracks | `AE25` |
| B10 Drainage Patterns | `AE26` |
| B16 Moss Trim Lines | `AE27` |
| C2 Dry-Season Water Table | `AE28` |
| C8 Crayfish Burrows | `AE29` |
| C9 Saturation on Aerial Imagery | `AE30` |
| D1 Stunted/Stressed Plants | `AE31` |
| D2 Geomorphic Position | `AE32` |
| D3 Shallow Aquitard | `AE33` |
| D4 Microtopographic Relief | `AE34` |
| D5 FAC-Neutral Test | `AE35` |

**Field observations:**
- Surface Water present? Yes `M38` / No `Q38`, Depth `W38`
- Water Table present? Yes `M39` / No `Q39`, Depth `W39`
- Saturation present? Yes `M40` / No `Q40`, Depth `W40`
- Depths are in inches and must be decimal ≥ 0.

**Bottom of page:**
- Wetland Hydrology Present? Yes `AO40` / No `AR40`
- Recorded data `B43`
- Remarks `B46`

### 1.2 Page 2: Vegetation (user inputs)

There are four strata. Each species row has:
- Species name `D` (combo box backed by the plant list)
- Absolute % cover `AA` (whole number ≥ 0)
- Dominant? `AG` (computed)
- Indicator status `AM`: looked up from the plant list, can be overridden with OBL, FACW, FAC, FACU or UPL

| Stratum | Plot size cell | Species rows | Total cover cell |
|---|---|---|---|
| Tree | `N3` | 4–11 | `AA12` |
| Sapling/Shrub | `R13` | 14–21 | `AA22` |
| Herb | `N23` | 24–35 | `AA36` |
| Woody Vine | `R37` | 38–41 | `AA42` |

Other inputs:
- Rapid Test checkbox `AT22` (user-checked)
- Morphological Adaptations `AT25`
- Problematic Hydrophytic Vegetation `AT27`
- Two form checkboxes:
  - "Do not calculate Dominance Test" → linked cell `BN3`
  - "Do not calculate Prevalence Index" → linked cell `BN11`
- Remarks `B45`

**Stratum definitions shown on the form:**
- Tree: woody, ≥ 3 in DBH
- Sapling/shrub: woody, < 3 in DBH and ≥ 3.28 ft tall
- Herb: all non-woody plants, plus woody plants < 3.28 ft tall
- Woody vine: all woody vines > 3.28 ft tall

### 1.3 Page 3: Soil (user inputs)

**Profile rows 6–17.** Each row has:

| Field | Column(s) | Input rule |
|---|---|---|
| Depth | `B` | Text `"start-end"` in inches, e.g. `0-6` |
| Matrix color (moist) | `H` | Dropdown of about 436 Munsell colors, e.g. "10YR 2/1" |
| Matrix % | `R` | Whole number |
| Redox color | `V` | Same Munsell list |
| Redox % | `AE` | Whole number |
| Redox type | `AI` | C, D, RM or MS |
| Redox location | `AM` | PL, M or PL/M |
| Texture | `AQ` | Loamy/Clayey, Sandy, Mucky Loam/Clay, Mucky Sand, Muck, Mucky Peat or Peat |
| Remarks | `AY` | Free text. Redox contrast (Faint/Distinct/Prominent) is auto-filled here |

A soil layer can take several rows: the first row carries depth, matrix and texture, and each later row carries one extra redox feature.

**Other fields:**
- Restrictive layer type `G36`, depth `K37`
- Hydric Soil Present? Yes `BE37` / No `BI37`
- Remarks `B40`

**Hydric soil indicators:**
- Column `B` (rows 20–33): A1, A2, A3, A4, A5, A11, A12, A17, A18, S1, S4, S5, S6
- Column `V` (rows 20–32): S7, S8, S9, S11, F1, F2, F3, F6, F7, F8, F10, F21
- "Problematic" indicators, column `AT` (rows 20–28): A10, S3, S8, S9, F12, F19, F21, F22, Other

---

## 2. Formulas and business logic

### 2.1 Checkbox model
- **Computed checkboxes:** most checkbox cells contain a formula that suggests a value, such as `Page 1!B26 = AT26`, where `AT26` holds the real logic. Double-clicking overwrites the formula with a user `"X"`. Double-clicking again restores the formula.
- **Possible values:** a computed checkbox can show `"X"` (met) or `"?"` (possibly met, needs the user to confirm). It shows `""` when not met.
- **What an app should keep:** for each checkbox, store `computed_value` and `user_override` separately.

### 2.2 Hydrology (Page 1)
- **A1 suggested:** if Surface Water Present = Yes.
- **A2 suggested:** if Water Table = Yes and depth ≤ 12 in.
- **A3 suggested:** if Saturation = Yes, depth ≤ 12 in, and saturation is above the water table or above a restrictive layer at ≤ 12 in.
- **C2 (Dry-Season Water Table)** is suggested as `"?"` if the water table is at 12–24 in.
- **D3 (Shallow Aquitard)** is suggested if the restrictive layer is at ≤ 24 in. It shows `"X"` if A1 or A2 is also checked, else `"?"`.
- **D5 (FAC-Neutral)** is suggested from vegetation:
  - Count dominants that are OBL/FACW versus FACU/UPL. Met if OBL/FACW dominants outnumber FACU/UPL dominants.
  - On a tie, compare the same counts across all species, not just dominants.
- **B8** is suggested as `"?"` if herb cover < 5% and other strata have cover.
- **C1 (H2S odor)** is checked when soil indicator A4 (Hydrogen Sulfide) is checked.
- **C4 (Reduced Iron)** is suggested when the soil profile meets the reduced-iron test (`Page 3!JA18`).
- **C7 (Thin Muck Surface)** is suggested if the first soil layer is ≤ 1 in thick and its texture is Muck.
- **Wetland Hydrology Present = Yes** if at least 1 primary indicator or at least 2 secondary indicators are checked.
- **Wetland Hydrology Present = No** if Yes is not set and hydrology is not marked as disturbed or problematic.

### 2.3 Vegetation (Page 2)

**Indicator status lookup:**
- Region is chosen from State (`Page 1!AI3`):
  - CT, MA, ME, NH, NJ, NY, PA, RI, VT → NCNE
  - IL, IN, MI, MN, WI → NCGL
  - OH depends on subregion: LRR R or LRR R, MLRA 139 → NCNE; LRR L or LRR L, MLRA 99 → NCGL
- Status is then `VLOOKUP(species, Plant_List, col 2 for NCNE or col 3 for NCGL)`.

**Dominance (50/20 rule), per stratum:**
1. Sort the species by cover, largest first.
2. Take the most abundant species until their cumulative cover exceeds 50% of the stratum total. Those are dominant.
3. Any other species with ≥ 20% of the stratum total is also dominant.
4. A stratum whose total cover is under 5% is skipped (its species are not dominant), unless it is the only stratum with any cover.

**Dominance Test:**
- A = number of dominants that are OBL, FACW or FAC
- B = total number of dominants
- Percentage = A/B, rounded to 3 decimals
- Indicator 2 is checked if A/B > 0.5.
- Skipped if "Do not calculate Dominance Test" (`BN3`) is checked.

**Prevalence Index:**
- Sum cover per status: OBL ×1, FACW ×2, FAC ×3, FACU ×4, UPL ×5.
- PI = B/A, rounded to 2 decimals, where A is the total cover and B is the weighted sum.
- Not calculated when:
  - the user checked "Do not calculate" (`BN11`), or
  - less than 80% of total cover has an indicator status.
- Indicator 3 is checked if PI ≤ 3.0 **and** the hydric soil and hydrology conditions are met (`BP29`, defined under Gates below).

**Rapid Test (indicator 1):**
- The user checks it.
- A warning appears unless every dominant is OBL or FACW.

**Gates for indicators 4 (Morphological Adaptations) and Problematic Vegetation:**
- `BP29` is true when (hydrology present or hydrology disturbed/problematic) **and** (hydric soil present or soil disturbed/problematic).
- Otherwise checking either indicator shows a warning.

**Hydrophytic Vegetation Present:**
- Yes if indicator 1, 2 or 3 is checked.
- No if Yes is not checked, vegetation is not disturbed or problematic, and indicators 4 and Problematic are unchecked.

**Overflow:** if the last row of any stratum is filled, the Vegetation Continued sheet is shown. Its rows feed the same calculations.

### 2.4 Soil (Page 3)

**Parsing each profile row:**
- Start and end depth come from `"a-b"`.
- Matrix and redox Munsell strings are split into hue, value and chroma.

**Lookup tables:**

| Table | Contents |
|---|---|
| Master Soil List | Each Munsell color, with flags for "Depleted Matrix", "Redox Concentrations" and "Gleyed Matrix" |
| Hue order | Ordered hues 5R … 10Y, used to calculate hue differences |
| Contrast table | Hue/value/chroma combinations → Faint, Distinct or Prominent |
| LRR/MLRA lists | Restrict some indicators to certain subregions |

**Redox contrast:**
- Faint if both colors have value ≤ 3 and chroma ≤ 2.
- Prominent if the hue difference is ≥ 3 steps.
- Otherwise taken from the contrast table.
- Distinct and Prominent concentrations count toward the "2% / 5% prominent or distinct redox" tests.

**Indicator engine:**
- Each indicator has its own helper block. The blocks are in columns CK–JB, rows 6–18.
- Each block keeps running depth totals of the layers that qualify, checks the thickness and depth limits, and checks for any non-qualifying (chroma > 2) mineral layer above.
- The result is `"X"` (met) or `"?"` (possible, needs confirmation).
- Many indicators apply only in certain subregions (`Page 1!L6`).
- Problematic indicators appear only if the vegetation and hydrology gate (`BS24`) is true.

Indicators covered: A1, A2, A3, A4, A5, A10, A11, A12, A16, A17, A18, S1, S3, S4, S5, S6, S7, S8, S9, S11, F1, F2, F3, F6, F7, F8, F10, F12, F19, F21, F22, and the C4 reduced-iron test.

**Reproducing it:** this engine is the hardest part. Port it indicator by indicator from the hydric soil indicator definitions in ERDC/EL TR-12-1 and *Field Indicators of Hydric Soils in the United States*, using the helper-column comments as a guide. Do not copy the spreadsheet formulas as they are.

**Hydric Soil Present:**
- Yes if any standard indicator (column `B` or `V`) is checked. A2 also counts, but only through the macro below.
- Yes is also set by a macro when A2 or a problematic indicator is checked.
- No if Yes is not set and soil is not disturbed or problematic.

**Reduced-matrix note:** if a reduced matrix within 12 in is present (`JA18`) or C4 is checked, standard text about the hydric soil definition is put into Remarks automatically.

**Input checks:**
- Depth must be `start-end`, and each layer's start must equal the previous layer's end.
- Matrix color may be entered only once per layer.
- Texture may only be entered on matrix rows.

### 2.5 Summary of Findings (Page 1)
- Each Yes/No is copied from its page: vegetation from Page 2, soil from Page 3, hydrology from Page 1.
- **Within a Wetland = Yes** only when all three are Yes. Otherwise it is No.

---

## 3. VBA macros (behaviour)

**When the workbook opens:**
- Hides Vegetation Continued unless it is needed.
- Password-protects all sheets in "UI only" mode, so code can still write to locked cells. The password is in the VBA in plain text and is left out of this file.
- Auto-sizes cell comments, which hold the help text.

**Double-click on a checkbox:**
- Toggles `"X"`.
- For computed checkboxes, unchecking restores the formula (see 2.1).

**Linked effects:**
- Soil A4 ⇄ hydrology C1.
- Hydrology C4 inserts or removes the reduced-matrix remark.
- Checking a problematic soil indicator or A2 sets Hydric Soil = Yes. Unchecking it clears Yes, unless another problematic indicator is still checked.

**Warning dialogs (Retry / Cancel; Retry undoes the entry):**

| Field checked | Warning appears when |
|---|---|
| Hydrology A1, A2 or A3 | The matching field observation is empty |
| Rapid Test | Not all dominants are OBL or FACW |
| Morphological Adaptations, Problematic Vegetation | The hydric soil and hydrology gate is false |
| Problematic soil indicators | The vegetation and hydrology gate is false |
| Soil depth, matrix placement, texture placement | The entry has a format or placement error |

**Every soil edit:**
- Recalculates the redox contrast into Remarks. A value the user typed that isn't one of the standard categories is kept.
- Updates the reduced-matrix remark.

**Species entry:**
- A floating combo box (autocomplete over the plant list) appears over the selected species cell.
- Tab, Enter or the right arrow moves to the cover column.

**Import from Survey123:** a button on Page 1 imports the Esri Survey123 "Field Data for ADS" Excel export.
- The user picks an `.xlsx` file. The import stops if tab 1, cell `C2` ≠ `"NCNE"`.
- **Tab 1, row 2 (one row per site):**
  - Header fields, e.g. `D2→G2`, `I2→AP2` (date), `K2→I3`, `L2→AI3`, `AE2→L6`
  - Lat `EL2` and Long `EK2`, rounded to 7 decimals
  - Yes/no answers (`"yes"`/`"no"`) become an X in the matching Yes or No box
  - Multi-select indicator lists, matched by substring:
    - `DZ2` primary hydrology
    - `EA2` secondary hydrology
    - `CU2` soil indicators
    - `CV2` problematic soil indicators
    - `CA2` vegetation indicators: rapidTest, morphologicalAdaptations, problematicVegetation
  - Field observations: `DD2`–`DI2`
  - Hydrology Yes/No: `ED2`
  - Remarks: `EE2`, `EF2`, `CD2`
  - Plot sizes: `AU2`, `BG2`, `BK2`, `BO2`
- **Vegetation, one row per species:**
  - Tabs: 2 = tree, 5 = sapling/shrub, 6 = herb, 7 = vine
  - Columns: `C` species (if `"Other"`, the free-text name in `D` is used), `E` cover %, `G` indicator status (optional)
  - Rows beyond the page's capacity go to Vegetation Continued.
- **Soil, tab 8, one row per layer, up to 12 layers:**
  - `C`/`D` start and end depth
  - `E`/`F` matrix color and %
  - Up to 5 redox features, 4 columns each: `H–K`, `M–P`, `R–U`, `W–Z`, `AB–AE`
  - `AF` texture, `AG` remarks
  - Each extra redox feature takes an extra form row. The import stops at form row 17.
- **Known issues:**
  - Substring matching can give false matches. For example, `"O"` (Other) matches any capital O in the text.
  - The import depends on fixed column positions in the export.

---

## 4. Suggested app data model (starting point)

- **`Site`**: header fields, region (NCNE or NCGL, derived), subregion, flags for disturbed or problematic (by vegetation, soil, hydrology), normal circumstances, remarks.
- **`HydrologyObservation`**: three observations (surface water, water table, saturation), each with present + depth; plus the list of checked indicator codes.
- **`VegetationEntry`**: stratum, species, cover, `status_lookup`, `status_override`. Dominance and the tests are computed from these.
- **`SoilLayer`**: start, end, matrix color, matrix %, texture, remarks, plus a list of `RedoxFeature` (color, %, type, location, contrast).
- **`Indicator`**: code, `computed` (X, ? or none), `user_override`.
- **`Determination`**: vegetation, soil, hydrology and wetland Yes/No, each with the reason.
- **Reference data:**
  - plant list with NCNE and NCGL statuses (about 21,000 entries have a status)
  - Munsell color list with depleted, gleyed and redox flags
  - contrast table
  - LRR/MLRA lists for each indicator
