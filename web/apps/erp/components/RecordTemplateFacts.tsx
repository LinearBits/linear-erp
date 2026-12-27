import type { RecordFact } from '@erp/kit/recordTemplates';

const SHOWN = 4;

/** What a template fills in, on its card. */
export function RecordTemplateFacts({ facts }: { readonly facts: readonly RecordFact[] }) {
  if (facts.length === 0) return null;
  const shown = facts.slice(0, SHOWN);
  const more = facts.length - shown.length;
  return (
    <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[12px] leading-snug">
      {shown.map((fact) => (
        <li key={fact.key} className="flex min-w-0 items-baseline gap-2">
          <span className="shrink-0 text-ink3">{fact.label}</span>
          <span className="ms-auto min-w-0 truncate text-end text-ink2">{fact.display}</span>
        </li>
      ))}
      {more > 0 && <li className="text-ink3">and {more} more</li>}
    </ul>
  );
}
