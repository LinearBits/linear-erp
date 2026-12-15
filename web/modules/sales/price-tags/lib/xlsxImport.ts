import { countOf } from '@erp/kit/format';
import { importChunk } from './chunkLoad';
import { dropTitleRows, numberCellText, tableToParsed, type ImportTable } from './importTable';
import type { ParsedCsv } from './csvImport';
import { attr, scanXml, type XmlAttrs } from './xmlScan';
import { inspectZip } from './zipInspect';

/** Bigger than any hand-kept price list; the same ceiling the CSV import uses. */
const MAX_XLSX_BYTES = 10 * 1024 * 1024;
const MAX_SHEET_ROWS = 50_000;
const MAX_SHEET_COLUMNS = 256;
const MAX_SHARED_STRINGS = 500_000;

const NOT_A_WORKBOOK =
  'That file isn’t a workbook PriceTag can read. Save it from Excel as .xlsx and try again.';

export class XlsxProblem extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'XlsxProblem';
  }
}

export interface XlsxSheet {
  name: string;
  /** The sheet's own reading direction, as Excel stored it. */
  rightToLeft: boolean;
  rows: string[][];
  rowNumbers: number[];
  /** Per row, the columns holding a number cell that is not a date. */
  numeric?: Array<ReadonlySet<number>> | undefined;
  /** Rows with at least one value; what the sheet picker counts. */
  filledRows: number;
}

export interface XlsxWorkbook {
  sheets: XlsxSheet[];
  date1904: boolean;
}

/* ------------------------------------------------------------- dates */

const DAY_MS = 86_400_000;
/** Excel's 1900 calendar counts a 29 February 1900 that never happened. */
const LEAP_BUG_SERIAL = 60;

function pad(value: number, width = 2): string {
  return String(Math.trunc(value)).padStart(width, '0');
}

/**
 * Turns a workbook date serial into an ISO date. 1900 workbooks carry Lotus's
 * phantom 29 February 1900 at serial 60, so serials below it sit one day
 * later than the 1899-12-30 epoch the rest of the sheet uses.
 */
export function excelSerialToIso(
  serial: number,
  date1904: boolean,
): { date: string; time: string } | null {
  if (!Number.isFinite(serial) || serial < 0) return null;
  const whole = Math.floor(serial);
  const fraction = serial - whole;
  let epoch: number;
  if (date1904) {
    epoch = Date.UTC(1904, 0, 1);
  } else if (whole === LEAP_BUG_SERIAL) {
    return { date: '1900-02-29', time: isoTime(fraction) };
  } else {
    epoch = whole < LEAP_BUG_SERIAL ? Date.UTC(1899, 11, 31) : Date.UTC(1899, 11, 30);
  }
  const at = new Date(epoch + whole * DAY_MS);
  if (Number.isNaN(at.getTime())) return null;
  return {
    date: `${at.getUTCFullYear()}-${pad(at.getUTCMonth() + 1)}-${pad(at.getUTCDate())}`,
    time: isoTime(fraction),
  };
}

function isoTime(fraction: number): string {
  const seconds = Math.round(fraction * 86_400);
  return `${pad(Math.floor(seconds / 3600))}:${pad(Math.floor(seconds / 60) % 60)}:${pad(seconds % 60)}`;
}

/** The number formats Excel ships that mean a date or a time. */
const BUILTIN_DATE_FORMATS = new Set<number>([
  14, 15, 16, 17, 18, 19, 20, 21, 22, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 45, 46, 47, 50, 51,
  52, 53, 54, 55, 56, 57, 58,
]);

/** A format code with its literals removed, so `0.00"m"` is not read as a month. */
function formatSkeleton(code: string): string {
  return (
    code
      .replace(/"[^"]*"/g, '')
      .replace(/\[[^\]]*\]/g, '')
      .replace(/\\./g, '')
      // "_x" pads by the width of x and "*x" repeats it; neither x is a date letter.
      .replace(/[_*]./g, '')
      .toLowerCase()
  );
}

export function isDateNumberFormat(numFmtId: number, code: string | undefined): boolean {
  if (code === undefined) return BUILTIN_DATE_FORMATS.has(numFmtId);
  const skeleton = formatSkeleton(code);
  return /[ymdhs]/.test(skeleton);
}

/**
 * The digits a zero-padded whole-number format such as `0000000000000` shows,
 * or 0. Sheets keep barcodes as numbers under such a format, so the stored
 * number of a UPC-A 036000291452 is 36000291452: read bare, it loses its
 * leading zero and becomes 11 data digits that print another product's code.
 */
function zeroPadWidth(code: string | undefined): number {
  const first = formatSkeleton((code ?? '').split(';')[0] ?? '');
  return /^0{2,}$/.test(first) ? first.length : 0;
}

