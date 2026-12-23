import { ArrowRightIcon, CheckIcon, PartyPopperIcon, XIcon } from 'lucide-react';
import { tooltipProps } from '../components/app/useTooltip';
import type { Checklist, ChecklistStepId } from './dashboardData';

const RING_RADIUS = 15;
const RING_LENGTH = 2 * Math.PI * RING_RADIUS;

function ProgressRing({ ratio, label }: { ratio: number; label: string }) {
  return (
    <span className="dash-ring" role="img" aria-label={label}>
      <svg viewBox="0 0 36 36" aria-hidden="true" focusable="false">
        <circle className="dash-ring__track" cx="18" cy="18" r={RING_RADIUS} />
        <circle
          className="dash-ring__value"
          cx="18"
          cy="18"
          r={RING_RADIUS}
          strokeDasharray={RING_LENGTH}
          strokeDashoffset={RING_LENGTH * (1 - ratio)}
        />
      </svg>
    </span>
  );
}

export function GettingStarted({
  checklist,
  onDismiss,
  onAction,
}: {
  checklist: Checklist;
  onDismiss(): void;
  onAction(step: ChecklistStepId): void;
}) {
  const { steps, done, total, complete } = checklist;
  return (
    <section
      className="dash-card dash-checklist dash-o-checklist"
      aria-labelledby="dash-checklist-title"
    >
      <div className="dash-checklist__header">
        <ProgressRing ratio={checklist.ratio} label={`${done} of ${total} steps done`} />
        <div className="dash-checklist__heading">
          <h2 id="dash-checklist-title" className="dash-card__title">
            {complete ? 'You’re all set' : 'Get set up'}
          </h2>
          <p className="dash-card__sub">
            {complete
              ? 'Every step done — your studio is ready for real work.'
              : `${done} of ${total} done · ticks itself off as you go`}
          </p>
        </div>
        <button
          type="button"
          className="dash-icon-button"
          aria-label="Dismiss the getting started checklist"
          tabIndex={0}
          {...tooltipProps('Dismiss')}
          onClick={onDismiss}
        >
          <XIcon size={15} strokeWidth={2} aria-hidden="true" />
        </button>
      </div>
      {complete ? (
        <div className="dash-checklist__complete">
          <PartyPopperIcon size={18} strokeWidth={1.8} aria-hidden="true" />
          <button tabIndex={0} type="button" className="button button--small" onClick={onDismiss}>
            Hide checklist
          </button>
        </div>
      ) : (
        <ol className="dash-checklist__steps">
          {steps.map((step, index) => {
            const isNext = checklist.next?.id === step.id;
            return (
              <li
                key={step.id}
                className={[
                  'dash-checklist__step',
                  step.done ? 'is-done' : '',
                  isNext ? 'is-next' : '',
                ]
                  .filter(Boolean)
                  .join(' ')}
              >
                <span className="dash-checklist__mark" aria-hidden="true">
                  {step.done ? <CheckIcon size={12} strokeWidth={3} /> : index + 1}
                </span>
                <span className="dash-checklist__text">
                  <span className="dash-checklist__title">
                    {step.title}
                    <span className="dash-sr-only">{step.done ? ' (done)' : ' (to do)'}</span>
                  </span>
                  {step.done ? null : (
                    <>
                      <span className="dash-checklist__desc">{step.description}</span>
                      <button
                        tabIndex={0}
                        type="button"
                        className="dash-checklist__action"
                        onClick={() => onAction(step.id)}
                      >
                        {step.actionLabel}
                        <ArrowRightIcon
                          size={13}
                          strokeWidth={2.2}
                          aria-hidden="true"
                          className="pt-flip-rtl"
                        />
                      </button>
                    </>
                  )}
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </section>
  );
}
