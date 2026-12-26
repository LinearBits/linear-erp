import { PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, RADIUS_SHELL } from '@linearbits/sdk/ui';
import { modKeyLabel } from '../components/keys';
import { canvasHintBody } from './canvasHelpers';

/** Shown over a canvas with no steps past the trigger: what to do first, and the key shortcuts. */
export function CanvasHint({
  editable,
  hasTrigger,
  paletteShown,
  onAddStep,
}: {
  readonly editable: boolean;
  readonly hasTrigger: boolean;
  /** The side palette is on screen from `md`, so the Add step button is only needed below it. */
  readonly paletteShown: boolean;
  readonly onAddStep: () => void;
}) {
  return (
    <div
      className={cn(
        RADIUS_SHELL,
        'pointer-events-auto flex max-w-sm flex-col gap-2 border border-dashed border-edge2 bg-panel p-3 text-center shadow-[var(--shadow-md)]',
      )}
    >
      <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
        {editable
          ? hasTrigger
            ? 'Add what happens next'
            : 'Start with a trigger'
          : 'This workflow has no steps yet'}
      </p>
      {editable &&
        (paletteShown ? (
          <>
            <p className={cn(chromeText.xs, 'text-ink3 max-md:hidden')}>
              {canvasHintBody(hasTrigger, 'palette')}
            </p>
            <p className={cn(chromeText.xs, 'text-ink3 md:hidden')}>
              {canvasHintBody(hasTrigger, 'button')}
            </p>
          </>
        ) : (
          <p className={cn(chromeText.xs, 'text-ink3')}>{canvasHintBody(hasTrigger, 'button')}</p>
        ))}
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Press <kbd className="font-mono text-ink2">?</kbd> for shortcuts
        {editable ? (
          <>
            {' '}
            · <kbd className="font-mono text-ink2">{modKeyLabel()} S</kbd> saves
          </>
        ) : null}
      </p>
      {editable && (
        <Btn
          variant="primary"
          className={cn('self-center', paletteShown && 'md:hidden')}
          icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
          onClick={onAddStep}
        >
          Add step
        </Btn>
      )}
    </div>
  );
}