function formatHasTime(code: string | undefined, numFmtId: number): boolean {
  if (code === undefined) return numFmtId >= 18 && numFmtId <= 22;
  const skeleton = formatSkeleton(code);
  return skeleton.includes('h') || skeleton.includes('s');
}

/* --------------------------------------------------------- cell refs */

/** `BC12` → column 54. Returns -1 for a reference this reader can't place. */
export function columnFromRef(ref: string): number {
  let column = 0;
  let index = 0;
  while (index < ref.length) {
    const code = ref.charCodeAt(index);
    const upper = code >= 97 && code <= 122 ? code - 32 : code;
    if (upper < 65 || upper > 90) break;
    column = column * 26 + (upper - 64);
    index += 1;
    if (column > 1_000_000) return -1;
  }
  return index === 0 ? -1 : column - 1;
}

/* ---------------------------------------------------------- the parts */

interface WorkbookSheetRef {
  name: string;
  relId: string | null;
  hidden: boolean;
}

function parseWorkbook(xml: string): {
  sheets: WorkbookSheetRef[];
  date1904: boolean;
} {
  const sheets: WorkbookSheetRef[] = [];
  let date1904 = false;
  scanXml(xml, {
    onOpen(name, attrs) {
      if (name === 'workbookPr') {
        const flag = attrs.get('date1904') ?? attrs.get('date1904Compatibility');
        date1904 = flag === '1' || flag === 'true';
        return;
      }
      if (name !== 'sheet') return;
      const state = attrs.get('state');
      sheets.push({
        name: attrs.get('name') ?? `Sheet ${sheets.length + 1}`,
        relId: attr(attrs, 'id') ?? null,
        hidden: state === 'hidden' || state === 'veryHidden',
      });
    },
  });
  return { sheets, date1904 };
}

function parseRels(xml: string): Map<string, string> {
  const targets = new Map<string, string>();
  scanXml(xml, {
    onOpen(name, attrs) {
      if (name !== 'Relationship') return;
      const id = attrs.get('Id');
      const target = attrs.get('Target');
      // An external relationship is never followed; only parts inside the zip
      // are ever read, so a workbook cannot make the app fetch anything.
      if (id && target && attrs.get('TargetMode') !== 'External') {
        targets.set(id, target);
      }
    },
  });
  return targets;
}

/** Resolves a relationship target against `xl/`, the folder its rels live in. */
function resolvePart(target: string): string {
  const cleaned = target.replace(/^\/+/, '');
  if (cleaned.startsWith('xl/')) return cleaned;
  const parts: string[] = ['xl'];
  for (const segment of cleaned.split('/')) {
    if (segment === '' || segment === '.') continue;
    if (segment === '..') parts.pop();
    else parts.push(segment);
  }
  return parts.join('/');
}

function parseSharedStrings(xml: string): string[] {
  const strings: string[] = [];
  let current: string[] = [];
  let inItem = false;
  let inPhonetic = false;
  let collecting = false;
  let buffer = '';
  scanXml(xml, {
    onOpen(name) {
      if (name === 'si') {
        inItem = true;
        current = [];
        return;
      }
      if (name === 'rPh') inPhonetic = true;
      else if (name === 't' && inItem && !inPhonetic) {
        collecting = true;
        buffer = '';
      }
    },
    onText(text) {
      if (collecting) buffer += text;
    },
    onClose(name) {
      if (name === 't' && collecting) {
        current.push(buffer);
        collecting = false;
        return;
      }
      if (name === 'rPh') inPhonetic = false;
      else if (name === 'si' && inItem) {
        inItem = false;
        strings.push(current.join(''));
        if (strings.length > MAX_SHARED_STRINGS) {
          throw new XlsxProblem(
            'That workbook holds more text than PriceTag can read — split it into smaller price lists.',
          );
        }
      }
    },
  });
  return strings;
}

interface StyleTable {
  /** numFmtId of each cellXfs entry, by style index. */
  cellFormats: number[];
  codes: Map<number, string>;
}

function parseStyles(xml: string): StyleTable {
  const cellFormats: number[] = [];
  const codes = new Map<number, string>();
  let inCellXfs = false;
  scanXml(xml, {
    onOpen(name, attrs) {
      if (name === 'cellXfs') inCellXfs = true;
      else if (name === 'numFmt') {
        const id = Number(attrs.get('numFmtId'));
        const code = attrs.get('formatCode');
        if (Number.isInteger(id) && code !== undefined) codes.set(id, code);
      } else if (name === 'xf' && inCellXfs) {
        const id = Number(attrs.get('numFmtId'));
        cellFormats.push(Number.isInteger(id) && id >= 0 ? id : 0);
      }
    },
    onClose(name) {
      if (name === 'cellXfs') inCellXfs = false;
    },
  });
  return { cellFormats, codes };
}

