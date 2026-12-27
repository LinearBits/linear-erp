import {
  isComparison,
  needsValue,
  NO_CONDITION,
  type Comparison,
  type ConditionLine,
  type ConditionList,
} from './conditions';
import { tokensOf, Unreadable, type Token } from './conditionTokens';
import {
  isAlwaysThere,
  isValueSet,
  readOptionalValue,
  readStepValue,
  stepReference,
  type StepValue,
} from './stepValues';
import { record } from './value';

/**
 * Reads an expression back into a list of comparisons. It understands what the
 * designer writes and the usual hand-written forms of the same thing; anything
 * else is null and stays text.
 */

/** A field by its path, and what it is a field of: a step's results, or (empty) the record. */
interface Reference {
  readonly of: string;
  readonly path: string;
}
type Side =
  | (Reference & { readonly is: 'field' | 'size' })
  | { readonly is: 'value'; readonly value: StepValue }
  | { readonly is: 'nothing' };
/** `bare`: a template without quotes, so what it stands for is a number or a yes/no. */
type Operand = Side & { readonly bare?: boolean };
/** What the names of an expression stand for, where its input spells them out. */
type Bound = Readonly<Record<string, Operand>>;

interface ReadLine extends ConditionLine {
  readonly of: string;
}
type Tree =
  | { readonly line: ReadLine }
  | { readonly all: readonly Tree[] }
  | { readonly any: readonly Tree[] };

const COMPARED: Readonly<Record<string, Comparison>> = {
  '==': 'equals',
  '!=': 'not_equals',
  '>': 'gt',
  '>=': 'gte',
  '<': 'lt',
  '<=': 'lte',
};
/** The same comparison with its two sides swapped. */
const MIRRORED: Partial<Record<Comparison, Comparison>> = {
  gt: 'lt',
  gte: 'lte',
  lt: 'gt',
  lte: 'gte',
};
const OPPOSITE: Partial<Record<Comparison, Comparison>> = {
  equals: 'not_equals',
  not_equals: 'equals',
  contains: 'not_contains',
  not_contains: 'contains',
  is_empty: 'is_not_empty',
  is_not_empty: 'is_empty',
};

const isNothing = (side: Operand) =>
  side.is === 'nothing' ||
  (side.is === 'value' && side.value.from === 'fixed' && side.value.value === '');

/** What a comparison's other side is compared with. */
function valueOf(side: Operand): StepValue {
  if (side.is === 'value') return side.value;
  if (side.is !== 'field') throw new Unreadable();
  return side.of
    ? { from: 'step', step: side.of, path: side.path }
    : { from: 'field', field: side.path };
}

function compared(left: Operand, compare: Comparison, right: Operand): ReadLine {
  if (left.is !== 'field' && left.is !== 'size') {
    if (right.is !== 'field' && right.is !== 'size') throw new Unreadable();
    return compared(right, MIRRORED[compare] ?? compare, left);
  }
  const about = { of: left.of, field: left.path };
  if (left.is === 'size') {
    if (right.is !== 'value' || right.value.from !== 'fixed' || right.value.value !== 0)
      throw new Unreadable();
    if (compare === 'equals') return { ...about, compare: 'is_empty', kind: 'data' };
    if (compare === 'gt' || compare === 'not_equals')
      return { ...about, compare: 'is_not_empty', kind: 'data' };
    throw new Unreadable();
  }
  if (isNothing(right)) {
    if (compare === 'equals') return { ...about, compare: 'is_empty' };
    if (compare === 'not_equals') return { ...about, compare: 'is_not_empty' };
    throw new Unreadable();
  }
  return {
    ...about,
    compare,
    value: valueOf(right),
    ...(right.bare ? { kind: 'number' as const } : {}),
  };
}

/** Text that is nothing but a field reads as that field. */
function operandOf(value: StepValue): Operand {
  if (value.from === 'field') return { is: 'field', of: '', path: value.field };
  if (value.from === 'step') return { is: 'field', of: value.step, path: value.path };
  return { is: 'value', value };
}

class Reader {
  private at = 0;

