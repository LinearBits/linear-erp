import { isIsoDay, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import { applyTemplateValues, type FormDraft } from '@erp/kit/formDraft';
import { countOf } from '@erp/kit/format';
import {
  movingDay,
  resolveRecordValues,
  templateKeepables,
  type KeepableValue,
  type RecordValues,
} from '@erp/kit/recordTemplates';
import type { JournalHeader } from '../components/JournalParts';
import { emptyLine, parseAmount, type JournalLineDraft } from './journalDraft';

/** A journal as a template: accounts, memos and sides by line, its amounts apart from them. */
interface TemplateLine {
  readonly account?: string;
  /** The kinds of account it goes on, for a built-in that cannot name one. */
  readonly subtypes?: readonly string[];
  readonly memo?: string;
  readonly center?: string;
  readonly side?: 'debit' | 'credit';
}

export const MANUAL_JOURNAL_TYPES = [
  { value: 'general', label: 'General' },
  { value: 'adjustment', label: 'Adjustment' },
] as const;

const FIELDS: readonly ErpEntityField[] = [
  { key: 'journal_date', label: 'Date', type: 'date' },
  { key: 'type', label: 'Type', type: 'enum', options: MANUAL_JOURNAL_TYPES },
  { key: 'description', label: 'Description', type: 'text' },
  { key: 'reference_number', label: 'Reference', type: 'text' },
];
const SURFACE: ErpEntitySurface = {
  id: 'journal-template',
  title: 'Journals',
  noun: 'Journal',
  entity: 'JournalEntry',
  resource: 'journalentry',
  fields: FIELDS,
};
/** Different on every journal, so left out of a template until ticked. */
const ONE_OFF = new Set(['journal_date', 'reference_number']);

const str = (value: unknown): string => (typeof value === 'string' ? value : '');
const rows = (value: unknown): readonly Record<string, unknown>[] =>
  Array.isArray(value)
    ? value.map((item: unknown) =>
        item && typeof item === 'object' ? (item as Record<string, unknown>) : {},
      )
    : [];
const sideOf = (line: Pick<JournalLineDraft, 'debit' | 'credit' | 'side'>) =>
  line.debit.trim() ? 'debit' : line.credit.trim() ? 'credit' : line.side;

const isBlank = (line: JournalLineDraft): boolean =>
  !line.account_id &&
  !line.description.trim() &&
  !line.cost_center_id &&
  !line.debit.trim() &&
  !line.credit.trim();

const sameLine = (a: JournalLineDraft, b: JournalLineDraft): boolean =>
  a.account_id === b.account_id &&
  a.description === b.description &&
  a.cost_center_id === b.cost_center_id &&
  a.debit === b.debit &&
  a.credit === b.credit;

/** The one active account of the first of `subtypes` the chart has just one of, or ''. */
function onlyAccount(accounts: readonly ErpRecord[], subtypes: readonly string[]): string {
  for (const subtype of subtypes) {
    const found = accounts.filter(
      (account) =>
        account['is_active'] !== false &&
        str(account['account_subtype']).toLowerCase() === subtype.toLowerCase(),
    );
    if (found.length === 1) return str(found[0]?.['id']);
  }
  return '';
}

/** The words the template wrote, before their month was worked out, while `typed` still says them. */
const wordingOf = (words: LaidWords | undefined, typed: string): string =>
  words && words.said.trim() === typed ? words.wording.trim() : typed;

/** The journal as a template's values, or null while there is nothing to repeat. */
export function journalTemplateValues(
  header: JournalHeader,
  lines: readonly JournalLineDraft[],
  today: string = localIsoDay(),
  laid: LaidJournalTemplate | null = null,
): RecordValues | null {
  const kept = lines.filter((line) => !isBlank(line));
  const description = header.description.trim();
  if (kept.length === 0 && !description) return null;
  const amounts = kept.map(({ debit, credit }) => ({ debit: debit.trim(), credit: credit.trim() }));
  const day = movingDay(header.journal_date, today);
  const written = laid?.wording && { said: str(laid.base['description']), wording: laid.wording };
  return {
    type: header.type,
    ...(description ? { description: wordingOf(written || undefined, description) } : {}),
    ...(header.reference_number.trim() ? { reference_number: header.reference_number.trim() } : {}),
    ...(day && header.journal_date !== today ? { journal_date: day.value } : {}),
    ...(kept.length
      ? {
          lines: kept.map((line): TemplateLine => {
            const side = sideOf(line);
            return {
              ...(line.account_id ? { account: line.account_id } : {}),
              ...(line.description.trim()
                ? { memo: wordingOf(laid?.memos.get(line.key), line.description.trim()) }
                : {}),
              ...(line.cost_center_id ? { center: line.cost_center_id } : {}),
              ...(side ? { side } : {}),
            };
          }),
        }
      : {}),
    ...(amounts.some(({ debit, credit }) => debit || credit) ? { amounts } : {}),
    ...(laid?.spread ? { spread: true } : {}),
  };
}

/** What a template can start in another company: its words, without that one's accounts and amounts. */
export function journalTemplateElsewhere(values: RecordValues): RecordValues | null {
  const lines = rows(values['lines']).map(({ memo, side }) => ({
    ...(memo ? { memo } : {}),
    ...(side ? { side } : {}),
  }));
  if (!values['description'] && !lines.some((line) => line.memo)) return null;
  const rest = Object.entries(values).filter(([key]) => key !== 'lines' && key !== 'amounts');
  return { ...Object.fromEntries(rest), ...(lines.length ? { lines } : {}) };
}

const SHOWN = 3;

export const describeJournalTemplate =
  (accountName: (id: string) => string) =>
  (values: RecordValues): readonly KeepableValue[] => {
    const lines = rows(resolveRecordValues({ lines: values['lines'] })['lines']);
    const amounts = rows(values['amounts']).filter((row) => row['debit'] || row['credit']);
    const names = lines
      .slice(0, SHOWN)
      .map((line) => accountName(str(line['account'])) || str(line['memo']) || 'Account to pick');
    const more = lines.length - names.length;
    return [
      ...templateKeepables(SURFACE, values).map((item) => ({
        ...item,
        keep: !ONE_OFF.has(item.key),
      })),
      ...(lines.length
        ? [
            {
              key: 'lines',
              label: countOf(lines.length, 'line'),
              display: `${names.join(', ')}${more > 0 ? ` and ${more} more` : ''}`,
              keep: true,
              value: values['lines'],
            },
          ]
        : []),
      ...(amounts.length
        ? [
            {
              key: 'amounts',
              label: 'Amounts',
              display: `On ${countOf(amounts.length, 'line')}`,
              keep: false,
              value: values['amounts'],
            },
          ]
        : []),
      ...(values['spread'] === true
        ? [
            {
              key: 'spread',
              label: 'Spread over months',
              display: 'Asks for the total and the months',
              keep: true,
              value: true,
            },
          ]
        : []),
    ];
  };

interface LaidWords {
  readonly said: string;
  readonly wording: string;
}

export interface LaidJournalTemplate {
  readonly id: string | null;
  readonly base: FormDraft;
  readonly kept: readonly ErpEntityField[];
  readonly lines: ReadonlyMap<string, JournalLineDraft>;
  /** The description before its month was worked out. */
  readonly wording: string;
  /** The same for each line's memo, also of a line that stayed from the template before. */
  readonly memos: ReadonlyMap<string, LaidWords>;
  /** Asks for a total to spread over months. */
  readonly spread: boolean;
}

const toForm = (header: JournalHeader): FormDraft => ({ ...header });
export const headerFrom = (form: FormDraft): JournalHeader => ({
  journal_date: String(form['journal_date'] ?? ''),
  description: String(form['description'] ?? ''),
  reference_number: String(form['reference_number'] ?? ''),
  type: String(form['type'] || 'general'),
});

/**
 * Lays a template over the journal, or takes the last one off when `values` is
 * null. What was typed stays; lines nobody touched make way for the new ones.
 */
export function layJournalTemplate({
  id,
  values,
  header,
  lines,
  start,
  laid,
  accounts,
}: {
  readonly id: string | null;
  readonly values: RecordValues | null;
  readonly header: JournalHeader;
  readonly lines: readonly JournalLineDraft[];
  readonly start: JournalHeader;
  readonly laid: LaidJournalTemplate | null;
  readonly accounts: readonly ErpRecord[];
}): {
  readonly header: JournalHeader;
  readonly lines: JournalLineDraft[];
  readonly laid: LaidJournalTemplate;
} {
  const resolved = values ? resolveRecordValues(values, bookedOn(header)) : {};
  const initial = toForm(start);
  const applied = applyTemplateValues({
    fields: FIELDS,
    initial,
    base: laid?.base ?? initial,
    draft: toForm(header),
    values: resolved,
  });
  const amounts = rows(resolved['amounts']);
  const usable = new Set(
    accounts.flatMap((account) => (account['is_active'] === false ? [] : str(account['id']))),
  );
  const added = rows(resolved['lines']).map((line, i): JournalLineDraft => {
    const own = str(line['account']);
    const subtypes = Array.isArray(line['subtypes']) ? line['subtypes'].map(String) : [];
    const [debit, credit] = [str(amounts[i]?.['debit']), str(amounts[i]?.['credit'])];
    const side = line['side'];
    return {
      ...emptyLine(),
      // An account that left the chart is picked again rather than posted to.
      account_id: own
        ? usable.size === 0 || usable.has(own)
          ? own
          : ''
        : onlyAccount(accounts, subtypes),
      description: str(line['memo']),
      cost_center_id: str(line['center']),
      debit: parseAmount(debit) ? debit : '',
      credit: parseAmount(credit) && !parseAmount(debit) ? credit : '',
      ...(side === 'debit' || side === 'credit' ? { side } : {}),
    };
  });
  const own = lines.filter((line) => {
    const before = laid?.lines.get(line.key);
    return !isBlank(line) && !(before && sameLine(before, line));
  });
  const memos = rows(values?.['lines']).map((line) => str(line['memo']));
  const next = [...own, ...added];
  while (next.length < 2) next.push(emptyLine());
  return {
    header: headerFrom(applied.draft),
    lines: next,
    laid: {
      id,
      base: applied.base,
      kept: applied.kept,
      lines: new Map(added.map((line) => [line.key, line])),
      wording: str(values?.['description']),
      memos: new Map([
        ...own.flatMap((line) => {
          const words = laid?.memos.get(line.key);
          return words ? [[line.key, words] as const] : [];
        }),
        ...added.map(
          (line, i) => [line.key, { said: line.description, wording: memos[i] ?? '' }] as const,
        ),
      ]),
      spread: values?.['spread'] === true,
    },
  };
}

/** Months are named after the day the journal is booked on, which is often in the month before. */
const bookedOn = (header: JournalHeader) =>
  isIsoDay(header.journal_date) ? header.journal_date : undefined;

/** The journal after its date changed: a description still as the template wrote it follows. */
export function redateJournal(
  header: JournalHeader,
  laid: LaidJournalTemplate | null,
): { readonly header: JournalHeader; readonly laid: LaidJournalTemplate | null } {
  if (!laid?.wording || !bookedOn(header) || header.description !== laid.base['description'])
    return { header, laid };
  const { wording } = laid;
  const description = str(resolveRecordValues({ wording }, bookedOn(header))['wording']);
  return {
    header: { ...header, description },
    laid: { ...laid, base: { ...laid.base, description } },
  };
}
