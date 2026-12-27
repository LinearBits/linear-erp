import { useState } from 'react';
import { ClipboardCheckIcon, CloudOffIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import type { SaveProblem } from '../hooks/useCountSheet';
import type { CountSummary } from '../lib/countSheet';

/** Whether every count typed here has reached the server. */
export function SavedNote({
  unsaved,
  stuck,
  saving,
  problem,
  onRetry,
}: {
  readonly unsaved: number;
  /** Counts that wait for a decision, not for the connection. */
  readonly stuck: number;
  readonly saving: boolean;
  readonly problem: SaveProblem | null;
  readonly onRetry: () => void;
}) {
  const waiting = unsaved - stuck;
  return (
    <p role="status" className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2 text-ink3')}>
      {problem && waiting > 0 ? (
        <>
          <CloudOffIcon aria-hidden="true" className="size-3.5 text-warn" />
          <span className="text-warn">
            {problem.passing
              ? `${countOf(waiting, 'count')} not saved yet. Trying again by itself; keep this page open.`
              : `${countOf(waiting, 'count')} not saved. ${problem.message}`}
          </span>
          <Btn variant="ghost" size="xs" loading={saving} onClick={onRetry}>
            Save now
          </Btn>
        </>
      ) : waiting > 0 || saving ? (
        'Saving…'
      ) : stuck > 0 ? (
        <span className="text-warn">
          {`${countOf(stuck, 'line')} ${stuck === 1 ? 'needs' : 'need'} your attention. The rest is saved.`}
        </span>
      ) : (
        'Everything you counted is saved. You can stop here and go on later, on any device.'
      )}
    </p>
  );
}

/** Notes and the button that ends the counting. */
export function FinishCountPanel({
  summary,
  notes,
  onNotes,
  error,
  finishing,
  onFinish,
}: {
  readonly summary: CountSummary;
  readonly notes: string;
  readonly onNotes: (notes: string) => void;
  readonly error: string | null;
  readonly finishing: boolean;
  readonly onFinish: () => void;
}) {
  return (
    <ErpSection title="Finish the count" padded collapsible={false}>
      <ErpStack tight>
        <Field label="Notes">
          <TextArea
            placeholder="Counted before opening. The top shelf is still to do."
            rows={2}
            value={notes}
            onChange={(e) => onNotes(e.target.value)}
          />
        </Field>
        {error && <ErpFormError>{error}</ErpFormError>}
        <ErpToolbar
          label="Count actions"
          className="border-t border-edge pt-[var(--erp-gap,0.5rem)]"
          start={
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Everybody counting this sheet should be done. Finishing works out the differences;
              stock changes when the count is approved.
            </span>
          }
          end={
            <Btn
              variant="primary"
              disabled={summary.counted === 0 && summary.lines === 0}
              loading={finishing}
              icon={<ClipboardCheckIcon className="size-3.5" />}
              onClick={onFinish}
            >
              Finish the count
            </Btn>
          }
        />
      </ErpStack>
    </ErpSection>
  );
}

export type BlankLines = 'keep' | 'zero';

const BLANK_CHOICES: readonly {
  readonly value: BlankLines;
  readonly label: string;
  readonly hint: string;
}[] = [
  {
    value: 'keep',
    label: 'Leave their stock as it is',
    hint: 'They stay on the count as not counted.',
  },
  {
    value: 'zero',
    label: 'Count them as 0',
    hint: 'Nothing was found. Approving the count takes them out of stock.',
  },
];

/** Asks what becomes of the lines of a full count nobody counted. */
export function BlankLinesSheet({
  blank,
  finishing,
  onFinish,
  onShow,
  onClose,
}: {
  readonly blank: number;
  readonly finishing: boolean;
  readonly onFinish: (blank: BlankLines) => void;
  /** Closes and lists what is not counted. */
  readonly onShow: () => void;
  readonly onClose: () => void;
}) {
  const [choice, setChoice] = useState<BlankLines>('keep');
  return (
    <Sheet
      open
      onClose={onClose}
      busy={finishing}
      title={`${countOf(blank, 'line')} ${blank === 1 ? 'is' : 'are'} not counted`}
      subtitle="Decide what happens to them"
      footer={
        <>
          <Btn variant="quiet" onClick={onShow} disabled={finishing}>
            Show them
          </Btn>
          <Btn variant="primary" loading={finishing} onClick={() => onFinish(choice)}>
            Finish the count
          </Btn>
        </>
      }
    >
      <fieldset className="flex flex-col gap-3">
        <legend className="sr-only">Lines that are not counted</legend>
        {BLANK_CHOICES.map((option) => (
          <label key={option.value} className="flex items-start gap-2">
            <input
              type="radio"
              name="blank-lines"
              className="mt-0.5 size-4 accent-[var(--accent)]"
              checked={choice === option.value}
              onChange={() => setChoice(option.value)}
            />
            <span>
              <span className={cn(chromeText.sm, 'block text-ink')}>{option.label}</span>
              <span className={cn(chromeText.xs, 'text-ink3')}>{option.hint}</span>
            </span>
          </label>
        ))}
      </fieldset>
    </Sheet>
  );
}