  constructor(
    private readonly tokens: readonly Token[],
    /** What a bare field name is a field of; null inside a template, where it is none. */
    private readonly own: string | null,
    private readonly bound?: Bound,
  ) {}

  private next(ahead = 0): Token | undefined {
    return this.tokens[this.at + ahead];
  }

  private isSign(sign: string, ahead = 0): boolean {
    const token = this.next(ahead);
    return token?.t === 'sign' && token.v === sign;
  }

  private take(sign: string): boolean {
    if (!this.isSign(sign)) return false;
    this.at += 1;
    return true;
  }

  private expect(sign: string): void {
    if (!this.take(sign)) throw new Unreadable();
  }

  whole(): Tree {
    const tree = this.any();
    if (this.at < this.tokens.length) throw new Unreadable();
    return tree;
  }

  private any(): Tree {
    const parts = [this.all()];
    while (this.take('||')) parts.push(this.all());
    return parts.length > 1 ? { any: parts } : parts[0]!;
  }

  private all(): Tree {
    const parts = [this.one()];
    while (this.take('&&')) parts.push(this.one());
    return parts.length > 1 ? { all: parts } : parts[0]!;
  }

  private one(): Tree {
    if (this.take('!')) return opposite(this.one());
    if (this.take('(')) {
      const inner = this.any();
      this.expect(')');
      return inner;
    }
    const token = this.next();
    if (token?.t === 'template' && this.own !== null && !this.isCompared()) {
      // `{{ node["x"].outputs.approved == true }}`: a condition inside one template.
      this.at += 1;
      return new Reader(tokensOf(token.v.slice(2, -2)), null).whole();
    }
    if (token?.t === 'name' && token.v === 'has' && this.isSign('(', 1)) {
      const { of, path } = this.argument();
      return { line: { of, field: path, compare: 'is_not_empty' } };
    }
    return { line: this.comparison() };
  }

  /** Whether the token at hand is one side of a comparison. */
  private isCompared(): boolean {
    const after = this.next(1);
    return (
      (after?.t === 'sign' && Object.hasOwn(COMPARED, after.v)) ||
      (after?.t === 'name' && after.v === 'in')
    );
  }

  private comparison(): ReadLine {
    const left = this.operand();
    if (this.take('.')) return this.call(left);
    const token = this.next();
    if (token?.t === 'name' && token.v === 'in') {
      this.at += 1;
      const list = this.operand();
      if (list.is !== 'field') throw new Unreadable();
      return {
        of: list.of,
        field: list.path,
        compare: 'contains',
        value: valueOf(left),
        kind: 'data',
      };
    }
    if (token?.t === 'sign' && Object.hasOwn(COMPARED, token.v)) {
      this.at += 1;
      return compared(left, COMPARED[token.v]!, this.operand());
    }
    if (left.is !== 'field') throw new Unreadable();
    return {
      of: left.of,
      field: left.path,
      compare: 'equals',
      value: { from: 'fixed', value: true },
    };
  }

  private call(left: Operand): ReadLine {
    const token = this.next();
    if (left.is !== 'field' || token?.t !== 'name' || token.v !== 'contains')
      throw new Unreadable();
    this.at += 1;
    this.expect('(');
    const value = valueOf(this.operand());
    this.expect(')');
    return { of: left.of, field: left.path, compare: 'contains', value };
  }

  private operand(): Operand {
    const negative = this.take('-');
    const token = this.next();
    if (token?.t === 'number') {
      this.at += 1;
      return { is: 'value', value: { from: 'fixed', value: negative ? -token.v : token.v } };
    }
    if (negative || !token || token.t === 'sign') throw new Unreadable();
    if (token.t === 'text' || token.t === 'template') {
      this.at += 1;
      const side = operandOf(readStepValue(token.v)!);
      return token.t === 'template' ? { ...side, bare: true } : side;
    }
    if (token.v === 'true' || token.v === 'false') {
      this.at += 1;
      return { is: 'value', value: { from: 'fixed', value: token.v === 'true' } };
    }
    if (token.v === 'null') {
      this.at += 1;
      return { is: 'nothing' };
    }
    if (token.v === 'size' && this.isSign('(', 1)) return { is: 'size', ...this.argument() };
    if (this.own === null && token.v === 'date' && !this.isSign('.', 1)) {
      this.at += 1;
      return { is: 'value', value: { from: 'today', days: 0 } };
    }
    return this.meant(this.reference());
  }

