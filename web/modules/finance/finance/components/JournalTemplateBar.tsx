import { useMemo, type ReactNode } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { DraftTemplateBar, type DraftTemplate } from '@erp/components/templates/DraftTemplateBar';
import type { JournalLineDraft } from '../lib/journalDraft';
import { JOURNAL_PRESETS } from '../lib/journalPresets';
import {
  describeJournalTemplate,
  headerFrom,
  journalTemplateElsewhere,
  journalTemplateValues,
  layJournalTemplate,
  type LaidJournalTemplate,
} from '../lib/journalTemplates';
import type { JournalHeader } from './JournalParts';

/** Journals to start from, and this one kept to start others from. */
export function JournalTemplateBar({
  header,
  lines,
  start,
  accounts,
  accountName,
  laid,
  pickable,
  onChange,
  children,
}: {
  readonly header: JournalHeader;
  readonly lines: readonly JournalLineDraft[];
  readonly start: JournalHeader;
  readonly accounts: readonly ErpRecord[];
  readonly accountName: (id: string) => string;
  readonly laid: LaidJournalTemplate | null;
  readonly pickable: boolean;
  readonly onChange: (
    header: JournalHeader,
    lines: JournalLineDraft[] | null,
    laid: LaidJournalTemplate,
    template: DraftTemplate | null,
  ) => void;
  readonly children?: ReactNode;
}) {
  const describe = useMemo(() => describeJournalTemplate(accountName), [accountName]);
  return (
    <DraftTemplateBar
      surface="journal-entry"
      noun="journal"
      builtIn={JOURNAL_PRESETS}
      describe={describe}
      elsewhere={journalTemplateElsewhere}
      current={journalTemplateValues(header, lines, undefined, laid)}
      activeId={laid?.id ?? null}
      kept={laid?.kept.map((field) => field.label) ?? []}
      pickable={pickable}
      onPick={(template) => {
        const next = layJournalTemplate({
          id: template?.id ?? null,
          values: template?.payload ?? null,
          header,
          lines,
          start,
          laid,
          accounts,
        });
        onChange(next.header, next.lines, next.laid, template);
      }}
      onReplaceKept={() => {
        if (!laid) return;
        const form = { ...header } as Record<string, string | boolean>;
        for (const { key } of laid.kept) form[key] = laid.base[key] ?? '';
        onChange(headerFrom(form), null, { ...laid, kept: [] }, null);
      }}
    >
      {children}
    </DraftTemplateBar>
  );
}
