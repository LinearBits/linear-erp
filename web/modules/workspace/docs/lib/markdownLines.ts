import { skipCode } from './markdownInline';

export const FENCE = /^( {0,3})(`{3,}|~{3,})(.*)$/;
export const HEADING = /^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$/;
export const HR = /^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$/;
const LIST = /^( {0,3})([-*+]|\d{1,9}[.)])(?:([ \t]+)(.*))?$/;
export const QUOTE = /^ {0,3}>/;
export const ADMONITION_OPEN = /^ {0,3}:::[ \t]*([A-Za-z]+)[ \t]*(.*)$/;
export const ADMONITION_CLOSE = /^ {0,3}:::[ \t]*$/;
export const JSX_BLOCK = /^ {0,3}<(?:\/?[A-Za-z][\w.:-]*(?:[\s/>]|$)|!--)/;
export const MDX_COMMENT = /^\s*(?:\{\/\*[\s\S]*?\*\/\}|<!--[\s\S]*?-->)\s*$/;
const TABLE_DELIM = /^ {0,3}\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/;

export function isBlank(line: string | undefined): boolean {
  return line === undefined || line.trim() === '';
}

export function indentOf(line: string): number {
  return /^ */.exec(line)?.[0].length ?? 0;
}

export function dedent(line: string, width: number): string {
  let n = 0;
  while (n < width && line[n] === ' ') n++;
  return line.slice(n);
}

export function splitRow(line: string): string[] {
  let row = line.trim();
  if (row.startsWith('|')) row = row.slice(1);
  if (row.endsWith('|') && !row.endsWith('\\|')) row = row.slice(0, -1);
  const cells: string[] = [];
  let cell = '';
  for (let i = 0; i < row.length; i++) {
    const ch = row[i];
    if (ch === '\\' && row[i + 1] === '|') {
      cell += '|';
      i++;
    } else if (ch === '`') {
      const end = skipCode(row, i);
      cell += row.slice(i, end);
      i = end - 1;
    } else if (ch === '|') {
      cells.push(cell.trim());
      cell = '';
    } else {
      cell += ch;
    }
  }
  cells.push(cell.trim());
  return cells;
}

export function isTableStart(lines: readonly string[], i: number): boolean {
  const line = lines[i];
  const next = lines[i + 1];
  return (
    line !== undefined &&
    next !== undefined &&
    line.includes('|') &&
    TABLE_DELIM.test(next) &&
    next.includes('-')
  );
}

export function isListStart(line: string): RegExpExecArray | null {
  return LIST.exec(line);
}

/** Whether `line` starts a block that interrupts a paragraph. */
export function interruptsParagraph(lines: readonly string[], i: number): boolean {
  const line = lines[i] ?? '';
  if (FENCE.test(line) || HEADING.test(line) || HR.test(line) || QUOTE.test(line)) return true;
  if (ADMONITION_OPEN.test(line) || ADMONITION_CLOSE.test(line) || JSX_BLOCK.test(line))
    return true;
  if (MDX_COMMENT.test(line)) return true;
  const list = isListStart(line);
  if (list && list[4]?.trim()) {
    const marker = list[2] ?? '';
    if (!/\d/.test(marker) || /^1[.)]$/.test(marker)) return true;
  }
  return isTableStart(lines, i);
}