  /** The field a call such as `has(…)` and `size(…)` is about. */
  private argument(): Reference {
    this.at += 2;
    const side = this.meant(this.reference());
    this.expect(')');
    if (side.is !== 'field') throw new Unreadable();
    return { of: side.of, path: side.path };
  }

  /** What a field is by itself, or what the input says its name stands for. */
  private meant(field: Reference): Operand {
    if (!this.bound) return { is: 'field', ...field };
    const [name = '', ...inside] = field.path.split('.');
    const side = Object.hasOwn(this.bound, name) ? this.bound[name] : undefined;
    if (!side || (side.is !== 'field' && inside.length > 0)) throw new Unreadable();
    if (side.is !== 'field') return side;
    const path = [side.path, ...inside].filter(Boolean).join('.');
    if (!path) throw new Unreadable();
    return { ...side, path };
  }

  private reference(): Reference {
    const names: string[] = [];
    do {
      const token = this.next();
      if (token?.t !== 'name') throw new Unreadable();
      if (names.length > 0 && token.v === 'contains' && this.isSign('(', 1)) {
        this.at -= 1;
        break;
      }
      names.push(token.v);
      this.at += 1;
      if (this.take('[')) {
        const key = this.next();
        if (key?.t !== 'text') throw new Unreadable();
        names.push(key.v);
        this.at += 1;
        this.expect(']');
      }
    } while (this.take('.'));
    const [root, ...rest] = names;
    if (root === 'node') {
      const [step = '', outputs, ...path] = rest;
      // Only a template knows the steps of the workflow.
      if (this.own !== null || outputs !== 'outputs' || path.length === 0) throw new Unreadable();
      return { of: step, path: path.join('.') };
    }
    if (root === 'entity' || root === 'input') {
      if (rest.length === 0 || (this.own === null && root === 'input')) throw new Unreadable();
      return { of: this.own ?? '', path: rest.join('.') };
    }
    if (this.own === null) throw new Unreadable();
    return { of: this.own, path: names.join('.') };
  }
}

function opposite(tree: Tree): Tree {
  const list = listed(tree);
  const [line] = list?.lines ?? [];
  const compare = line && list?.lines.length === 1 ? OPPOSITE[line.compare] : undefined;
  if (!line || !compare) throw new Unreadable();
  return { line: { ...line, compare } };
}

/** Comparisons that are false when the field holds nothing, so checking that first adds nothing. */
const FALSE_WHEN_EMPTY: ReadonlySet<Comparison> = new Set([
  'equals',
  'contains',
  'gt',
  'gte',
  'lt',
  'lte',
]);

/** A field and everything it is inside of: `a.b.c`, `a.b` and `a`. */
const withParents = ({ of, path }: Reference): string[] =>
  path.split('.').map((_, i, parts) => `${of}:${parts.slice(0, i + 1).join('.')}`);

const readBy = (value: StepValue | undefined): readonly string[] => {
  if (value?.from === 'field') return withParents({ of: '', path: value.field });
  return value?.from === 'step' ? withParents({ of: value.step, path: value.path }) : [];
};

/** The lines without the checks for a filled-in field that another line implies. */
function withoutGuards(lines: readonly ReadLine[]): ReadLine[] {
  const implied = new Set<string>();
  for (const { of, field, compare, value } of lines) {
    const [itself = '', ...parents] = withParents({ of, path: field }).reverse();
    if (compare === 'is_not_empty') for (const parent of parents) implied.add(parent);
    if (!FALSE_WHEN_EMPTY.has(compare)) continue;
    // Two empty fields are equal, so "is" says nothing about either being filled in.
    if (compare === 'equals' && !(value && isAlwaysThere(value))) continue;
    for (const name of [itself, ...parents, ...readBy(value)]) implied.add(name);
  }
  const kept = new Map<string, ReadLine>();
  const rest: ReadLine[] = [];
  for (const line of lines) {
    const name = `${line.of}:${line.field}`;
    const same = line.compare === 'is_not_empty' ? kept.get(name) : undefined;
    if (line.compare !== 'is_not_empty') rest.push(line);
    else if (same) {
      // `tags != null && size(tags) > 0`: the second one knows that it is a list.
      if (line.kind) rest[rest.indexOf(same)] = line;
    } else if (!implied.has(name)) {
      kept.set(name, line);
      rest.push(line);
    }
  }
  return rest;
}

