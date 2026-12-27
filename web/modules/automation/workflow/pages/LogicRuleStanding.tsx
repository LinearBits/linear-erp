import { useState } from 'react';
import { PowerIcon, Trash2Icon } from 'lucide-react';
import { Btn, Chip } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ConfirmDialog } from '@erp/components/Sheet';
import { TextLink } from '../components/links';
import {
  isOwnRule,
  ruleRunsSentence,
  standingChips,
  type RuleStanding as Standing,
} from '../lib/ruleStanding';

/** Whether a rule decides and whose version does, with the way to turn the company's off, on again, or away. */
export function LogicRuleStanding({
  standing,
  asked,
  askedUnread = false,
  waiting,
  mayTurnOff,
  onTurnOn,
  onTurnOff,
  onDelete,
  busy,
}: {
  readonly standing: Standing;
  /** False when the company switched the rule off; undefined while that is not known. */
  readonly asked: boolean | undefined;
  /** Whether it was switched off could not be read. */
  readonly askedUnread?: boolean | undefined;
  readonly waiting: boolean;
  readonly mayTurnOff: boolean;
  /** Publishes what is written; absent when there is nothing to publish or the person may not. */
  readonly onTurnOn?: (() => void) | undefined;
  readonly onTurnOff: () => Promise<boolean>;
  /** Deletes what the company wrote; absent when it wrote nothing or the person may not. */
  readonly onDelete?: (() => Promise<boolean>) | undefined;
  readonly busy: boolean;
}) {
  const [asking, setAsking] = useState<'turn-off' | 'delete' | null>(null);
  const own = isOwnRule(standing);
  const live = standing.source === 'company' && standing.published;
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <div className="flex min-w-0 flex-1 basis-72 flex-wrap items-center gap-2 text-sm text-ink2">
        {standingChips(standing, { asked: asked !== false, waiting }).map((chip) => (
          <Chip key={chip.label} tone={chip.tone} icon={null}>
            {chip.label}
          </Chip>
        ))}
        <span>
          {asked === false
            ? 'This rule is not asked. The ERP decides without it.'
            : ruleRunsSentence(standing)}
          {askedUnread && ' Whether your company switched it off could not be read.'}
          {waiting && (
            <>
              {' '}
              A change waits for approval.{' '}
              <TextLink to={erpModulePath('workflow', 'logic-changes')}>See it</TextLink>
            </>
          )}
        </span>
      </div>
      {own && !live && !waiting && onTurnOn && (
        <Btn
          variant="ghost"
          size="xs"
          disabled={busy}
          icon={<PowerIcon aria-hidden="true" className="size-3" />}
          onClick={onTurnOn}
        >
          Turn it on
        </Btn>
      )}
      {live && mayTurnOff && (
        <Btn
          variant="ghost"
          size="xs"
          disabled={busy}
          icon={<PowerIcon aria-hidden="true" className="size-3" />}
          onClick={() => setAsking('turn-off')}
        >
          {own ? 'Turn it off' : 'Stop using your version'}
        </Btn>
      )}
      {!live && !waiting && onDelete && (
        <Btn
          variant="ghost"
          size="xs"
          disabled={busy}
          icon={<Trash2Icon aria-hidden="true" className="size-3" />}
          onClick={() => setAsking('delete')}
        >
          {own ? 'Delete it' : 'Delete your draft'}
        </Btn>
      )}
      <ConfirmDialog
        open={asking === 'turn-off'}
        title={own ? 'Turn this rule off?' : 'Stop using your version?'}
        body={`${
          own
            ? 'It decides nothing from then on. What you wrote is kept, and publishing it turns it on again.'
            : 'The ERP then decides as it did before you published it. What you wrote is kept as a draft, and publishing it puts it back into use.'
        }${waiting ? ' The change that waits for approval is taken back too.' : ''}`}
        confirmLabel={own ? 'Turn it off' : 'Stop using it'}
        busyLabel={own ? 'Turning it off…' : 'Taking it out of use…'}
        tone="primary"
        busy={busy}
        onConfirm={() => void onTurnOff().then((done) => done && setAsking(null))}
        onClose={() => setAsking(null)}
      />
      <ConfirmDialog
        open={asking === 'delete'}
        title={own ? 'Delete this rule?' : 'Delete your draft?'}
        body={
          own
            ? 'What you wrote is gone for good. The rule is off, so nothing decides differently.'
            : 'What you wrote is gone for good. It is not in use, so nothing decides differently.'
        }
        confirmLabel={own ? 'Delete the rule' : 'Delete the draft'}
        busyLabel="Deleting…"
        busy={busy}
        onConfirm={() => void onDelete?.().then((done) => done && setAsking(null))}
        onClose={() => setAsking(null)}
      />
    </div>
  );
}
