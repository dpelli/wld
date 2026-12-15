import React, { useState, useEffect, useMemo, useDeferredValue } from 'react';
import {
  Menu,
  X,
  Droplets,
  Trees,
  Layers,
  ClipboardCheck,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  Plus,
  Trash2,
  Download,
  FileSpreadsheet,
  FileText,
  RotateCcw,
  Sparkles,
  Search,
  ChevronRight,
  HelpCircle,
  Info,
  Save,
  MapPin
} from 'lucide-react';
import { useEngine, evaluate, searchPlants, applyToggle, exportXlsm, exportPdf } from './engine.js';

// ============================================================================
// 1. REFERENCE DATA (NCNE/NCGL Plants, Munsell Soil Colors, Subregions)
// ============================================================================

// States, subregions, plants and Munsell colors come from the workbook via the
// Go/WASM engine (public/data/*.json → getCatalog / searchPlants).

const INDICATOR_STATUSES = ['OBL', 'FACW', 'FAC', 'FACU', 'UPL', 'NI'];

const STATUS_BADGE_COLORS = {
  OBL: 'bg-sky-100 text-sky-900 border-sky-300',
  FACW: 'bg-teal-100 text-teal-900 border-teal-300',
  FAC: 'bg-emerald-100 text-emerald-900 border-emerald-300',
  FACU: 'bg-amber-100 text-amber-900 border-amber-300',
  UPL: 'bg-orange-100 text-orange-900 border-orange-300',
  NI: 'bg-slate-100 text-slate-700 border-slate-300'
};

const TEXTURE_OPTIONS = [
  'Loamy/Clayey',
  'Sandy',
  'Mucky Loam/Clay',
  'Mucky Sand',
  'Muck',
  'Mucky Peat',
  'Peat'
];

const REDOX_TYPES = [
  { code: 'C', label: 'Concentration (C)' },
  { code: 'D', label: 'Depletion (D)' },
  { code: 'RM', label: 'Reduced Matrix (RM)' },
  { code: 'MS', label: 'Masked Sand Grains (MS)' }
];

const REDOX_LOCATIONS = [
  { code: 'M', label: 'Matrix (M)' },
  { code: 'PL', label: 'Pore Lining (PL)' },
  { code: 'PL/M', label: 'Pore Lining & Matrix (PL/M)' }
];

const PRIMARY_HYDROLOGY_INDICATORS = [
  { code: 'A1', label: 'Surface Water' },
  { code: 'A2', label: 'High Water Table' },
  { code: 'A3', label: 'Saturation' },
  { code: 'B1', label: 'Water Marks' },
  { code: 'B2', label: 'Sediment Deposits' },
  { code: 'B3', label: 'Drift Deposits' },
  { code: 'B4', label: 'Algal Mat or Crust' },
  { code: 'B5', label: 'Iron Deposits' },
  { code: 'B7', label: 'Inundation on Aerial Imagery' },
  { code: 'B8', label: 'Sparsely Vegetated Concave Surface' },
  { code: 'B9', label: 'Water-Stained Leaves' },
  { code: 'B13', label: 'Aquatic Fauna' },
  { code: 'B15', label: 'Marl Deposits' },
  { code: 'C1', label: 'Hydrogen Sulfide Odor' },
  { code: 'C3', label: 'Oxidized Rhizospheres on Living Roots' },
  { code: 'C4', label: 'Presence of Reduced Iron' },
  { code: 'C6', label: 'Recent Iron Reduction in Tilled Soils' },
  { code: 'C7', label: 'Thin Muck Surface' },
  { code: 'Other', label: 'Other (Explain in Remarks)' }
];

const SECONDARY_HYDROLOGY_INDICATORS = [
  { code: 'B6', label: 'Surface Soil Cracks' },
  { code: 'B10', label: 'Drainage Patterns' },
  { code: 'B16', label: 'Moss Trim Lines' },
  { code: 'C2', label: 'Dry-Season Water Table' },
  { code: 'C8', label: 'Crayfish Burrows' },
  { code: 'C9', label: 'Saturation Visible on Aerial Imagery' },
  { code: 'D1', label: 'Stunted or Stressed Plants' },
  { code: 'D2', label: 'Geomorphic Position' },
  { code: 'D3', label: 'Shallow Aquitard' },
  { code: 'D4', label: 'Microtopographic Relief' },
  { code: 'D5', label: 'FAC-Neutral Test' }
];

const STRATA_CONFIG = [
  { key: 'tree', label: 'Tree Stratum', rule: 'Woody plants ≥ 3 in. DBH', defaultPlot: '30 ft radius' },
  { key: 'sapling', label: 'Sapling / Shrub', rule: 'Woody < 3 in. DBH & ≥ 3.28 ft tall', defaultPlot: '15 ft radius' },
  { key: 'herb', label: 'Herb Stratum', rule: 'Non-woody & woody < 3.28 ft tall', defaultPlot: '5 ft radius' },
  { key: 'vine', label: 'Woody Vine', rule: 'Woody vines > 3.28 ft tall', defaultPlot: '30 ft radius' }
];

// ============================================================================
// 2. BUSINESS LOGIC: all calculations run in the Go/WASM engine (src/engine.js)
// ============================================================================

// Saved-state schema. v2 keys problematic soil overrides as "P-<code>" because
// S8, S9 and F21 appear in both the standard and the problematic lists.
const SCHEMA_VERSION = 2;
const OLD_PROBLEMATIC_KEYS = ['A10', 'S3', 'S8', 'S9', 'F12', 'F19', 'F21', 'F22', 'Other'];

const EXPORT_FORMATS = {
  xlsm: { label: 'Excel workbook', type: 'application/vnd.ms-excel.sheet.macroEnabled.12', run: exportXlsm },
  pdf: { label: 'PDF', type: 'application/pdf', run: exportPdf }
};

const isAppleMobile = () =>
  /iPhone|iPad|iPod/.test(navigator.userAgent) ||
  (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);

/**
 * Hands a file to the user. iPhones and iPads get the share sheet (Save to
 * Files, Mail, ...); elsewhere it is a download. Resolves to false if cancelled.
 */
async function saveFile(content, name, type) {
  const file = new File([content], name, { type });
  if (isAppleMobile() && navigator.canShare?.({ files: [file] })) {
    try {
      await navigator.share({ files: [file] });
      return true;
    } catch (e) {
      if (e.name === 'AbortError') return false;
      console.warn('Share sheet unavailable, downloading instead:', e);
    }
  }
  const url = URL.createObjectURL(file);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 60000);
  return true;
}

function migrateState(saved) {
  if (!saved || saved.schema >= SCHEMA_VERSION) return saved;
  const ov = { ...(saved.soil?.indicatorOverrides || {}) };
  for (const code of OLD_PROBLEMATIC_KEYS) {
    if (code in ov) {
      ov[`P-${code}`] = ov[code];
      delete ov[code];
    }
  }
  return { ...saved, schema: SCHEMA_VERSION, soil: { ...saved.soil, indicatorOverrides: ov } };
}

// ============================================================================
// 3. INITIAL & SAMPLE FIELD DATA
// ============================================================================

const createBlankState = () => ({
  schema: SCHEMA_VERSION,
  site: {
    projectName: '',
    cityCounty: '',
    samplingDate: new Date().toISOString().split('T')[0],
    applicantOwner: '',
    state: 'MA',
    samplingPoint: '',
    investigators: '',
    sectionTownshipRange: '',
    landform: '',
    localRelief: '',
    slopePct: '',
    subregion: 'LRR R, MLRA 144A',
    latitude: '',
    longitude: '',
    datum: 'WGS84',
    soilMapUnit: '',
    nwiClassification: '',
    climaticTypical: 'Yes',
    disturbedVeg: false,
    disturbedSoil: false,
    disturbedHydro: false,
    problematicVeg: false,
    problematicSoil: false,
    problematicHydro: false,
    normalCircumstances: 'Yes',
    wetlandSiteId: '',
    summaryRemarks: ''
  },
  overrides: {
    veg: null, // null | 'Yes' | 'No'
    soil: null,
    hydro: null,
    wetland: null
  },
  hydrology: {
    surfaceWaterPresent: 'No',
    surfaceWaterDepth: '',
    waterTablePresent: 'No',
    waterTableDepth: '',
    saturationPresent: 'No',
    saturationDepth: '',
    // userOverrides: { [code]: true | false } -> true = user forced X, false = user forced cleared, undefined = follow computed
    indicatorOverrides: {},
    recordedData: '',
    remarks: ''
  },
  vegetation: {
    plotSizes: {
      tree: '30 ft radius',
      sapling: '15 ft radius',
      herb: '5 ft radius',
      vine: '30 ft radius'
    },
    entries: {
      tree: [],
      sapling: [],
      herb: [],
      vine: []
    },
    skipDominanceTest: false,
    skipPrevalenceIndex: false,
    rapidTest: false,
    morphologicalAdaptations: false,
    problematicVegetation: false,
    remarks: ''
  },
  soil: {
    layers: [
      {
        id: 'layer-1',
        depthStart: '0',
        depthEnd: '6',
        matrixColor: '10YR 2/1',
        matrixPct: '100',
        texture: 'Mucky Loam/Clay',
        redoxFeatures: [],
        remarks: ''
      }
    ],
    restrictiveType: '',
    restrictiveDepth: '',
    indicatorOverrides: {},
    remarks: ''
  }
});

const createSampleWetlandState = () => ({
  schema: SCHEMA_VERSION,
  site: {
    projectName: 'Bachelor Brook Greenway Restoration',
    cityCounty: 'South Hadley / Hampshire County',
    samplingDate: new Date().toISOString().split('T')[0],
    applicantOwner: 'Town Conservation Commission',
    state: 'MA',
    samplingPoint: 'DP-1 (Forested Swamp)',
    investigators: 'J. Rivera, PWS',
    sectionTownshipRange: 'N/A (New England)',
    landform: 'Depressional floodplain',
    localRelief: 'Concave',
    slopePct: '1',
    subregion: 'LRR R, MLRA 144A',
    latitude: '42.2589100',
    longitude: '-72.5748200',
    datum: 'WGS84',
    soilMapUnit: 'Scarboro mucky fine sandy loam',
    nwiClassification: 'PFO1E',
    climaticTypical: 'Yes',
    disturbedVeg: false,
    disturbedSoil: false,
    disturbedHydro: false,
    problematicVeg: false,
    problematicSoil: false,
    problematicHydro: false,
    normalCircumstances: 'Yes',
    wetlandSiteId: 'WET-01',
    summaryRemarks: 'Forested red maple swamp bordering perennial stream corridor; all three wetland parameters satisfied.'
  },
  overrides: {
    veg: null,
    soil: null,
    hydro: null,
    wetland: null
  },
  hydrology: {
    surfaceWaterPresent: 'No',
    surfaceWaterDepth: '',
    waterTablePresent: 'Yes',
    waterTableDepth: '8',
    saturationPresent: 'Yes',
    saturationDepth: '4',
    indicatorOverrides: {
      B9: true,
      C3: true,
      D2: true
    },
    recordedData: 'USGS StreamStats & Hampshire County Soil Survey reviewed; normal rainfall prior to sampling.',
    remarks: 'Free water observed at 8 in. below soil surface; water-stained leaves throughout micro-depressions.'
  },
  vegetation: {
    plotSizes: {
      tree: '30 ft radius',
      sapling: '15 ft radius',
      herb: '5 ft radius',
      vine: '30 ft radius'
    },
    entries: {
      tree: [
        { id: 't1', species: 'Acer rubrum', cover: '55', statusOverride: '' },
        { id: 't2', species: 'Ulmus americana', cover: '15', statusOverride: '' }
      ],
      sapling: [
        { id: 's1', species: 'Ilex verticillata', cover: '25', statusOverride: '' },
        { id: 's2', species: 'Clethra alnifolia', cover: '15', statusOverride: '' }
      ],
      herb: [
        { id: 'h1', species: 'Symplocarpus foetidus', cover: '45', statusOverride: '' },
        { id: 'h2', species: 'Onoclea sensibilis', cover: '30', statusOverride: '' },
        { id: 'h3', species: 'Osmundastrum cinnamomeum', cover: '15', statusOverride: '' }
      ],
      vine: [
        { id: 'v1', species: 'Toxicodendron radicans', cover: '10', statusOverride: '' }
      ]
    },
    skipDominanceTest: false,
    skipPrevalenceIndex: false,
    rapidTest: false,
    morphologicalAdaptations: false,
    problematicVegetation: false,
    remarks: 'Hydrophytic community dominated by Acer rubrum, Ilex verticillata, and Symplocarpus foetidus.'
  },
  soil: {
    layers: [
      {
        id: 'sl-1',
        depthStart: '0',
        depthEnd: '7',
        matrixColor: '10YR 2/1',
        matrixPct: '100',
        texture: 'Mucky Loam/Clay',
        redoxFeatures: [],
        remarks: 'Thick black mucky mineral surface horizon.'
      },
      {
        id: 'sl-2',
        depthStart: '7',
        depthEnd: '18',
        matrixColor: '10YR 4/1',
        matrixPct: '85',
        texture: 'Sandy',
        redoxFeatures: [
          {
            id: 'rf-1',
            color: '7.5YR 4/6',
            pct: '15',
            type: 'C',
            location: 'PL/M'
          }
        ],
        remarks: 'Depleted dark gray sandy subsoil with prominent redox concentrations along root channels.'
      }
    ],
    restrictiveType: '',
    restrictiveDepth: '',
    indicatorOverrides: {},
    remarks: 'Meets A11 (Depleted Below Dark Surface) and F6 (Redox Dark Surface).'
  }
});

