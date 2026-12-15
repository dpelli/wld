"""Excel functions pycel 1.0b30 lacks, used by ADS workbook 3031."""
import re
from pycel.excelutil import VALUE_ERROR, ERROR_CODES, coerce_to_number
from pycel.lib.function_helpers import excel_helper
from openpyxl.utils import get_column_letter


def _text(v):
    if v is None:
        return ''
    if isinstance(v, bool):
        return 'TRUE' if v else 'FALSE'
    if isinstance(v, float) and v.is_integer():
        return str(int(v))
    return str(v)


def _wild(pattern):
    out, i = [], 0
    while i < len(pattern):
        ch = pattern[i]
        if ch == '~' and i + 1 < len(pattern):
            out.append(re.escape(pattern[i + 1])); i += 2; continue
        out.append('.' if ch == '?' else '.*?' if ch == '*' else re.escape(ch))
        i += 1
    return re.compile(''.join(out), re.IGNORECASE | re.DOTALL)


@excel_helper(cse_params=-1)
def search(find_text, within_text, start_num=1):
    for v in (find_text, within_text, start_num):
        if v in ERROR_CODES:
            return v
    find, within = _text(find_text), _text(within_text)
    start = int(coerce_to_number(start_num) or 1)
    if start < 1 or start > len(within) + (1 if find == '' else 0):
        return VALUE_ERROR
    if find == '':
        return start
    m = _wild(find).search(within, start - 1)
    return m.start() + 1 if m else VALUE_ERROR


@excel_helper(cse_params=-1)
def address(row_num, column_num, abs_num=1, a1=True, sheet_text=None):
    r, c, a = int(row_num), int(column_num), int(abs_num or 1)
    col = get_column_letter(c)
    ref = {1: f'${col}${r}', 2: f'{col}${r}', 3: f'${col}{r}', 4: f'{col}{r}'}[a]
    if sheet_text:
        ref = f"'{sheet_text}'!{ref}"
    return ref


# pycel collapses one-cell ranges (e.g. DC17:DC17) to a scalar; Excel's MATCH
# still treats them as a 1x1 range.
import pycel.lib.lookup as _lookup
_orig_match = _lookup.match


def match(lookup_value, lookup_array, match_type=1):
    if not isinstance(lookup_array, tuple):
        lookup_array = ((lookup_array,),)
    return _orig_match(lookup_value, lookup_array, match_type)


_lookup.match = match


# Excel union syntax LARGE((A1,B1),k) reaches pycel as large(A1, B1, k).
import pycel.lib.stats as _stats
from pycel.excelutil import NUM_ERROR


def _flat(v):
    if isinstance(v, tuple):
        for x in v:
            yield from _flat(x)
    else:
        yield v


def large(*args):
    *arrays, k = args
    for v in _flat(args):
        if v in ERROR_CODES:
            return v
    nums = sorted((x for a in arrays for x in _flat(a)
                   if isinstance(x, (int, float)) and not isinstance(x, bool)), reverse=True)
    k = int(k)
    return nums[k - 1] if 1 <= k <= len(nums) else NUM_ERROR


_stats.large = large


# pycel 1.0b30 expects openpyxl < 3.1's DefinedNameList.definedName.
import pycel.excelwrapper as _xw


def _defined_names(self):
    if self.workbook is not None and self._defined_names is None:
        self._defined_names = {}
        names = list(self.workbook.defined_names.values())
        for ws in self.workbook.worksheets:
            names += list(getattr(ws, 'defined_names', {}).values())
        for d_name in names:
            dests = [(alias, wksht) for wksht, alias in d_name.destinations if wksht in self.workbook]
            if dests:
                self._defined_names[str(d_name.name)] = dests
    return self._defined_names


_xw.ExcelOpxWrapper.defined_names = property(_defined_names)
