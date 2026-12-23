import { BracesIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { SAMPLE_GROUPS, SNIPPETS, fieldToken } from '../lib/sampleData';
import { GroupTitle } from './TemplateParts';

const ITEM = cn(
  focusRing,
  chromeText.xs,
  'flex min-w-0 rounded px-1.5 py-0.5 text-start hover:bg-[var(--eh-soft)] disabled:cursor-not-allowed disabled:opacity-60',
);

/** Every field the sample document holds, and ready-made pieces; a click inserts one at the caret. */
export function SampleDataPanel({
  partialNames,
  canEdit,
  onInsert,
}: {
  readonly partialNames: readonly string[];
  readonly canEdit: boolean;
  readonly onInsert: (token: string) => void;
}) {
  const pieces = [
    ...SNIPPETS,
    ...partialNames.map((n) => ({ label: `Partial: ${n}`, code: `{{> ${n}}}` })),
  ];
  return (
    <div className="flex flex-col gap-3 p-2">
      <p className={cn(chromeText.xs, 'px-1.5 text-ink3')}>Click to insert at the caret.</p>
      {SAMPLE_GROUPS.map((group) => (
        <section key={group.root} className="flex flex-col gap-0.5">
          <GroupTitle>
            {group.label}
            {group.list && (
              <span className="font-normal normal-case text-ink3"> · in a line loop</span>
            )}
          </GroupTitle>
          {group.fields.map((field) => (
            <button
              tabIndex={!canEdit ? -1 : 0}
              key={field.key}
              type="button"
              disabled={!canEdit}
              onClick={() => onInsert(fieldToken(group, field))}
              title={`Sample: ${field.example}`}
              className={cn(ITEM, 'items-baseline justify-between gap-2')}
            >
              <span className="truncate font-mono text-ink">{field.key}</span>
              <span className="truncate text-ink3">{field.example}</span>
            </button>
          ))}
        </section>
      ))}
      <section className="flex flex-col gap-0.5">
        <GroupTitle>Pieces</GroupTitle>
        {pieces.map((s) => (
          <button
            tabIndex={!canEdit ? -1 : 0}
            key={s.label}
            type="button"
            disabled={!canEdit}
            onClick={() => onInsert(s.code)}
            title={s.code}
            className={cn(ITEM, 'items-center gap-1.5 text-ink')}
          >
            <BracesIcon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
            <span className="truncate">{s.label}</span>
          </button>
        ))}
      </section>
    </div>
  );
}
