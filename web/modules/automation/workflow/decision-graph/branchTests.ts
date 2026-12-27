import {
  conditionSource,
  rangeEnds,
  readCondition,
  type DecisionCellCondition,
} from '../decision-table/conditions';
import { isField } from '../decision-table/literals';

/**
 * A branch of a split asks one or more things of the request, all of which
 * must be so. The engine reads them as one expression
 * (`total >= 1000 and customer.tier == "gold"`); a cell of a table says the
 * same about its column, with `$` for the field.
 */
export interface BranchTest {
  readonly field: string;
  readonly cell: DecisionCellCondition;
}

const FIELD = String.raw`([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*)`;
const NUMBER = String.raw`(-?\d+(?:\.\d+)?)`;
const TEXT_OR_DOLLAR = /"[^"]*"|'[^']*'|`[^`]*`|\$/g;
const TEXT_OR_SPACE = /"[^"]*"|'[^']*'|`[^`]*`|\s+/g;

/** The expression for one test. Throws an `Error` that says what is missing. */
export function testSource({ field, cell }: BranchTest): string {
  if (!isField(field)) throw new Error('choose the field to look at.');
  const source = conditionSource(cell);
  if (source === '') throw new Error('choose what must be so.');
  if (cell.op === 'between') {
    const [from, to] = rangeEnds(cell.value);
    return `${field} >= ${from} and ${field} <= ${to}`;
  }
  const named = source.replaceAll(TEXT_OR_DOLLAR, (part) => (part === '$' ? field : part));
  return named === source ? `${field} ${source}` : named;
}

export const testsSource = (tests: readonly BranchTest[]) => tests.map(testSource).join(' and ');

/** The parts of an expression that `and` joins, outside of texts and brackets. */
function conjuncts(source: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let start = 0;
  let quote = '';
  for (let at = 0; at < source.length; at += 1) {
    const char = source.charAt(at);
    if (quote) {
      if (char === quote) quote = '';
    } else if (`"'\``.includes(char)) {
      quote = char;
    } else if ('([{'.includes(char)) {
      depth += 1;
    } else if (')]}'.includes(char)) {
      depth -= 1;
    } else if (depth === 0 && source.startsWith(' and ', at)) {
      parts.push(source.slice(start, at));
      start = at + ' and '.length;
      at = start - 1;
    }
  }
  parts.push(source.slice(start));
  return parts.map((part) => part.trim());
}

/** An expression without the spaces and the choice of quotes that change nothing. */
const bare = (source: string) =>
  source.replaceAll(TEXT_OR_SPACE, (part) => {
    if (part.trim() === '') return '';
    const inside = part.slice(1, -1);
    return inside.includes('"') ? part : `"${inside}"`;
  });

const RANGE = new RegExp(`^${FIELD}\\s*>=\\s*${NUMBER} and \\1\\s*<=\\s*${NUMBER}$`);
const COMPARED = new RegExp(`^${FIELD}\\s*((?:==|!=|>=|<=|>|<|in\\b|not\\s+in\\b).*)$`, 's');
const CALLED = new RegExp(
  `^((?:not\\s+)?(?:contains|startsWith|some|none|d)\\(\\s*)${FIELD}(.*)$`,
  's',
);

function readTest(source: string): BranchTest | null {
  const range = RANGE.exec(source);
  const compared = range ? null : COMPARED.exec(source);
  const called = range || compared ? null : CALLED.exec(source);
  const field = range?.[1] ?? compared?.[1] ?? called?.[2] ?? '';
  let cell: DecisionCellCondition | null = null;
  if (range) {
    cell = { op: 'between', value: `${range[2]}..${range[3]}` };
  } else if (compared) {
    const apart = new RegExp(
      `^not in \\["", null\\] and not d\\(${field.replaceAll('.', '\\.')}\\)`,
    );
    const asked = compared[2] ?? '';
    cell = readCondition(
      apart.test(asked) ? asked.replace(apart, '$$ not in ["", null] and not d($$)') : asked,
    );
  } else if (called) {
    cell = readCondition(`${called[1]}$${called[3]}`);
  }
  if (!cell || cell.op === 'any') return null;
  try {
    // Only a test that is written back as it was read can be changed without losing any of it.
    return bare(testSource({ field, cell })) === bare(source) ? { field, cell } : null;
  } catch {
    return null;
  }
}

/** The tests of a branch's expression, or null when only the expression says it. */
export function readTests(source: string): readonly BranchTest[] | null {
  const parts = conjuncts(source.trim());
  const tests: BranchTest[] = [];
  for (let at = 0; at < parts.length; at += 1) {
    const part = parts[at] ?? '';
    const next = parts[at + 1];
    const both = next === undefined ? null : readTest(`${part} and ${next}`);
    const test = both ?? readTest(part);
    if (!test) return null;
    tests.push(test);
    if (both) at += 1;
  }
  return tests;
}
