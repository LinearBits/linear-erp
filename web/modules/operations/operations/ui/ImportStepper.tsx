import type { Ref } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** Where the import wizard is, after a target is chosen. */
export type ImportStep = 'file' | 'map' | 'preview' | 'run' | 'done';

const STEPS: readonly { id: ImportStep | 'target'; label: string }[] = [
  { id: 'target', label: 'What' },
  { id: 'file', label: 'File' },
  { id: 'map', label: 'Columns' },
  { id: 'preview', label: 'Check' },
  { id: 'done', label: 'Import' },
];

/**
 * The wizard's steps as numbered pills: done, current, and still to come.
 * The current one takes `currentRef` and can hold focus, so a step change
 * that took the focused control away can say where the viewer is.
 */
export function ImportStepper({
  current,
  currentRef,
}: {
  readonly current: ImportStep | 'target';
  readonly currentRef?: Ref<HTMLLIElement> | undefined;
}) {
  const index = STEPS.findIndex((s) => s.id === (current === 'run' ? 'done' : current));
  return (
    <ol aria-label="Import steps" className="m-0 flex list-none flex-wrap items-center gap-1 p-0">
      {STEPS.map((step, i) => {
        const state = i < index ? 'done' : i === index ? 'current' : 'next';
        return (
          <li
            key={step.id}
            ref={state === 'current' ? currentRef : undefined}
            tabIndex={state === 'current' ? -1 : undefined}
            aria-current={state === 'current' ? 'step' : undefined}
            className={cn(
              chromeText.xs,
              focusRing,
              'flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-medium',
              state === 'current' &&
                'border-border-brand bg-primary-solid text-primary-solid-foreground',
              state === 'done' &&
                'border-border-default bg-surface-200 text-foreground',
              state === 'next' && 'border-border-default bg-surface-75 text-foreground-lighter',
            )}
          >
            <span className="tabular-nums">{i + 1}</span>
            {step.label}
          </li>
        );
      })}
    </ol>
  );
}