/* ------------------------------------------------------------ a sheet */

interface SheetContext {
  shared: readonly string[];
  styles: StyleTable;
  date1904: boolean;
}

function cellText(
  raw: string,
  inline: string,
  type: string,
  styleIndex: number,
  ctx: SheetContext,
): string {
  switch (type) {
    case 's': {
      const index = Number(raw);
      return Number.isInteger(index) ? (ctx.shared[index] ?? '') : '';
    }
    case 'inlineStr':
      return inline;
    case 'str':
      return raw;
    case 'b':
      return raw === '0' ? 'FALSE' : raw === '' ? '' : 'TRUE';
    case 'e':
      // An error cell keeps its text (#N/A, #REF!) so the preview explains the row.
      return raw;
    default: {
      if (raw === '') return '';
      const value = Number(raw);
      if (!Number.isFinite(value)) return raw;
      const numFmtId = ctx.styles.cellFormats[styleIndex] ?? 0;
      const code = ctx.styles.codes.get(numFmtId);
      if (isDateNumberFormat(numFmtId, code)) {
        const parts = excelSerialToIso(value, ctx.date1904);
        if (parts) {
          return formatHasTime(code, numFmtId) && parts.time !== '00:00:00'
            ? `${parts.date}T${parts.time}`
            : parts.date;
        }
      }
      const width = zeroPadWidth(code);
      if (width > 0 && Number.isInteger(value) && value >= 0 && value < 1e15) {
        return String(value).padStart(width, '0');
      }
      return numberCellText(value);
    }
  }
}

function readSheetXml(
  xml: string,
  ctx: SheetContext,
  sheetName: string,
): Pick<XlsxSheet, 'rows' | 'rowNumbers' | 'numeric' | 'rightToLeft'> {
  const rows: string[][] = [];
  const rowNumbers: number[] = [];
  const numeric: Array<Set<number>> = [];
  let rightToLeft = false;

  let cells: string[] = [];
  let numbers = new Set<number>();
  let rowNumber = 0;
  let column = -1;
  let type = 'n';
  let styleIndex = 0;
  let value = '';
  let inline = '';
  let collecting: 'v' | 't' | null = null;
  let buffer = '';
  let inFormula = false;
  let inIs = false;
  let truncated = false;

  const tooBig = () =>
    new XlsxProblem(
      `“${sheetName}” has more than ${countOf(MAX_SHEET_ROWS, 'row')} — split it into smaller price lists.`,
    );

  scanXml(xml, {
    onOpen(name, attrs: XmlAttrs, selfClosing) {
      switch (name) {
        case 'sheetView': {
          const flag = attrs.get('rightToLeft');
          if (flag === '1' || flag === 'true') rightToLeft = true;
          return;
        }
        case 'row': {
          const declared = Number(attrs.get('r'));
          rowNumber =
            Number.isInteger(declared) && declared > 0
              ? declared
              : (rowNumbers[rowNumbers.length - 1] ?? 0) + 1;
          if (rowNumber > MAX_SHEET_ROWS || rows.length >= MAX_SHEET_ROWS) {
            throw tooBig();
          }
          cells = [];
          return;
        }
        case 'c': {
          const ref = attrs.get('r') ?? '';
          const at = ref === '' ? cells.length : columnFromRef(ref);
          column = at;
          type = attrs.get('t') ?? 'n';
          const style = Number(attrs.get('s'));
          styleIndex = Number.isInteger(style) && style >= 0 ? style : 0;
          value = '';
          inline = '';
          if (selfClosing) column = -1;
          return;
        }
        case 'f':
          // A formula's own text is never a value; only its cached result is.
          if (!selfClosing) inFormula = true;
          return;
        case 'is':
          inIs = true;
          return;
        case 'v':
          if (!inFormula && !selfClosing) {
            collecting = 'v';
            buffer = '';
          }
          return;
        case 't':
          if (inIs && !selfClosing) {
            collecting = 't';
            buffer = '';
          }
          return;
        default:
          return;
      }
    },
    onText(text) {
      if (collecting !== null) buffer += text;
    },
    onClose(name) {
      switch (name) {
        case 'v':
          if (collecting === 'v') {
            value = buffer;
            collecting = null;
          }
          return;
        case 't':
          if (collecting === 't') {
            inline += buffer;
            collecting = null;
          }
          return;
        case 'f':
          inFormula = false;
          return;
        case 'is':
          inIs = false;
          return;
        case 'c': {
          if (column < 0) return;
          if (column >= MAX_SHEET_COLUMNS) {
            truncated = true;
            column = -1;
            return;
          }
          while (cells.length < column) cells.push('');
          cells[column] = cellText(value, inline, type, styleIndex, ctx);
          // A date is a number cell too, but it was just written out as its date.
          if (type === 'n' && cells[column] === numberCellText(Number(value || NaN))) {
            numbers.add(column);
          }
          column = -1;
          return;
        }
        case 'row':
          rows.push(cells);
          rowNumbers.push(rowNumber);
          numeric.push(numbers);
          cells = [];
          numbers = new Set();
          return;
        default:
          return;
      }
    },
  });

  if (truncated && rows.length === 0) {
    throw new XlsxProblem(
      `“${sheetName}” starts beyond column ${MAX_SHEET_COLUMNS} — move the price list to the first columns and try again.`,
    );
  }
  return { rows, rowNumbers, numeric, rightToLeft };
}