interface Listed {
  readonly match: ConditionList['match'];
  readonly lines: readonly ReadLine[];
}

function listed(tree: Tree): Listed | null {
  if ('line' in tree) return { match: 'all', lines: [tree.line] };
  const match = 'all' in tree ? 'all' : 'any';
  const lines: ReadLine[] = [];
  for (const child of 'all' in tree ? tree.all : tree.any) {
    const inner = listed(child);
    if (!inner || (inner.lines.length > 1 && inner.match !== match)) return null;
    lines.push(...inner.lines);
  }
  return { match, lines: match === 'all' ? withoutGuards(lines) : lines };
}

/** An expression as a list of comparisons; null when it says more than a list can. */
export function parseCondition(
  expression: string,
  source = '',
  bound?: Bound,
): ConditionList | null {
  if (!expression.trim()) return { ...NO_CONDITION, source };
  try {
    const list = listed(new Reader(tokensOf(expression), source, bound).whole());
    const about = list?.lines[0]?.of;
    if (!list || about === undefined || list.lines.some((line) => line.of !== about)) return null;
    return {
      source: about,
      match: list.match,
      lines: list.lines.map(({ of: _of, ...line }) => line),
    };
  } catch (err) {
    if (err instanceof Unreadable) return null;
    throw err;
  }
}

/** What each name of a condition's input stands for; null when one is more than a value. */
function boundNames(input: Readonly<Record<string, unknown>>): Bound | null {
  const names: Record<string, Operand> = {};
  for (const [name, raw] of Object.entries(input)) {
    const value = readOptionalValue(raw);
    if (!value) return null;
    const answer = typeof raw === 'string' ? stepReference(raw) : null;
    names[name] =
      answer && !answer.path ? { is: 'field', of: answer.step, path: '' } : operandOf(value);
  }
  return names;
}

function sourceOf(input: unknown): string | null {
  if (input === undefined || input === null || input === '') return '';
  if (typeof input !== 'string') return null;
  const reference = stepReference(input);
  return reference && !reference.path ? reference.step : null;
}

/** The names of the inputs a condition is stored in; one replaces another when it changes. */
export const CONDITION_INPUTS = ['cel_expression', 'field', 'operator', 'value', 'input'] as const;

/** A condition stored as field, operator and value; null when it says something else. */
function readComparison(
  inputs: Readonly<Record<string, unknown>>,
  source: string,
): ConditionList | null {
  const field = typeof inputs['field'] === 'string' ? inputs['field'].trim() : '';
  const compare = inputs['operator'];
  if (!field || !isComparison(compare)) return null;
  if (!needsValue(compare)) return { source, match: 'all', lines: [{ field, compare }] };
  const value = readStepValue(inputs['value']);
  return isValueSet(value ?? undefined)
    ? { source, match: 'all', lines: [{ field, compare, value: value! }] }
    : null;
}

/** The stored inputs of a condition as a list of comparisons; null when they say more than one can. */
export function readCondition(inputs: Readonly<Record<string, unknown>>): ConditionList | null {
  const { input, cel_expression: expression } = inputs;
  const isExpression = typeof expression === 'string' && expression.trim() !== '';
  if (isExpression && typeof input === 'object' && input !== null) {
    const names = boundNames(record(input));
    return names && parseCondition(expression, '', names);
  }
  const source = sourceOf(input);
  if (source === null) return null;
  if (isExpression) return parseCondition(expression, source);
  if (CONDITION_INPUTS.every((name) => name === 'input' || !inputs[name]))
    return { ...NO_CONDITION, source };
  return readComparison(inputs, source);
}