// ============================================================================
// 4. REUSABLE TOUCH-FRIENDLY UI COMPONENTS
// ============================================================================

function YesNoToggle({ value, onChange, label, sublabel }) {
  return (
    <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2 py-2.5 border-b border-slate-100 last:border-b-0">
      <div>
        <div className="text-sm font-medium text-slate-800">{label}</div>
        {sublabel && <div className="text-xs text-slate-500">{sublabel}</div>}
      </div>
      <div className="inline-flex rounded-xl bg-slate-100 p-1 self-start sm:self-auto shrink-0">
        {['Yes', 'No'].map((option) => {
          const active = value === option;
          return (
            <button
              key={option}
              type="button"
              onClick={() => onChange(option)}
              className={`px-4 py-2 text-sm font-semibold rounded-lg transition-all min-w-[64px] ${
                active
                  ? option === 'Yes'
                    ? 'bg-emerald-600 text-white shadow-sm'
                    : 'bg-slate-700 text-white shadow-sm'
                  : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              {option}
            </button>
          );
        })}
      </div>
    </div>
  );
}

function IndicatorCheckboxRow({ code, label, state, computed, isOverridden, onToggle, onReset, badgeText }) {
  // state: 'X' | '?' | ''
  const isChecked = state === 'X';
  const isQuestion = state === '?';

  return (
    <div
      onClick={onToggle}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          onToggle();
        }
      }}
      className={`flex items-center justify-between gap-3 p-3.5 rounded-xl border transition-all cursor-pointer select-none active:scale-[0.99] ${
        isChecked
          ? 'bg-emerald-50/90 border-emerald-400 shadow-xs'
          : isQuestion
          ? 'bg-amber-50/90 border-amber-400'
          : 'bg-white border-slate-200 hover:border-slate-300'
      }`}
    >
      <div className="flex items-center gap-3 min-w-0">
        <div
          className={`w-7 h-7 rounded-lg flex items-center justify-center font-bold text-sm shrink-0 border transition-colors ${
            isChecked
              ? 'bg-emerald-600 border-emerald-600 text-white'
              : isQuestion
              ? 'bg-amber-500 border-amber-500 text-white'
              : 'bg-slate-50 border-slate-300 text-transparent'
          }`}
        >
          {isChecked ? '✓' : isQuestion ? '?' : ''}
        </div>
        <div className="min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="font-mono text-xs font-bold px-1.5 py-0.5 rounded bg-slate-100 text-slate-800">
              {code}
            </span>
            <span className="text-sm font-medium text-slate-800 leading-snug">{label}</span>
          </div>
          {(computed || isOverridden || badgeText) && (
            <div className="flex items-center gap-2 mt-1 flex-wrap">
              {computed === 'X' && !isOverridden && (
                <span className="text-[11px] font-medium text-emerald-700 bg-emerald-100/80 px-2 py-0.5 rounded-full">
                  Auto-detected
                </span>
              )}
              {computed === '?' && !isOverridden && (
                <span className="text-[11px] font-medium text-amber-800 bg-amber-100 px-2 py-0.5 rounded-full">
                  Possible — tap to confirm
                </span>
              )}
              {isOverridden && (
                <span className="text-[11px] font-medium text-indigo-700 bg-indigo-50 px-2 py-0.5 rounded-full">
                  Manual override
                </span>
              )}
              {badgeText && (
                <span className="text-[11px] text-slate-500">{badgeText}</span>
              )}
            </div>
          )}
        </div>
      </div>

      {isOverridden && computed && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onReset();
          }}
          className="text-xs font-medium text-slate-500 hover:text-slate-800 px-2 py-1 rounded-lg bg-slate-100 shrink-0"
          title="Restore auto-suggested value"
        >
          Auto
        </button>
      )}
    </div>
  );
}

// ============================================================================
// 5. MAIN APPLICATION
// ============================================================================

const STORAGE_KEY = 'usace_ncne_wetland_ads_v1';

export default function App() {
  const engine = useEngine();
  if (engine.status !== 'ready') {
    return <EngineSplash status={engine.status} error={engine.error} onRetry={engine.retry} />;
  }
  return <WetlandApp catalog={engine.catalog} />;
}

function EngineSplash({ status, error, onRetry }) {
  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 flex flex-col font-sans">
      <header className="bg-slate-900 text-white shadow-md">
        <div className="max-w-3xl mx-auto px-4 h-14 flex items-center gap-2.5">
          <Droplets className="w-6 h-6 text-emerald-400" />
          <h1 className="text-base font-bold">USACE Wetland Determination (NCNE)</h1>
        </div>
      </header>
      <main className="flex-1 flex items-center justify-center p-6">
        <div className="max-w-sm w-full bg-white rounded-2xl p-6 border border-slate-200 shadow-xs text-center space-y-3">
          {status === 'error' ? (
            <>
              <AlertTriangle className="w-10 h-10 text-amber-500 mx-auto" />
              <h2 className="text-base font-bold">Could not start the calculation engine</h2>
              <p className="text-xs text-slate-500 break-words">{String(error?.message || error)}</p>
              <button
                type="button"
                onClick={onRetry}
                className="px-4 py-2 rounded-xl bg-emerald-600 text-white text-sm font-bold hover:bg-emerald-700"
              >
                Retry
              </button>
            </>
          ) : (
            <>
              <div className="w-10 h-10 mx-auto rounded-full border-4 border-emerald-200 border-t-emerald-600 animate-spin" />
              <h2 className="text-base font-bold">Loading reference data…</h2>
              <p className="text-xs text-slate-500">
                Plant list, Munsell colors and LRR/MLRA rules from ADS workbook 3031. After the first visit this works offline.
              </p>
            </>
          )}
        </div>
      </main>
    </div>
  );
}

function WetlandApp({ catalog }) {
  const [data, setData] = useState(() => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY);
      if (saved) return migrateState(JSON.parse(saved));
    } catch (e) {
      console.error('Failed to read saved form data:', e);
    }
    return createBlankState();
  });

  const [activeSection, setActiveSection] = useState('summary'); // 'summary' | 'hydrology' | 'vegetation' | 'soil'
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [toastMessage, setToastMessage] = useState(null);
  const [exporting, setExporting] = useState(null); // null | 'xlsm' | 'pdf'

  // Species search modal/drawer state for Vegetation tab
  const [activeSearchStratum, setActiveSearchStratum] = useState(null);
  const [speciesQuery, setSpeciesQuery] = useState('');

  // Auto-save to localStorage
  useEffect(() => {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(data));
    } catch (e) {
      console.error('Failed to persist form data:', e);
    }
  }, [data]);

  const showToast = (msg, ms = 3000) => {
    setToastMessage(msg);
    setTimeout(() => {
      setToastMessage((prev) => (prev === msg ? null : prev));
    }, ms);
  };

  // ==========================================================================
  // REACTIVE CALCULATION ENGINE (Go/WASM: Vegetation -> Soil -> Hydrology -> Summary)
  // ==========================================================================

  const lastResult = React.useRef(null);
  const result = useMemo(() => {
    try {
      lastResult.current = evaluate(data);
    } catch (e) {
      console.error('Engine evaluation failed:', e);
      if (!lastResult.current) lastResult.current = evaluate(createBlankState());
    }
    return lastResult.current;
  }, [data]);
  const region = result.region || '—';

  // Shapes the JSX below reads (names kept from the original in-page engine).
  const vegCalc = useMemo(() => {
    const stratumDominance = {};
    for (const [key, dom] of Object.entries(result.veg.stratumDominance || {})) {
      stratumDominance[key] = { ...dom, dominantIds: new Set(dom.dominantIds || []) };
    }
    return { ...result.veg, stratumDominance };
  }, [result]);
  const soilCalc = result.soil;
  const hydroCalc = result.hydro;
  const determination = result.determination;

  // Workbook pick lists
  const colorByCode = useMemo(() => new Map(catalog.colors.map((c) => [c.code, c])), [catalog]);
  const getMunsellInfo = (code) => colorByCode.get(code) || null;
  const STANDARD_SOIL_INDICATORS = useMemo(
    () => catalog.soilIndicators.filter((i) => i.group === 'standard'),
    [catalog]
  );
  const PROBLEMATIC_SOIL_INDICATORS = useMemo(
    () => catalog.soilIndicators.filter((i) => i.group === 'problematic'),
    [catalog]
  );
  const soilLabel = (ind) => (ind.note ? `${ind.label} (${ind.note})` : ind.label);

  // Keep the reduced-matrix remark (Page 3 BQ53) in step with C4 / JA18.
  useEffect(() => {
    if (result.soilRemarksChanged && result.soilRemarks !== data.soil.remarks) {
      setData((prev) => ({ ...prev, soil: { ...prev.soil, remarks: result.soilRemarks } }));
    }
  }, [result.soilRemarksChanged, result.soilRemarks, data.soil.remarks]);

  // ==========================================================================
  // STATE UPDATERS
  // ==========================================================================

  const updateSite = (field, value) => {
    setData((prev) => ({
      ...prev,
      site: { ...prev.site, [field]: value }
    }));
  };

  const updateOverride = (key, value) => {
    setData((prev) => ({
      ...prev,
      overrides: {
        ...prev.overrides,
        [key]: prev.overrides[key] === value ? null : value
      }
    }));
  };

  const applyIndicatorToggle = (page, key, op) => {
    const res = applyToggle(data, { page, key, op });
    for (const w of res.warnings || []) showToast(`Note: ${w}`);
    setData((prev) => ({
      ...prev,
      hydrology: { ...prev.hydrology, indicatorOverrides: res.hydrologyOverrides },
      soil: { ...prev.soil, indicatorOverrides: res.soilOverrides }
    }));
  };

  const toggleHydroIndicator = (code) => applyIndicatorToggle('hydrology', code, 'toggle');
  const resetHydroIndicator = (code) => applyIndicatorToggle('hydrology', code, 'reset');
  const toggleSoilIndicator = (key) => applyIndicatorToggle('soil', key, 'toggle');
  const resetSoilIndicator = (key) => applyIndicatorToggle('soil', key, 'reset');

  // Vegetation actions
  const addSpeciesToStratum = (stratumKey, speciesName = '') => {
    const newEntry = {
      id: `${stratumKey}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      species: speciesName,
      cover: '10',
      statusOverride: ''
    };
    setData((prev) => ({
      ...prev,
      vegetation: {
        ...prev.vegetation,
        entries: {
          ...prev.vegetation.entries,
          [stratumKey]: [...prev.vegetation.entries[stratumKey], newEntry]
        }
      }
    }));
    setActiveSearchStratum(null);
    setSpeciesQuery('');
  };

  const updateVegEntry = (stratumKey, id, field, value) => {
    setData((prev) => ({
      ...prev,
      vegetation: {
        ...prev.vegetation,
        entries: {
          ...prev.vegetation.entries,
          [stratumKey]: prev.vegetation.entries[stratumKey].map((item) =>
            item.id === id ? { ...item, [field]: value } : item
          )
        }
      }
    }));
  };

  const removeVegEntry = (stratumKey, id) => {
    setData((prev) => ({
      ...prev,
      vegetation: {
        ...prev.vegetation,
        entries: {
          ...prev.vegetation.entries,
          [stratumKey]: prev.vegetation.entries[stratumKey].filter((item) => item.id !== id)
        }
      }
    }));
  };

  // Soil Horizon actions
  const addSoilLayer = () => {
    setData((prev) => {
      const layers = prev.soil.layers;
      const lastEnd = layers.length > 0 ? layers[layers.length - 1].depthEnd : '0';
      const nextEnd = String((parseFloat(lastEnd) || 0) + 6);
      const newLayer = {
        id: `layer-${Date.now()}`,
        depthStart: lastEnd,
        depthEnd: nextEnd,
        matrixColor: '10YR 4/1',
        matrixPct: '100',
        texture: 'Loamy/Clayey',
        redoxFeatures: [],
        remarks: ''
      };
      return {
        ...prev,
        soil: { ...prev.soil, layers: [...layers, newLayer] }
      };
    });
  };

  const updateSoilLayer = (layerId, field, value) => {
    setData((prev) => ({
      ...prev,
      soil: {
        ...prev.soil,
        layers: prev.soil.layers.map((l) => (l.id === layerId ? { ...l, [field]: value } : l))
      }
    }));
  };

  const removeSoilLayer = (layerId) => {
    setData((prev) => ({
      ...prev,
      soil: {
        ...prev.soil,
        layers: prev.soil.layers.filter((l) => l.id !== layerId)
      }
    }));
  };

  const addRedoxFeature = (layerId) => {
    setData((prev) => ({
      ...prev,
      soil: {
        ...prev.soil,
        layers: prev.soil.layers.map((l) => {
          if (l.id !== layerId) return l;
          return {
            ...l,
            redoxFeatures: [
              ...l.redoxFeatures,
              {
                id: `rf-${Date.now()}-${Math.random().toString(36).slice(2, 5)}`,
                color: '7.5YR 4/6',
                pct: '5',
                type: 'C',
                location: 'M'
              }
            ]
          };
        })
      }
    }));
  };

  const updateRedoxFeature = (layerId, rfId, field, value) => {
    setData((prev) => ({
      ...prev,
      soil: {
        ...prev.soil,
        layers: prev.soil.layers.map((l) => {
          if (l.id !== layerId) return l;
          return {
            ...l,
            redoxFeatures: l.redoxFeatures.map((rf) =>
              rf.id === rfId ? { ...rf, [field]: value } : rf
            )
          };
        })
      }
    }));
  };

  const removeRedoxFeature = (layerId, rfId) => {
    setData((prev) => ({
      ...prev,
      soil: {
        ...prev.soil,
        layers: prev.soil.layers.map((l) => {
          if (l.id !== layerId) return l;
          return {
            ...l,
            redoxFeatures: l.redoxFeatures.filter((rf) => rf.id !== rfId)
          };
        })
      }
    }));
  };

  // Export & Reset actions
  const exportFileName = (ext) => {
    const safePoint = (data.site.samplingPoint || 'sample').replace(/[^a-z0-9_-]/gi, '_');
    return `USACE_6116-8_${safePoint}_${data.site.samplingDate || 'export'}.${ext}`;
  };

  const handleExportForm = async (ext) => {
    const { label, type, run } = EXPORT_FORMATS[ext];
    setExporting(ext);
    // Let the busy state paint first: filling in the form blocks the page briefly.
    await new Promise((resolve) => setTimeout(resolve, 50));
    try {
      const { bytes, warnings } = await run(data);
      const saved = await saveFile(bytes, exportFileName(ext), type);
      if (saved) {
        if (warnings.length) showToast(`Exported ${label}. Note: ${warnings.join(' ')}`, 12000);
        else showToast(`Exported ${label}.`);
      }
    } catch (e) {
      console.error(`${label} export failed:`, e);
      showToast(`Could not export the ${label}: ${e.message}`, 8000);
    } finally {
      setExporting(null);
    }
  };

  const handleExportJSON = async () => {
    const exportPayload = {
      form: 'ENG FORM 6116-8 (SEP 2024) - NCNE Wetland Determination Data Sheet',
      exportedAt: new Date().toISOString(),
      region,
      determination: {
        hydrophyticVegetation: determination.vegStatus,
        hydricSoil: determination.soilStatus,
        wetlandHydrology: determination.hydroStatus,
        withinWetland: determination.wetlandStatus
      },
      calculations: {
        dominancePct: vegCalc.dominancePct,
        prevalenceIndex: vegCalc.prevalenceIndex,
        primaryHydrologyCount: hydroCalc.primaryCount,
        secondaryHydrologyCount: hydroCalc.secondaryCount
      },
      data
    };
    const saved = await saveFile(JSON.stringify(exportPayload, null, 2), exportFileName('json'), 'application/json');
    if (saved) showToast('Exported JSON field record.');
  };

  const handleLoadSample = () => {
    setData(createSampleWetlandState());
    setSidebarOpen(false);
    showToast('Loaded sample NCNE forested wetland determination.');
  };

  const handleResetBlank = () => {
    setData(createBlankState());
    setSidebarOpen(false);
    showToast('Cleared form to blank template.');
  };

  const handleCaptureGPS = () => {
    if (!navigator.geolocation) {
      showToast('GPS geolocation is not supported by this browser.');
      return;
    }
    showToast('Acquiring GPS coordinates...');
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        updateSite('latitude', pos.coords.latitude.toFixed(7));
        updateSite('longitude', pos.coords.longitude.toFixed(7));
        showToast('Updated Lat/Long from device GPS.');
      },
      () => {
        showToast('Unable to access location. Check browser permissions.');
      },
      { enableHighAccuracy: true, timeout: 8000 }
    );
  };

  // Navigation Items
  const navItems = [
    {
      id: 'summary',
      label: 'Site & Summary',
      subtitle: 'Header, conditions & final finding',
      icon: ClipboardCheck,
      badge: determination.wetlandStatus === 'Yes' ? 'WETLAND' : 'NON-WETLAND',
      badgeOk: determination.wetlandStatus === 'Yes'
    },
    {
      id: 'hydrology',
      label: 'Hydrology',
      subtitle: `Primary (${hydroCalc.primaryCount}) · Secondary (${hydroCalc.secondaryCount})`,
      icon: Droplets,
      badge: determination.hydroStatus,
      badgeOk: determination.hydroStatus === 'Yes'
    },
    {
      id: 'vegetation',
      label: 'Vegetation',
      subtitle: `Dom: ${vegCalc.dominancePct}% · PI: ${vegCalc.prevalenceIndex ?? 'N/A'}`,
      icon: Trees,
      badge: determination.vegStatus,
      badgeOk: determination.vegStatus === 'Yes'
    },
    {
      id: 'soil',
      label: 'Soil Profile',
      subtitle: `${data.soil.layers.length} horizon${data.soil.layers.length === 1 ? '' : 's'} logged`,
      icon: Layers,
      badge: determination.soilStatus,
      badgeOk: determination.soilStatus === 'Yes'
    }
  ];

  const currentNav = navItems.find((n) => n.id === activeSection) || navItems[0];

  // Filtered plants for modal picker (workbook Plant List, searched in Go)
  const deferredQuery = useDeferredValue(speciesQuery);
  const filteredPlants = useMemo(() => {
    if (!activeSearchStratum) return [];
    return searchPlants(deferredQuery.trim(), result.region, deferredQuery.trim() ? 40 : 25);
  }, [deferredQuery, result.region, activeSearchStratum]);

  // ==========================================================================
  // RENDER
  // ==========================================================================

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 flex flex-col font-sans pb-24">
      {/* ====================================================================
          STICKY TOP HEADER WITH HAMBURGER BUTTON & LIVE WETLAND STATUS PILL
      ==================================================================== */}
      <header className="sticky top-0 z-30 bg-slate-900 text-white shadow-md">
        <div className="max-w-3xl mx-auto px-3 sm:px-4 h-14 flex items-center justify-between gap-2">
          <div className="flex items-center gap-2.5 min-w-0">
            <button
              type="button"
              onClick={() => setSidebarOpen(true)}
              aria-label="Open navigation menu"
              className="p-2.5 -ml-1 rounded-xl text-slate-100 hover:bg-slate-800 active:bg-slate-700 transition-colors focus:outline-none focus:ring-2 focus:ring-emerald-400"
            >
              <Menu className="w-6 h-6" />
            </button>
            <div className="min-w-0">
              <div className="text-[10px] uppercase tracking-wider text-slate-400 font-semibold leading-none">
                ENG 6116-8 · {region}
              </div>
              <h1 className="text-base font-bold truncate leading-tight mt-0.5">
                {currentNav.label}
              </h1>
            </div>
          </div>

          {/* Live Wetland Status Pill */}
          <button
            type="button"
            onClick={() => setActiveSection('summary')}
            className={`px-3 py-1.5 rounded-full text-xs font-extrabold tracking-wide flex items-center gap-1.5 shrink-0 transition-all shadow-xs ${
              determination.wetlandStatus === 'Yes'
                ? 'bg-emerald-500 text-slate-950 ring-2 ring-emerald-300/60'
                : 'bg-amber-400/20 text-amber-200 border border-amber-400/40'
            }`}
          >
            {determination.wetlandStatus === 'Yes' ? (
              <CheckCircle2 className="w-3.5 h-3.5 stroke-[2.5]" />
            ) : (
              <XCircle className="w-3.5 h-3.5" />
            )}
            <span>WETLAND: {determination.wetlandStatus.toUpperCase()}</span>
          </button>
        </div>
      </header>

      {/* ====================================================================
          SLIDE-OUT SIDEBAR DRAWER + BACKDROP OVERLAY
      ==================================================================== */}
      {sidebarOpen && (
        <div className="fixed inset-0 z-50 flex">
          {/* Backdrop */}
          <div
            className="fixed inset-0 bg-slate-950/60 backdrop-blur-xs transition-opacity"
            onClick={() => setSidebarOpen(false)}
          />

          {/* Drawer Panel */}
          <aside className="relative w-80 max-w-[85vw] bg-white h-full shadow-2xl flex flex-col justify-between z-10 overflow-y-auto">
            <div>
              {/* Drawer Header */}
              <div className="p-4 bg-slate-900 text-white flex items-center justify-between">
                <div>
                  <div className="text-xs font-bold uppercase tracking-wider text-emerald-400">
                    USACE Wetland ADS
                  </div>
                  <div className="text-sm font-semibold text-slate-100 mt-0.5">
                    ENG FORM 6116-8 ({region})
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setSidebarOpen(false)}
                  aria-label="Close navigation menu"
                  className="p-2 rounded-xl text-slate-300 hover:bg-slate-800 hover:text-white"
                >
                  <X className="w-5 h-5" />
                </button>
              </div>

              {/* Active Sampling Point Mini-Banner */}
              <div className="px-4 py-3 bg-slate-100 border-b border-slate-200">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                  Active Sampling Point
                </div>
                <div className="text-sm font-bold text-slate-800 truncate mt-0.5">
                  {data.site.samplingPoint || 'Unnamed Point'}
                </div>
                <div className="text-xs text-slate-500 truncate">
                  {data.site.projectName || 'No project title entered'}
                </div>
              </div>

              {/* Navigation Links */}
              <nav className="p-3 space-y-1.5">
                {navItems.map((item, idx) => {
                  const Icon = item.icon;
                  const isActive = activeSection === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => {
                        setActiveSection(item.id);
                        setSidebarOpen(false);
                      }}
                      className={`w-full text-left p-3 rounded-xl flex items-center justify-between gap-2 transition-all ${
                        isActive
                          ? 'bg-slate-900 text-white shadow-sm'
                          : 'text-slate-700 hover:bg-slate-100 active:bg-slate-200'
                      }`}
                    >
                      <div className="flex items-center gap-3 min-w-0">
                        <div
                          className={`w-9 h-9 rounded-lg flex items-center justify-center shrink-0 ${
                            isActive ? 'bg-emerald-500 text-slate-950' : 'bg-slate-100 text-slate-600'
                          }`}
                        >
                          <Icon className="w-5 h-5" />
                        </div>
                        <div className="min-w-0">
                          <div className="text-sm font-bold truncate">
                            {idx + 1}. {item.label}
                          </div>
                          <div
                            className={`text-xs truncate ${
                              isActive ? 'text-slate-300' : 'text-slate-500'
                            }`}
                          >
                            {item.subtitle}
                          </div>
                        </div>
                      </div>

                      <span
                        className={`text-[10px] font-extrabold uppercase px-2 py-0.5 rounded-full shrink-0 ${
                          item.badgeOk
                            ? 'bg-emerald-500/20 text-emerald-700 border border-emerald-400/40'
                            : isActive
                            ? 'bg-slate-800 text-slate-300'
                            : 'bg-slate-100 text-slate-600'
                        }`}
                      >
                        {item.badge}
                      </span>
                    </button>
                  );
                })}
              </nav>
            </div>

            {/* Sidebar Footer Actions */}
            <div className="p-4 border-t border-slate-200 bg-slate-50 space-y-2">
              <div className="text-[11px] font-bold uppercase tracking-wider text-slate-400 px-1">
                Field Tools & Export
              </div>
              {[
                { ext: 'xlsm', text: 'Export Excel (USACE form)', Icon: FileSpreadsheet },
                { ext: 'pdf', text: 'Export PDF (USACE form)', Icon: FileText }
              ].map(({ ext, text, Icon }) => (
                <button
                  key={ext}
                  type="button"
                  disabled={exporting !== null}
                  onClick={() => handleExportForm(ext)}
                  className="w-full py-2.5 px-3 rounded-xl bg-emerald-600 hover:bg-emerald-700 disabled:opacity-60 text-white text-sm font-semibold flex items-center justify-center gap-2 shadow-xs"
                >
                  <Icon className="w-4 h-4" />
                  {exporting === ext ? 'Preparing file…' : text}
                </button>
              ))}
              <button
                type="button"
                onClick={handleExportJSON}
                className="w-full py-2.5 px-3 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-semibold flex items-center justify-center gap-2 shadow-xs"
              >
                <Download className="w-4 h-4" />
                Export Field Record (JSON)
              </button>
              <button
                type="button"
                onClick={handleLoadSample}
                className="w-full py-2.5 px-3 rounded-xl bg-white hover:bg-slate-100 text-slate-700 border border-slate-300 text-sm font-semibold flex items-center justify-center gap-2"
              >
                <Sparkles className="w-4 h-4 text-amber-500" />
                Load Sample Wetland Site
              </button>
              <button
                type="button"
                onClick={handleResetBlank}
                className="w-full py-2 px-3 rounded-xl text-rose-600 hover:bg-rose-50 text-xs font-semibold flex items-center justify-center gap-1.5"
              >
                <RotateCcw className="w-3.5 h-3.5" />
                Clear Form / New Point
              </button>
              <div className="text-[11px] text-center text-slate-400 pt-1 flex items-center justify-center gap-1">
                <Save className="w-3 h-3" /> Auto-saved offline to device
              </div>
            </div>
          </aside>
        </div>
      )}

      {/* ====================================================================
          TOAST NOTIFICATION BANNER
      ==================================================================== */}
      {toastMessage && (
        <div className="fixed bottom-20 left-1/2 -translate-x-1/2 z-40 max-w-md w-[92vw]">
          <div className="bg-slate-900 text-white text-xs sm:text-sm font-medium px-4 py-3 rounded-2xl shadow-xl border border-slate-700 flex items-center justify-between gap-3">
            <span>{toastMessage}</span>
            <button
              type="button"
              onClick={() => setToastMessage(null)}
              className="text-slate-400 hover:text-white shrink-0"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      )}

      {/* ====================================================================
          MAIN CONTENT CONTAINER
      ==================================================================== */}
      <main className="flex-1 max-w-3xl w-full mx-auto px-3 sm:px-4 pt-4 space-y-4">
        {/* ------------------------------------------------------------------
            SECTION 1: SITE METADATA & SUMMARY OF FINDINGS
        ------------------------------------------------------------------ */}
        {activeSection === 'summary' && (
          <>
            {/* Live Three-Parameter Determination Hero Card */}
            <section
              className={`rounded-2xl p-4 sm:p-5 border-2 shadow-xs transition-colors ${
                determination.wetlandStatus === 'Yes'
                  ? 'bg-emerald-50/90 border-emerald-500'
                  : 'bg-white border-slate-200'
              }`}
            >
              <div className="flex items-start justify-between gap-3">
                <div>
                  <span className="text-xs font-bold uppercase tracking-wider text-slate-500">
                    Summary of Findings
                  </span>
                  <h2 className="text-xl font-extrabold text-slate-900 mt-0.5">
                    Sampled Area Within a Wetland?
                  </h2>
                </div>
                <div
                  className={`px-3.5 py-1.5 rounded-xl text-sm font-extrabold ${
                    determination.wetlandStatus === 'Yes'
                      ? 'bg-emerald-600 text-white'
                      : 'bg-slate-200 text-slate-800'
                  }`}
                >
                  {determination.wetlandStatus.toUpperCase()}
                </div>
              </div>

              <p className="text-xs text-slate-600 mt-1.5">
                All three parameters (Hydrophytic Vegetation, Hydric Soil, and Wetland Hydrology) must be{' '}
                <strong>Yes</strong> for a positive wetland determination.
              </p>

              {/* 3 Parameter Cards */}
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 mt-4">
                {[
                  {
                    key: 'veg',
                    title: 'Hydrophytic Veg',
                    status: determination.vegStatus,
                    detail: `Dom: ${vegCalc.dominancePct}% | PI: ${vegCalc.prevalenceIndex ?? 'N/A'}`,
                    target: 'vegetation'
                  },
                  {
                    key: 'soil',
                    title: 'Hydric Soil',
                    status: determination.soilStatus,
                    detail: `${
                      Object.values(soilCalc.resolvedIndicators).filter((v) => v === 'X').length
                    } indicator(s) met`,
                    target: 'soil'
                  },
                  {
                    key: 'hydro',
                    title: 'Wetland Hydrology',
                    status: determination.hydroStatus,
                    detail: `Pri: ${hydroCalc.primaryCount} | Sec: ${hydroCalc.secondaryCount}`,
                    target: 'hydrology'
                  }
                ].map((param) => {
                  const isYes = param.status === 'Yes';
                  const isOverride = data.overrides[param.key] !== null;
                  return (
                    <div
                      key={param.key}
                      className={`p-3 rounded-xl border bg-white flex flex-col justify-between ${
                        isYes ? 'border-emerald-300' : 'border-slate-200'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <button
                          type="button"
                          onClick={() => setActiveSection(param.target)}
                          className="text-left group"
                        >
                          <div className="text-xs font-bold text-slate-800 group-hover:text-emerald-700 flex items-center gap-1">
                            {param.title}
                            <ChevronRight className="w-3.5 h-3.5 text-slate-400" />
                          </div>
                          <div className="text-[11px] text-slate-500 mt-0.5">{param.detail}</div>
                        </button>
                        <span
                          className={`px-2.5 py-1 rounded-lg text-xs font-extrabold ${
                            isYes
                              ? 'bg-emerald-100 text-emerald-800'
                              : param.status === 'Undetermined'
                              ? 'bg-amber-100 text-amber-800'
                              : 'bg-slate-100 text-slate-700'
                          }`}
                        >
                          {param.status}
                        </span>
                      </div>

                      {/* Manual Override Pill Bar */}
                      <div className="mt-2.5 pt-2 border-t border-slate-100 flex items-center justify-between text-[11px]">
                        <span className="text-slate-400">
                          {isOverride ? 'Manual override' : 'Auto-computed'}
                        </span>
                        <div className="flex gap-1">
                          {['Yes', 'No'].map((ovVal) => (
                            <button
                              key={ovVal}
                              type="button"
                              onClick={() => updateOverride(param.key, ovVal)}
                              className={`px-2 py-0.5 rounded font-semibold ${
                                data.overrides[param.key] === ovVal
                                  ? 'bg-indigo-600 text-white'
                                  : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
                              }`}
                            >
                              {ovVal}
                            </button>
                          ))}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>

              {/* Overall Wetland Override */}
              <div className="mt-3 pt-3 border-t border-slate-200/80 flex items-center justify-between flex-wrap gap-2">
                <span className="text-xs font-medium text-slate-600">
                  Override Overall Wetland Determination:
                </span>
                <div className="flex items-center gap-1.5">
                  {['Yes', 'No'].map((val) => (
                    <button
                      key={val}
                      type="button"
                      onClick={() => updateOverride('wetland', val)}
                      className={`px-3 py-1 rounded-lg text-xs font-bold ${
                        data.overrides.wetland === val
                          ? 'bg-indigo-600 text-white'
                          : 'bg-white border border-slate-300 text-slate-700'
                      }`}
                    >
                      Force {val}
                    </button>
                  ))}
                </div>
              </div>
            </section>

            {/* Site & Project Identification Card */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-4">
              <div className="flex items-center justify-between">
                <h3 className="text-base font-bold text-slate-900">Site & Sampling Identification</h3>
                <span className="text-xs font-semibold px-2.5 py-1 rounded-full bg-slate-100 text-slate-700">
                  Region: {region}
                </span>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Project / Site Name
                  </label>
                  <input
                    type="text"
                    value={data.site.projectName}
                    onChange={(e) => updateSite('projectName', e.target.value)}
                    placeholder="e.g. Oak Ridge Solar Array"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 outline-none"
                  />
                </div>

                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Sampling Point ID
                  </label>
                  <input
                    type="text"
                    value={data.site.samplingPoint}
                    onChange={(e) => updateSite('samplingPoint', e.target.value)}
                    placeholder="e.g. DP-1 / WET-A"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 outline-none"
                  />
                </div>

                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    City / County
                  </label>
                  <input
                    type="text"
                    value={data.site.cityCounty}
                    onChange={(e) => updateSite('cityCounty', e.target.value)}
                    placeholder="e.g. Amherst / Hampshire Co."
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 focus:ring-2 focus:ring-emerald-200 outline-none"
                  />
                </div>

                <div className="grid grid-cols-2 gap-2.5">
                  <div>
                    <label className="block text-xs font-semibold text-slate-600 mb-1">State</label>
                    <select
                      value={data.site.state}
                      onChange={(e) => updateSite('state', e.target.value)}
                      className="w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm bg-white focus:border-emerald-500 outline-none"
                    >
                      {catalog.states.map((st) => (
                        <option key={st} value={st}>
                          {st}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div>
                    <label className="block text-xs font-semibold text-slate-600 mb-1">
                      Sampling Date
                    </label>
                    <input
                      type="date"
                      value={data.site.samplingDate}
                      onChange={(e) => updateSite('samplingDate', e.target.value)}
                      className="w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-500 outline-none"
                    />
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Applicant / Owner
                  </label>
                  <input
                    type="text"
                    value={data.site.applicantOwner}
                    onChange={(e) => updateSite('applicantOwner', e.target.value)}
                    placeholder="Owner or agency name"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                  />
                </div>

                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Investigator(s)
                  </label>
                  <input
                    type="text"
                    value={data.site.investigators}
                    onChange={(e) => updateSite('investigators', e.target.value)}
                    placeholder="Field scientist initials / names"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                  />
                </div>

                <div className="sm:col-span-2">
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Subregion (LRR / MLRA)
                  </label>
                  <select
                    value={data.site.subregion}
                    onChange={(e) => updateSite('subregion', e.target.value)}
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm bg-white focus:border-emerald-500 outline-none"
                  >
                    {catalog.subregions.map((sr) => (
                      <option key={sr} value={sr}>
                        {sr}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Landform & Local Relief
                  </label>
                  <div className="grid grid-cols-2 gap-2">
                    <input
                      type="text"
                      value={data.site.landform}
                      onChange={(e) => updateSite('landform', e.target.value)}
                      placeholder="Landform"
                      className="w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-500 outline-none"
                    />
                    <input
                      type="text"
                      value={data.site.localRelief}
                      onChange={(e) => updateSite('localRelief', e.target.value)}
                      placeholder="Concave / Flat"
                      className="w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-500 outline-none"
                    />
                  </div>
                </div>

                <div className="grid grid-cols-2 gap-2">
                  <div>
                    <label className="block text-xs font-semibold text-slate-600 mb-1">Slope (%)</label>
                    <input
                      type="number"
                      inputMode="decimal"
                      value={data.site.slopePct}
                      onChange={(e) => updateSite('slopePct', e.target.value)}
                      placeholder="0-2"
                      className="w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-500 outline-none"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-semibold text-slate-600 mb-1">
                      NWI Class
                    </label>
                    <input
                      type="text"
                      value={data.site.nwiClassification}
                      onChange={(e) => updateSite('nwiClassification', e.target.value)}
                      placeholder="e.g. PFO1E"
                      className="w-full rounded-xl border border-slate-300 px-3 py-2.5 text-sm focus:border-emerald-500 outline-none"
                    />
                  </div>
                </div>

                {/* Coordinates + GPS Capture */}
                <div className="sm:col-span-2 bg-slate-50 p-3 rounded-xl border border-slate-200 space-y-2.5">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-bold text-slate-700">Coordinates (Decimal Degrees)</span>
                    <button
                      type="button"
                      onClick={handleCaptureGPS}
                      className="px-2.5 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-900 text-white text-xs font-semibold flex items-center gap-1.5"
                    >
                      <MapPin className="w-3.5 h-3.5 text-emerald-400" />
                      Use Phone GPS
                    </button>
                  </div>
                  <div className="grid grid-cols-2 gap-2.5">
                    <input
                      type="text"
                      inputMode="decimal"
                      value={data.site.latitude}
                      onChange={(e) => updateSite('latitude', e.target.value)}
                      placeholder="Latitude (e.g. 42.2589)"
                      className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm focus:border-emerald-500 outline-none"
                    />
                    <input
                      type="text"
                      inputMode="decimal"
                      value={data.site.longitude}
                      onChange={(e) => updateSite('longitude', e.target.value)}
                      placeholder="Longitude (e.g. -72.5748)"
                      className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm focus:border-emerald-500 outline-none"
                    />
                  </div>
                </div>

                <div className="sm:col-span-2">
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Soil Map Unit Name
                  </label>
                  <input
                    type="text"
                    value={data.site.soilMapUnit}
                    onChange={(e) => updateSite('soilMapUnit', e.target.value)}
                    placeholder="NRCS Web Soil Survey map unit"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                  />
                </div>
              </div>
            </section>

            {/* Site Conditions & Disturbances */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <h3 className="text-base font-bold text-slate-900">Site Conditions</h3>

              <YesNoToggle
                label="Are climatic / hydrologic conditions on the site typical for this time of year?"
                value={data.site.climaticTypical}
                onChange={(v) => updateSite('climaticTypical', v)}
              />

              <YesNoToggle
                label="Are 'Normal Circumstances' present?"
                value={data.site.normalCircumstances}
                onChange={(v) => updateSite('normalCircumstances', v)}
              />

              <div className="pt-2 space-y-3">
                <div>
                  <div className="text-xs font-bold uppercase tracking-wider text-slate-500 mb-2">
                    Significantly Disturbed Parameters
                  </div>
                  <div className="grid grid-cols-3 gap-2">
                    {[
                      { field: 'disturbedVeg', label: 'Vegetation' },
                      { field: 'disturbedSoil', label: 'Soil' },
                      { field: 'disturbedHydro', label: 'Hydrology' }
                    ].map((item) => {
                      const active = data.site[item.field];
                      return (
                        <button
                          key={item.field}
                          type="button"
                          onClick={() => updateSite(item.field, !active)}
                          className={`py-2.5 px-2 rounded-xl text-xs font-bold border transition-all ${
                            active
                              ? 'bg-amber-100 border-amber-500 text-amber-900'
                              : 'bg-slate-50 border-slate-200 text-slate-600'
                          }`}
                        >
                          {active ? '✓ ' : ''}
                          {item.label}
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div>
                  <div className="text-xs font-bold uppercase tracking-wider text-slate-500 mb-2">
                    Naturally Problematic Parameters
                  </div>
                  <div className="grid grid-cols-3 gap-2">
                    {[
                      { field: 'problematicVeg', label: 'Vegetation' },
                      { field: 'problematicSoil', label: 'Soil' },
                      { field: 'problematicHydro', label: 'Hydrology' }
                    ].map((item) => {
                      const active = data.site[item.field];
                      return (
                        <button
                          key={item.field}
                          type="button"
                          onClick={() => updateSite(item.field, !active)}
                          className={`py-2.5 px-2 rounded-xl text-xs font-bold border transition-all ${
                            active
                              ? 'bg-amber-100 border-amber-500 text-amber-900'
                              : 'bg-slate-50 border-slate-200 text-slate-600'
                          }`}
                        >
                          {active ? '✓ ' : ''}
                          {item.label}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>

              <div className="pt-2">
                <label className="block text-xs font-semibold text-slate-600 mb-1">
                  Summary Remarks
                </label>
                <textarea
                  rows={3}
                  value={data.site.summaryRemarks}
                  onChange={(e) => updateSite('summaryRemarks', e.target.value)}
                  placeholder="General site notes, boundary rationale, or disturbance notes..."
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                />
              </div>
            </section>
          </>
        )}

        {/* ------------------------------------------------------------------
            SECTION 2: HYDROLOGY
        ------------------------------------------------------------------ */}
        {activeSection === 'hydrology' && (
          <>
            {/* Status Banner */}
            <div
              className={`p-4 rounded-2xl border flex items-center justify-between ${
                determination.hydroStatus === 'Yes'
                  ? 'bg-emerald-50 border-emerald-400 text-emerald-950'
                  : 'bg-white border-slate-200 text-slate-800'
              }`}
            >
              <div>
                <div className="text-xs font-bold uppercase tracking-wider text-slate-500">
                  Hydrology Determination
                </div>
                <div className="text-lg font-extrabold mt-0.5">
                  Wetland Hydrology Present: {determination.hydroStatus}
                </div>
                <div className="text-xs text-slate-600 mt-0.5">
                  Requires ≥ 1 Primary ({hydroCalc.primaryCount} active) OR ≥ 2 Secondary ({hydroCalc.secondaryCount} active)
                </div>
              </div>
              <Droplets
                className={`w-8 h-8 shrink-0 ${
                  determination.hydroStatus === 'Yes' ? 'text-emerald-600' : 'text-slate-400'
                }`}
              />
            </div>

            {/* Field Observations */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <h3 className="text-base font-bold text-slate-900">Field Observations</h3>

              {[
                {
                  label: 'Surface Water Present?',
                  sub: 'Auto-suggests A1 when Yes',
                  presentField: 'surfaceWaterPresent',
                  depthField: 'surfaceWaterDepth'
                },
                {
                  label: 'Water Table Present?',
                  sub: 'Auto-suggests A2 if ≤ 12 in. (C2 if 12–24 in.)',
                  presentField: 'waterTablePresent',
                  depthField: 'waterTableDepth'
                },
                {
                  label: 'Saturation Present?',
                  sub: 'Auto-suggests A3 if ≤ 12 in.',
                  presentField: 'saturationPresent',
                  depthField: 'saturationDepth'
                }
              ].map((obs) => {
                const isPresent = data.hydrology[obs.presentField] === 'Yes';
                return (
                  <div
                    key={obs.presentField}
                    className="p-3 rounded-xl bg-slate-50 border border-slate-200 space-y-2.5"
                  >
                    <YesNoToggle
                      label={obs.label}
                      sublabel={obs.sub}
                      value={data.hydrology[obs.presentField]}
                      onChange={(val) =>
                        setData((prev) => ({
                          ...prev,
                          hydrology: { ...prev.hydrology, [obs.presentField]: val }
                        }))
                      }
                    />
                    {isPresent && (
                      <div className="flex items-center justify-between gap-3 pt-1">
                        <label className="text-xs font-semibold text-slate-700">
                          Depth from soil surface (inches):
                        </label>
                        <input
                          type="number"
                          inputMode="decimal"
                          min="0"
                          step="0.5"
                          value={data.hydrology[obs.depthField]}
                          onChange={(e) =>
                            setData((prev) => ({
                              ...prev,
                              hydrology: { ...prev.hydrology, [obs.depthField]: e.target.value }
                            }))
                          }
                          placeholder="e.g. 6"
                          className="w-28 rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm font-bold text-right focus:border-emerald-500 outline-none"
                        />
                      </div>
                    )}
                  </div>
                );
              })}
            </section>

            {/* Primary Indicators */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-base font-bold text-slate-900">Primary Indicators</h3>
                  <p className="text-xs text-slate-500">Minimum of 1 required</p>
                </div>
                <span className="px-2.5 py-1 rounded-full text-xs font-bold bg-slate-100 text-slate-800">
                  {hydroCalc.primaryCount} Checked
                </span>
              </div>

              <div className="space-y-2">
                {PRIMARY_HYDROLOGY_INDICATORS.map((ind) => (
                  <IndicatorCheckboxRow
                    key={ind.code}
                    code={ind.code}
                    label={ind.label}
                    state={hydroCalc.resolved[ind.code]}
                    computed={hydroCalc.computed[ind.code]}
                    isOverridden={data.hydrology.indicatorOverrides[ind.code] !== undefined}
                    onToggle={() => toggleHydroIndicator(ind.code)}
                    onReset={() => resetHydroIndicator(ind.code)}
                  />
                ))}
              </div>
            </section>

            {/* Secondary Indicators */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <div className="flex items-center justify-between">
                <div>
                  <h3 className="text-base font-bold text-slate-900">Secondary Indicators</h3>
                  <p className="text-xs text-slate-500">Minimum of 2 required (if no Primary)</p>
                </div>
                <span className="px-2.5 py-1 rounded-full text-xs font-bold bg-slate-100 text-slate-800">
                  {hydroCalc.secondaryCount} Checked
                </span>
              </div>

              <div className="space-y-2">
                {SECONDARY_HYDROLOGY_INDICATORS.map((ind) => (
                  <IndicatorCheckboxRow
                    key={ind.code}
                    code={ind.code}
                    label={ind.label}
                    state={hydroCalc.resolved[ind.code]}
                    computed={hydroCalc.computed[ind.code]}
                    isOverridden={data.hydrology.indicatorOverrides[ind.code] !== undefined}
                    onToggle={() => toggleHydroIndicator(ind.code)}
                    onReset={() => resetHydroIndicator(ind.code)}
                    badgeText={ind.code === 'D5' ? 'Auto-evaluated from Vegetation' : undefined}
                  />
                ))}
              </div>
            </section>

            {/* Hydrology Remarks */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <h3 className="text-base font-bold text-slate-900">Hydrology Remarks & Recorded Data</h3>
              <div>
                <label className="block text-xs font-semibold text-slate-600 mb-1">
                  Recorded Data (Stream gauge, aerial photos, tide tables)
                </label>
                <input
                  type="text"
                  value={data.hydrology.recordedData}
                  onChange={(e) =>
                    setData((prev) => ({
                      ...prev,
                      hydrology: { ...prev.hydrology, recordedData: e.target.value }
                    }))
                  }
                  placeholder="Describe available hydrologic records..."
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-slate-600 mb-1">Remarks</label>
                <textarea
                  rows={3}
                  value={data.hydrology.remarks}
                  onChange={(e) =>
                    setData((prev) => ({
                      ...prev,
                      hydrology: { ...prev.hydrology, remarks: e.target.value }
                    }))
                  }
                  placeholder="Field observations of inundation, saturation, or drainage patterns..."
                  className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                />
              </div>
            </section>
          </>
        )}

        {/* ------------------------------------------------------------------
            SECTION 3: VEGETATION (50/20 DOMINANCE & PREVALENCE INDEX)
        ------------------------------------------------------------------ */}
        {activeSection === 'vegetation' && (
          <>
            {/* Live Vegetation Tests Summary Card */}
            <section
              className={`rounded-2xl p-4 sm:p-5 border space-y-3 ${
                determination.vegStatus === 'Yes'
                  ? 'bg-emerald-50 border-emerald-400'
                  : 'bg-white border-slate-200'
              }`}
            >
              <div className="flex items-center justify-between">
                <div>
                  <div className="text-xs font-bold uppercase tracking-wider text-slate-500">
                    Hydrophytic Vegetation
                  </div>
                  <div className="text-lg font-extrabold text-slate-900">
                    Present: {determination.vegStatus}
                  </div>
                </div>
                <Trees
                  className={`w-8 h-8 ${
                    determination.vegStatus === 'Yes' ? 'text-emerald-600' : 'text-slate-400'
                  }`}
                />
              </div>

              {/* Test Metrics Grid */}
              <div className="grid grid-cols-2 gap-2.5">
                <div className="bg-white p-3 rounded-xl border border-slate-200">
                  <div className="text-[11px] font-bold uppercase text-slate-500">
                    2. Dominance Test
                  </div>
                  <div className="text-xl font-extrabold text-slate-900 mt-0.5">
                    {vegCalc.dominancePct}%
                  </div>
                  <div className="text-xs text-slate-600">
                    {vegCalc.hydroDominants} / {vegCalc.totalDominants} dominants (must be &gt;50%)
                  </div>
                  <div className="mt-1.5">
                    <span
                      className={`text-[11px] font-bold px-2 py-0.5 rounded-full ${
                        vegCalc.dominanceTestPassed
                          ? 'bg-emerald-100 text-emerald-800'
                          : 'bg-slate-100 text-slate-600'
                      }`}
                    >
                      {vegCalc.dominanceTestPassed ? '✓ Passed' : 'Not Met'}
                    </span>
                  </div>
                </div>

                <div className="bg-white p-3 rounded-xl border border-slate-200">
                  <div className="text-[11px] font-bold uppercase text-slate-500">
                    3. Prevalence Index
                  </div>
                  <div className="text-xl font-extrabold text-slate-900 mt-0.5">
                    {vegCalc.prevalenceIndex !== null ? vegCalc.prevalenceIndex.toFixed(2) : 'N/A'}
                  </div>
                  <div className="text-xs text-slate-600">
                    Target ≤ 3.00 ({Math.round(vegCalc.ratedRatio * 100)}% cover rated)
                  </div>
                  <div className="mt-1.5">
                    <span
                      className={`text-[11px] font-bold px-2 py-0.5 rounded-full ${
                        determination.piIndicatorChecked
                          ? 'bg-emerald-100 text-emerald-800'
                          : 'bg-slate-100 text-slate-600'
                      }`}
                    >
                      {determination.piIndicatorChecked
                        ? '✓ Passed'
                        : vegCalc.prevalenceIndex !== null && vegCalc.prevalenceIndex <= 3.0
                        ? 'Needs Soil+Hydro'
                        : 'Not Met'}
                    </span>
                  </div>
                </div>
              </div>

              {/* Additional Vegetation Indicators (Rapid Test, Morphological, Problematic) */}
              <div className="space-y-2 pt-1">
                <label className="flex items-center justify-between p-3 rounded-xl bg-white border border-slate-200 cursor-pointer">
                  <div>
                    <div className="text-sm font-semibold text-slate-800">
                      1. Rapid Test for Hydrophytic Vegetation
                    </div>
                    <div className="text-xs text-slate-500">
                      {vegCalc.allDominantsOblOrFacw
                        ? 'All dominant species are OBL or FACW'
                        : 'Warning: Not all dominants are OBL or FACW'}
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    checked={data.vegetation.rapidTest}
                    onChange={(e) => {
                      const checked = e.target.checked;
                      if (checked && !vegCalc.allDominantsOblOrFacw) {
                        showToast('Warning: Rapid Test requires all dominant species to be OBL or FACW.');
                      }
                      setData((prev) => ({
                        ...prev,
                        vegetation: { ...prev.vegetation, rapidTest: checked }
                      }));
                    }}
                    className="w-5 h-5 accent-emerald-600 rounded"
                  />
                </label>

                <label className="flex items-center justify-between p-3 rounded-xl bg-white border border-slate-200 cursor-pointer">
                  <div>
                    <div className="text-sm font-semibold text-slate-800">
                      4. Morphological Adaptations
                    </div>
                    <div className="text-xs text-slate-500">
                      Requires Hydric Soil & Wetland Hydrology present
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    checked={data.vegetation.morphologicalAdaptations}
                    onChange={(e) => {
                      const checked = e.target.checked;
                      if (checked && !determination.bp29Met) {
                        showToast('Warning: Hydric soil & hydrology gate is not currently met.');
                      }
                      setData((prev) => ({
                        ...prev,
                        vegetation: { ...prev.vegetation, morphologicalAdaptations: checked }
                      }));
                    }}
                    className="w-5 h-5 accent-emerald-600 rounded"
                  />
                </label>

                <label className="flex items-center justify-between p-3 rounded-xl bg-white border border-slate-200 cursor-pointer">
                  <div>
                    <div className="text-sm font-semibold text-slate-800">
                      Problematic Hydrophytic Vegetation
                    </div>
                    <div className="text-xs text-slate-500">
                      Requires Hydric Soil & Wetland Hydrology present
                    </div>
                  </div>
                  <input
                    type="checkbox"
                    checked={data.vegetation.problematicVegetation}
                    onChange={(e) => {
                      const checked = e.target.checked;
                      if (checked && !determination.bp29Met) {
                        showToast('Warning: Hydric soil & hydrology gate is not currently met.');
                      }
                      setData((prev) => ({
                        ...prev,
                        vegetation: { ...prev.vegetation, problematicVegetation: checked }
                      }));
                    }}
                    className="w-5 h-5 accent-emerald-600 rounded"
                  />
                </label>
              </div>
            </section>

            {/* Four Stratum Cards */}
            {STRATA_CONFIG.map((stratum) => {
              const entries = vegCalc.resolvedEntries[stratum.key] || [];
              const domInfo = vegCalc.stratumDominance[stratum.key];

              return (
                <section
                  key={stratum.key}
                  className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <h3 className="text-base font-bold text-slate-900">{stratum.label}</h3>
                      <p className="text-xs text-slate-500">{stratum.rule}</p>
                    </div>
                    <div className="text-right shrink-0">
                      <div className="text-xs font-bold text-slate-800">
                        Total: {domInfo.totalCover}%
                      </div>
                      {domInfo.totalCover > 0 && !domInfo.skipped && (
                        <div className="text-[11px] text-slate-500">
                          50%: {domInfo.threshold50.toFixed(1)}% · 20%: {domInfo.threshold20.toFixed(1)}%
                        </div>
                      )}
                      {domInfo.totalCover > 0 && domInfo.skipped && (
                        <div className="text-[11px] text-amber-700 font-medium">
                          &lt;5% cover (skipped)
                        </div>
                      )}
                    </div>
                  </div>

                  {/* Plot Size Input */}
                  <div className="flex items-center justify-between gap-2 bg-slate-50 px-3 py-2 rounded-xl border border-slate-200">
                    <span className="text-xs font-semibold text-slate-600">Plot Size:</span>
                    <input
                      type="text"
                      value={data.vegetation.plotSizes[stratum.key]}
                      onChange={(e) =>
                        setData((prev) => ({
                          ...prev,
                          vegetation: {
                            ...prev.vegetation,
                            plotSizes: { ...prev.vegetation.plotSizes, [stratum.key]: e.target.value }
                          }
                        }))
                      }
                      className="text-xs font-semibold text-right bg-transparent text-slate-800 focus:outline-none w-36"
                    />
                  </div>

                  {/* Species List */}
                  {entries.length === 0 ? (
                    <div className="text-center py-4 text-xs text-slate-400 border border-dashed border-slate-200 rounded-xl">
                      No species recorded in {stratum.label.toLowerCase()}
                    </div>
                  ) : (
                    <div className="space-y-2.5">
                      {entries.map((entry) => {
                        const isDominant = domInfo.dominantIds.has(entry.id);
                        return (
                          <div
                            key={entry.id}
                            className={`p-3 rounded-xl border transition-all space-y-2.5 ${
                              isDominant
                                ? 'bg-emerald-50/60 border-emerald-300'
                                : 'bg-slate-50/70 border-slate-200'
                            }`}
                          >
                            <div className="flex items-start justify-between gap-2">
                              <div className="flex-1 min-w-0">
                                <input
                                  type="text"
                                  value={entry.species}
                                  onChange={(e) =>
                                    updateVegEntry(stratum.key, entry.id, 'species', e.target.value)
                                  }
                                  placeholder="Scientific or common name"
                                  className="w-full font-semibold text-sm text-slate-900 bg-white rounded-lg border border-slate-300 px-2.5 py-1.5 focus:border-emerald-500 outline-none"
                                />
                              </div>
                              <button
                                type="button"
                                onClick={() => removeVegEntry(stratum.key, entry.id)}
                                aria-label="Remove species"
                                className="p-2 text-slate-400 hover:text-rose-600 rounded-lg"
                              >
                                <Trash2 className="w-4 h-4" />
                              </button>
                            </div>

                            {/* Cover %, Status Selector, and Dominant Badge */}
                            <div className="flex items-center justify-between gap-2 flex-wrap">
                              <div className="flex items-center gap-1.5">
                                <label className="text-xs font-semibold text-slate-600">Cover %:</label>
                                <input
                                  type="number"
                                  inputMode="numeric"
                                  min="0"
                                  max="100"
                                  value={entry.cover}
                                  onChange={(e) =>
                                    updateVegEntry(stratum.key, entry.id, 'cover', e.target.value)
                                  }
                                  className="w-20 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-sm font-bold text-center focus:border-emerald-500 outline-none"
                                />
                              </div>

                              <div className="flex items-center gap-2">
                                <select
                                  value={entry.statusOverride || entry.lookupStatus}
                                  onChange={(e) =>
                                    updateVegEntry(
                                      stratum.key,
                                      entry.id,
                                      'statusOverride',
                                      e.target.value === entry.lookupStatus ? '' : e.target.value
                                    )
                                  }
                                  className={`text-xs font-extrabold px-2.5 py-1.5 rounded-lg border outline-none ${
                                    STATUS_BADGE_COLORS[entry.effectiveStatus] || STATUS_BADGE_COLORS.NI
                                  }`}
                                >
                                  {INDICATOR_STATUSES.map((st) => (
                                    <option key={st} value={st}>
                                      {st}
                                    </option>
                                  ))}
                                </select>

                                {isDominant && (
                                  <span className="px-2.5 py-1 rounded-lg bg-emerald-600 text-white text-[11px] font-extrabold tracking-wide">
                                    DOMINANT
                                  </span>
                                )}
                              </div>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  )}

                  {/* Add Species Action Buttons */}
                  <div className="flex gap-2 pt-1">
                    <button
                      type="button"
                      onClick={() => {
                        setActiveSearchStratum(stratum.key);
                        setSpeciesQuery('');
                      }}
                      className="flex-1 py-2.5 px-3 rounded-xl bg-slate-900 hover:bg-slate-800 text-white text-xs font-bold flex items-center justify-center gap-1.5"
                    >
                      <Search className="w-3.5 h-3.5 text-emerald-400" />
                      Search Plant List
                    </button>
                    <button
                      type="button"
                      onClick={() => addSpeciesToStratum(stratum.key, '')}
                      className="py-2.5 px-3 rounded-xl bg-slate-100 hover:bg-slate-200 text-slate-800 text-xs font-bold flex items-center justify-center gap-1"
                    >
                      <Plus className="w-3.5 h-3.5" />
                      Custom
                    </button>
                  </div>
                </section>
              );
            })}

            {/* Vegetation Remarks */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-2">
              <h3 className="text-base font-bold text-slate-900">Vegetation Remarks</h3>
              <textarea
                rows={3}
                value={data.vegetation.remarks}
                onChange={(e) =>
                  setData((prev) => ({
                    ...prev,
                    vegetation: { ...prev.vegetation, remarks: e.target.value }
                  }))
                }
                placeholder="Notes on plant community structure, seasonal dormancy, or non-native dominance..."
                className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
              />
            </section>
          </>
        )}

        {/* ------------------------------------------------------------------
            SECTION 4: SOIL PROFILE & HYDRIC INDICATORS
        ------------------------------------------------------------------ */}
        {activeSection === 'soil' && (
          <>
            {/* Hydric Soil Status Header */}
            <div
              className={`p-4 rounded-2xl border flex items-center justify-between ${
                determination.soilStatus === 'Yes'
                  ? 'bg-emerald-50 border-emerald-400 text-emerald-950'
                  : 'bg-white border-slate-200 text-slate-800'
              }`}
            >
              <div>
                <div className="text-xs font-bold uppercase tracking-wider text-slate-500">
                  Soil Determination
                </div>
                <div className="text-lg font-extrabold mt-0.5">
                  Hydric Soil Present: {determination.soilStatus}
                </div>
                <div className="text-xs text-slate-600 mt-0.5">
                  Auto-evaluates Munsell depletion, gleying & redox contrast
                </div>
              </div>
              <Layers
                className={`w-8 h-8 shrink-0 ${
                  determination.soilStatus === 'Yes' ? 'text-emerald-600' : 'text-slate-400'
                }`}
              />
            </div>

            {/* Depth Validation Warnings */}
            {soilCalc.validationErrors.length > 0 && (
              <div className="p-3.5 rounded-2xl bg-amber-50 border border-amber-400 text-amber-950 space-y-1">
                <div className="text-xs font-bold flex items-center gap-1.5">
                  <AlertTriangle className="w-4 h-4 text-amber-600 shrink-0" />
                  Horizon Depth Check
                </div>
                {soilCalc.validationErrors.map((err, i) => (
                  <div key={i} className="text-xs pl-5">
                    • {err}
                  </div>
                ))}
              </div>
            )}

            {/* Soil Horizon Cards */}
            <section className="space-y-3">
              <div className="flex items-center justify-between px-1">
                <h3 className="text-base font-bold text-slate-900">Soil Profile Horizons</h3>
                <button
                  type="button"
                  onClick={addSoilLayer}
                  className="px-3 py-2 rounded-xl bg-slate-900 hover:bg-slate-800 text-white text-xs font-bold flex items-center gap-1.5"
                >
                  <Plus className="w-4 h-4 text-emerald-400" />
                  Add Horizon
                </button>
              </div>

              {data.soil.layers.map((layer, index) => {
                const mInfo = getMunsellInfo(layer.matrixColor);
                return (
                  <div
                    key={layer.id}
                    className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3.5"
                  >
                    {/* Card Header: Horizon Number & Depth Range */}
                    <div className="flex items-center justify-between gap-2 pb-2.5 border-b border-slate-100">
                      <div className="flex items-center gap-2">
                        <span className="px-2.5 py-1 rounded-lg bg-slate-900 text-white text-xs font-extrabold">
                          Horizon {index + 1}
                        </span>
                        <span className="text-xs font-semibold text-slate-500">
                          {layer.depthStart || '?'}" – {layer.depthEnd || '?'}"
                        </span>
                      </div>
                      {data.soil.layers.length > 1 && (
                        <button
                          type="button"
                          onClick={() => removeSoilLayer(layer.id)}
                          aria-label="Delete horizon"
                          className="p-1.5 text-slate-400 hover:text-rose-600 rounded-lg"
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      )}
                    </div>

                    {/* Depth Start / End & Texture */}
                    <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
                      <div>
                        <label className="block text-xs font-semibold text-slate-600 mb-1">
                          Top Depth (in)
                        </label>
                        <input
                          type="number"
                          inputMode="decimal"
                          value={layer.depthStart}
                          onChange={(e) => updateSoilLayer(layer.id, 'depthStart', e.target.value)}
                          className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm font-bold focus:border-emerald-500 outline-none"
                        />
                      </div>
                      <div>
                        <label className="block text-xs font-semibold text-slate-600 mb-1">
                          Bottom Depth (in)
                        </label>
                        <input
                          type="number"
                          inputMode="decimal"
                          value={layer.depthEnd}
                          onChange={(e) => updateSoilLayer(layer.id, 'depthEnd', e.target.value)}
                          className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm font-bold focus:border-emerald-500 outline-none"
                        />
                      </div>
                      <div className="col-span-2 sm:col-span-1">
                        <label className="block text-xs font-semibold text-slate-600 mb-1">
                          Texture
                        </label>
                        <select
                          value={layer.texture}
                          onChange={(e) => updateSoilLayer(layer.id, 'texture', e.target.value)}
                          className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm bg-white focus:border-emerald-500 outline-none"
                        >
                          {TEXTURE_OPTIONS.map((t) => (
                            <option key={t} value={t}>
                              {t}
                            </option>
                          ))}
                        </select>
                      </div>
                    </div>

                    {/* Matrix Color (Moist) & Matrix % */}
                    <div className="bg-slate-50 p-3 rounded-xl border border-slate-200 space-y-2">
                      <div className="flex items-center justify-between">
                        <span className="text-xs font-bold text-slate-700">Matrix Color (Moist)</span>
                        <div className="flex items-center gap-1.5">
                          {mInfo?.depleted && (
                            <span className="text-[10px] font-bold px-2 py-0.5 rounded-full bg-sky-100 text-sky-800">
                              Depleted Matrix
                            </span>
                          )}
                          {mInfo?.gleyed && (
                            <span className="text-[10px] font-bold px-2 py-0.5 rounded-full bg-teal-100 text-teal-800">
                              Gleyed Matrix
                            </span>
                          )}
                        </div>
                      </div>

                      <div className="grid grid-cols-3 gap-2">
                        <div className="col-span-2 flex items-center gap-2">
                          <span
                            className="w-8 h-8 rounded-lg border border-slate-400 shrink-0 shadow-inner"
                            style={{ backgroundColor: mInfo?.hex || '#777' }}
                          />
                          <select
                            value={layer.matrixColor}
                            onChange={(e) =>
                              updateSoilLayer(layer.id, 'matrixColor', e.target.value)
                            }
                            className="w-full rounded-xl border border-slate-300 bg-white px-2.5 py-2 text-sm font-semibold focus:border-emerald-500 outline-none"
                          >
                            {catalog.colors.map((c) => (
                              <option key={c.code} value={c.code}>
                                {c.code}
                              </option>
                            ))}
                          </select>
                        </div>

                        <div>
                          <div className="relative">
                            <input
                              type="number"
                              inputMode="numeric"
                              min="0"
                              max="100"
                              value={layer.matrixPct}
                              onChange={(e) =>
                                updateSoilLayer(layer.id, 'matrixPct', e.target.value)
                              }
                              className="w-full rounded-xl border border-slate-300 bg-white px-2.5 py-2 pr-6 text-sm font-bold text-right focus:border-emerald-500 outline-none"
                            />
                            <span className="absolute right-2.5 top-2.5 text-xs text-slate-400 font-bold">
                              %
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>

                    {/* Redox Features List */}
                    <div className="space-y-2">
                      <div className="flex items-center justify-between">
                        <span className="text-xs font-bold text-slate-700">
                          Redox Features ({layer.redoxFeatures.length})
                        </span>
                        <button
                          type="button"
                          onClick={() => addRedoxFeature(layer.id)}
                          className="text-xs font-bold text-emerald-700 hover:text-emerald-800 flex items-center gap-1 px-2 py-1 rounded-lg bg-emerald-50"
                        >
                          <Plus className="w-3.5 h-3.5" />
                          Add Redox
                        </button>
                      </div>

                      {layer.redoxFeatures.map((rf) => {
                        const rfInfo = getMunsellInfo(rf.color);
                        const contrast = soilCalc.redoxContrasts?.[layer.id]?.[rf.id] || '';
                        return (
                          <div
                            key={rf.id}
                            className="p-3 rounded-xl bg-amber-50/40 border border-amber-200/80 space-y-2"
                          >
                            <div className="flex items-center justify-between gap-2">
                              <div className="flex items-center gap-2 flex-1">
                                <span
                                  className="w-6 h-6 rounded-md border border-slate-400 shrink-0"
                                  style={{ backgroundColor: rfInfo?.hex || '#a05e3a' }}
                                />
                                <select
                                  value={rf.color}
                                  onChange={(e) =>
                                    updateRedoxFeature(layer.id, rf.id, 'color', e.target.value)
                                  }
                                  className="rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs font-bold outline-none"
                                >
                                  {catalog.colors.map((c) => (
                                    <option key={c.code} value={c.code}>
                                      {c.code}
                                    </option>
                                  ))}
                                </select>
                                <input
                                  type="number"
                                  inputMode="numeric"
                                  min="1"
                                  max="100"
                                  value={rf.pct}
                                  onChange={(e) =>
                                    updateRedoxFeature(layer.id, rf.id, 'pct', e.target.value)
                                  }
                                  className="w-16 rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs font-bold text-center outline-none"
                                />
                                <span className="text-xs font-semibold text-slate-500">%</span>
                              </div>

                              <button
                                type="button"
                                onClick={() => removeRedoxFeature(layer.id, rf.id)}
                                className="p-1 text-slate-400 hover:text-rose-600"
                              >
                                <Trash2 className="w-4 h-4" />
                              </button>
                            </div>

                            <div className="flex items-center justify-between gap-2 flex-wrap">
                              <div className="flex gap-1.5">
                                <select
                                  value={rf.type}
                                  onChange={(e) =>
                                    updateRedoxFeature(layer.id, rf.id, 'type', e.target.value)
                                  }
                                  className="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs font-semibold outline-none"
                                >
                                  {REDOX_TYPES.map((rt) => (
                                    <option key={rt.code} value={rt.code}>
                                      {rt.label}
                                    </option>
                                  ))}
                                </select>
                                <select
                                  value={rf.location}
                                  onChange={(e) =>
                                    updateRedoxFeature(layer.id, rf.id, 'location', e.target.value)
                                  }
                                  className="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs font-semibold outline-none"
                                >
                                  {REDOX_LOCATIONS.map((rl) => (
                                    <option key={rl.code} value={rl.code}>
                                      {rl.label}
                                    </option>
                                  ))}
                                </select>
                              </div>

                              {contrast && (
                                <span
                                  className={`text-[11px] font-extrabold px-2.5 py-0.5 rounded-full ${
                                    contrast === 'Prominent'
                                      ? 'bg-rose-100 text-rose-800'
                                      : contrast === 'Distinct'
                                      ? 'bg-amber-100 text-amber-800'
                                      : 'bg-slate-200 text-slate-700'
                                  }`}
                                >
                                  Contrast: {contrast}
                                </span>
                              )}
                            </div>
                          </div>
                        );
                      })}
                    </div>

                    {/* Horizon Remarks */}
                    <div>
                      <input
                        type="text"
                        value={layer.remarks}
                        onChange={(e) => updateSoilLayer(layer.id, 'remarks', e.target.value)}
                        placeholder="Horizon remarks (e.g. roots, cobbles, odor)..."
                        className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs focus:bg-white focus:border-emerald-500 outline-none"
                      />
                    </div>
                  </div>
                );
              })}
            </section>

            {/* Restrictive Layer */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <h3 className="text-base font-bold text-slate-900">Restrictive Layer (Optional)</h3>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Type (e.g. Bedrock, Fragipan, Dense Till)
                  </label>
                  <input
                    type="text"
                    value={data.soil.restrictiveType}
                    onChange={(e) =>
                      setData((prev) => ({
                        ...prev,
                        soil: { ...prev.soil, restrictiveType: e.target.value }
                      }))
                    }
                    placeholder="None observed"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold text-slate-600 mb-1">
                    Depth Observed (inches)
                  </label>
                  <input
                    type="number"
                    inputMode="decimal"
                    value={data.soil.restrictiveDepth}
                    onChange={(e) =>
                      setData((prev) => ({
                        ...prev,
                        soil: { ...prev.soil, restrictiveDepth: e.target.value }
                      }))
                    }
                    placeholder="e.g. 16"
                    className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
                  />
                </div>
              </div>
            </section>

            {/* Hydric Soil Indicators */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <div>
                <h3 className="text-base font-bold text-slate-900">Hydric Soil Indicators</h3>
                <p className="text-xs text-slate-500">
                  Auto-suggested from your soil profile; tap any indicator to toggle manually
                </p>
              </div>

              <div className="space-y-2">
                {STANDARD_SOIL_INDICATORS.map((ind) => (
                  <IndicatorCheckboxRow
                    key={ind.key}
                    code={ind.code}
                    label={soilLabel(ind)}
                    state={soilCalc.resolvedIndicators[ind.key]}
                    computed={soilCalc.computedIndicators[ind.key]}
                    isOverridden={data.soil.indicatorOverrides[ind.key] !== undefined}
                    onToggle={() => toggleSoilIndicator(ind.key)}
                    onReset={() => resetSoilIndicator(ind.key)}
                  />
                ))}
              </div>
            </section>

            {/* Problematic Hydric Soil Indicators */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-3">
              <div>
                <h3 className="text-base font-bold text-slate-900">
                  Problematic Hydric Soil Indicators
                </h3>
                <p className="text-xs text-slate-500">
                  Applicable only when Hydrophytic Vegetation & Wetland Hydrology are present
                </p>
              </div>

              <div className="space-y-2">
                {PROBLEMATIC_SOIL_INDICATORS.map((ind) => (
                  <IndicatorCheckboxRow
                    key={ind.key}
                    code={ind.code}
                    label={soilLabel(ind)}
                    state={soilCalc.resolvedIndicators[ind.key]}
                    computed={soilCalc.computedIndicators[ind.key]}
                    isOverridden={data.soil.indicatorOverrides[ind.key] !== undefined}
                    onToggle={() => toggleSoilIndicator(ind.key)}
                    onReset={() => resetSoilIndicator(ind.key)}
                  />
                ))}
              </div>
            </section>

            {/* Soil Remarks */}
            <section className="bg-white rounded-2xl p-4 sm:p-5 border border-slate-200 shadow-xs space-y-2">
              <h3 className="text-base font-bold text-slate-900">Soil Remarks</h3>
              <textarea
                rows={3}
                value={data.soil.remarks}
                onChange={(e) =>
                  setData((prev) => ({
                    ...prev,
                    soil: { ...prev.soil, remarks: e.target.value }
                  }))
                }
                placeholder="Additional soil profile notes or hydric indicator rationale..."
                className="w-full rounded-xl border border-slate-300 px-3.5 py-2.5 text-sm focus:border-emerald-500 outline-none"
              />
            </section>
          </>
        )}
      </main>

      {/* ====================================================================
          PLANT SEARCH MODAL DRAWER (FOR VEGETATION STRATA)
      ==================================================================== */}
      {activeSearchStratum && (
        <div className="fixed inset-0 z-50 bg-slate-950/60 backdrop-blur-xs flex items-end sm:items-center justify-center p-0 sm:p-4">
          <div className="bg-white w-full max-w-lg rounded-t-3xl sm:rounded-2xl max-h-[85vh] flex flex-col shadow-2xl overflow-hidden">
            <div className="p-4 border-b border-slate-200 flex items-center justify-between gap-2">
              <div>
                <div className="text-xs font-bold uppercase tracking-wider text-emerald-700">
                  Add Species ({region})
                </div>
                <div className="text-base font-extrabold text-slate-900">
                  {STRATA_CONFIG.find((s) => s.key === activeSearchStratum)?.label}
                </div>
              </div>
              <button
                type="button"
                onClick={() => setActiveSearchStratum(null)}
                className="p-2 rounded-xl bg-slate-100 text-slate-600 hover:text-slate-900"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="p-3 border-b border-slate-100 bg-slate-50">
              <div className="relative">
                <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-3" />
                <input
                  type="text"
                  autoFocus
                  value={speciesQuery}
                  onChange={(e) => setSpeciesQuery(e.target.value)}
                  placeholder="Search scientific or common name (e.g. Acer, Cattail)..."
                  className="w-full rounded-xl border border-slate-300 bg-white pl-10 pr-4 py-2.5 text-sm focus:border-emerald-500 outline-none"
                />
              </div>
            </div>

            <div className="flex-1 overflow-y-auto divide-y divide-slate-100">
              {filteredPlants.map((plant) => {
                const status = plant.status || 'NI';
                return (
                  <button
                    key={plant.name}
                    type="button"
                    onClick={() => addSpeciesToStratum(activeSearchStratum, plant.name)}
                    className="w-full text-left px-4 py-3 hover:bg-emerald-50 active:bg-emerald-100 flex items-center justify-between gap-3 transition-colors"
                  >
                    <div>
                      <div className="text-sm font-bold italic text-slate-900">{plant.name}</div>
                      <div className="text-xs text-slate-500">{plant.common || '\u00a0'}</div>
                    </div>
                    <span
                      className={`text-xs font-extrabold px-2.5 py-1 rounded-lg border ${
                        STATUS_BADGE_COLORS[status] || STATUS_BADGE_COLORS.NI
                      }`}
                    >
                      {status}
                    </span>
                  </button>
                );
              })}

              {speciesQuery.trim() !== '' && (
                <button
                  type="button"
                  onClick={() => addSpeciesToStratum(activeSearchStratum, speciesQuery.trim())}
                  className="w-full text-left px-4 py-3.5 bg-slate-50 hover:bg-slate-100 flex items-center gap-2 text-sm font-bold text-emerald-700"
                >
                  <Plus className="w-4 h-4" />
                  Add "{speciesQuery.trim()}" as custom species
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* ====================================================================
          BOTTOM STEPPER BAR FOR ONE-HANDED THUMB NAVIGATION
      ==================================================================== */}
      <footer className="fixed bottom-0 inset-x-0 z-20 bg-white border-t border-slate-200 px-3 py-2 shadow-lg">
        <div className="max-w-3xl mx-auto flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={() => setSidebarOpen(true)}
            className="px-3 py-2 rounded-xl bg-slate-100 hover:bg-slate-200 text-slate-800 text-xs font-bold flex items-center gap-1.5"
          >
            <Menu className="w-4 h-4" />
            Sections
          </button>

          <div className="flex items-center gap-1.5">
            {navItems.map((item, idx) => (
              <button
                key={item.id}
                type="button"
                onClick={() => setActiveSection(item.id)}
                className={`px-2.5 py-1.5 rounded-lg text-xs font-bold transition-colors ${
                  activeSection === item.id
                    ? 'bg-slate-900 text-white'
                    : 'text-slate-500 hover:bg-slate-100'
                }`}
              >
                {idx + 1}
              </button>
            ))}
          </div>

          <button
            type="button"
            onClick={() => {
              const idx = navItems.findIndex((n) => n.id === activeSection);
              const next = navItems[(idx + 1) % navItems.length];
              setActiveSection(next.id);
              window.scrollTo({ top: 0, behavior: 'smooth' });
            }}
            className="px-3.5 py-2 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-bold flex items-center gap-1"
          >
            Next
            <ChevronRight className="w-4 h-4" />
          </button>
        </div>
      </footer>
    </div>
  );
}