/* ------------------------------------------------------------ reading */

interface ZipLike {
  file(path: string): { async(kind: 'string'): Promise<string> } | null;
}

async function part(zip: ZipLike, path: string): Promise<string | null> {
  const entry = zip.file(path);
  if (!entry) return null;
  return entry.async('string');
}

function filledRowCount(rows: readonly string[][]): number {
  return rows.filter((row) => row.some((cell) => (cell ?? '').trim() !== '')).length;
}

/**
 * Reads a .xlsx into plain grids. The archive is vetted from its directory
 * before anything is inflated, every part is parsed with a scanner that cannot
 * resolve an entity, and nothing the workbook points at outside itself is ever
 * followed.
 */
export async function readXlsx(buffer: ArrayBuffer): Promise<XlsxWorkbook> {
  if (buffer.byteLength > MAX_XLSX_BYTES) {
    throw new XlsxProblem('That workbook is over 10 MB — split it into smaller price lists.');
  }
  const directory = inspectZip(buffer);
  const names = new Set(directory.entries.map((entry) => entry.name));
  if (!names.has('[Content_Types].xml') || !names.has('xl/workbook.xml')) {
    throw new XlsxProblem(NOT_A_WORKBOOK);
  }

  const { default: JSZip } = await importChunk(() => import('jszip'));
  const zip = (await JSZip.loadAsync(buffer)) as unknown as ZipLike;

  const workbookXml = await part(zip, 'xl/workbook.xml');
  if (workbookXml === null) throw new XlsxProblem(NOT_A_WORKBOOK);
  const { sheets: refs, date1904 } = parseWorkbook(workbookXml);
  if (refs.length === 0) throw new XlsxProblem('That workbook has no sheets.');

  const relsXml = await part(zip, 'xl/_rels/workbook.xml.rels');
  const rels = relsXml === null ? new Map<string, string>() : parseRels(relsXml);

  const sharedXml = await part(zip, 'xl/sharedStrings.xml');
  const stylesXml = await part(zip, 'xl/styles.xml');
  const ctx: SheetContext = {
    shared: sharedXml === null ? [] : parseSharedStrings(sharedXml),
    styles: stylesXml === null ? { cellFormats: [], codes: new Map() } : parseStyles(stylesXml),
    date1904,
  };

  const sheets: XlsxSheet[] = [];
  let index = 0;
  for (const ref of refs) {
    index += 1;
    if (ref.hidden) continue;
    const target = ref.relId === null ? undefined : rels.get(ref.relId);
    const path = target === undefined ? `xl/worksheets/sheet${index}.xml` : resolvePart(target);
    if (!names.has(path)) continue;
    const xml = await part(zip, path);
    if (xml === null) continue;
    const read = readSheetXml(xml, ctx, ref.name);
    sheets.push({
      name: ref.name,
      rightToLeft: read.rightToLeft,
      rows: read.rows,
      rowNumbers: read.rowNumbers,
      numeric: read.numeric,
      filledRows: filledRowCount(read.rows),
    });
  }
  if (sheets.length === 0) {
    throw new XlsxProblem('That workbook has no sheets PriceTag can read.');
  }
  return { sheets, date1904 };
}

/** Sheets holding at least a header and one row; what the picker offers. */
export function sheetsWithData(workbook: XlsxWorkbook): XlsxSheet[] {
  return workbook.sheets.filter((sheet) => sheet.filledRows > 1);
}

/** The sheet an import opens on: the first with rows, else the first sheet. */
export function defaultSheet(workbook: XlsxWorkbook): XlsxSheet {
  return sheetsWithData(workbook)[0] ?? workbook.sheets[0]!;
}

/** One sheet as the header/rows shape the mapping step already works on. */
export function sheetToParsed(sheet: XlsxSheet): ParsedCsv {
  const { rows, rowNumbers, numeric } = sheet;
  const table: ImportTable = { rows, rowNumbers, numeric };
  return tableToParsed(dropTitleRows(table), `“${sheet.name}” has no rows to import.`);
}
