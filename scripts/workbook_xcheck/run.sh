#!/usr/bin/env bash
# Cross-checks the Go soil engine against ADS workbook 3031, cell by cell.
#
#   scripts/workbook_xcheck/run.sh [N=500] [SEED=7] [prepare.py options]
#
# Example, isolating engine differences from the documented workbook quirks:
#   scripts/workbook_xcheck/run.sh 2000 7 --fix-faint --fix-continuation
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"; root="$here/../.."
N="${1:-500}"; SEED="${2:-7}"; shift $(( $# > 2 ? 2 : $# ))
work="${XCHECK_DIR:-${TMPDIR:-/tmp}/wld-xcheck}"; mkdir -p "$work"
venv="$here/.venv"
if [ ! -x "$venv/bin/python" ]; then
  "${PYTHON:-python3}" -m venv "$venv" && "$venv/bin/pip" -q install -r "$here/requirements.txt"
fi
py="$venv/bin/python"
"$py" "$here/prepare.py" "$root/reference/3031.xlsm" "$work/workbook.xlsm" "$@"
"$py" "$here/gen_cases.py" "$N" "$SEED" "$work/cases.json"
"$py" "$here/wb_eval.py" "$work/workbook.xlsm" "$work/cases.json" "$work/workbook.json" 2> >(grep -v -E 'Warning|^Eval' >&2)
(cd "$root" && XCHECK_CASES="$work/cases.json" XCHECK_OUT="$work/engine.json" \
  go test -count=1 -run TestWorkbookXcheckDump ./internal/engine >/dev/null)
"$py" "$here/compare.py" "$work/workbook.json" "$work/engine.json"
echo "files in $work"
