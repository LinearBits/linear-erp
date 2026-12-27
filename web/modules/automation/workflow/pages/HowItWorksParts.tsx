import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { RuleField } from '../lib/ruleFields';
import { sentence } from '../lib/ruleSteps';

/** The pieces the part "How this rule works" is made of. */

/** One stop on the way from the question to the answer, in an ordered list. */
export function Part({
  place,
  title,
  children,
}: {
  readonly place: number;
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <li className="group relative flex gap-3 pb-4 last:pb-0">
      <span
        aria-hidden="true"
        className="absolute start-3 top-7 bottom-1 w-px bg-edge2 group-last:hidden"
      />
      <span
        aria-hidden="true"
        className={cn(
          chromeText.xs,
          'erp-num grid size-6 shrink-0 place-items-center rounded-full border border-edge2 bg-panel2 font-medium text-ink2',
        )}
      >
        {place}
      </span>
      <div className="grid min-w-0 flex-1 grid-cols-1 gap-1.5 text-sm text-ink2">
        <h3 className="m-0 pt-0.5 text-sm font-semibold text-ink">{title}</h3>
        {children}
      </div>
    </li>
  );
}

export function Say({ children }: { readonly children: ReactNode }) {
  return <p className="m-0 wrap-anywhere">{children}</p>;
}

/** Fields by their labels, each with what it means. */
export function Fields({
  label,
  fields,
  meaning,
}: {
  readonly label: string;
  readonly fields: readonly RuleField[];
  readonly meaning: (field: RuleField) => string;
}) {
  return (
    <ul aria-label={label} className="m-0 list-none space-y-1 p-0">
      {fields.map((field) => {
        const said = sentence(meaning(field));
        return (
          <li key={field.path} className="wrap-anywhere">
            <span className="font-medium text-ink">{field.label}</span>
            {said && `: ${said}`}
          </li>
        );
      })}
    </ul>
  );
}

export function More({
  title,
  children,
}: {
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <details>
      <summary className={cn(chromeText.xs, 'cursor-pointer text-ink2')}>{title}</summary>
      <div className="mt-2">{children}</div>
    </details>
  );
}

export function LastTry({ children }: { readonly children: ReactNode }) {
  return (
    <div className="grid w-full grid-cols-1 gap-1 border-t border-edge pt-1.5">
      <span className={cn(chromeText.xs, 'block text-ink3')}>In the last try</span>
      {children}
    </div>
  );
}
