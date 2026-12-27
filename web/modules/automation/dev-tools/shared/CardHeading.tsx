import type { ReactNode } from 'react';
import { ACTION_BADGE, CARD_HEADING, EYEBROW, STEP_BADGE } from './board';

const COMPACT_TITLE = 'mt-1 text-[15px] font-bold leading-tight tracking-[-.035em]';
const HERO_TITLE =
  'mt-1 font-[family-name:var(--font-playful)] text-[clamp(24px,2.7vw,34px)] font-semibold leading-none tracking-[-.035em]';

/**
 * A puzzle card's drag handle: the numbered eyebrow, the card title, and the
 * card's own control on the right. Double-clicking it focuses the card.
 */
export function CardHeading({
  kind,
  eyebrow,
  step,
  icon,
  lead,
  action,
  title,
  onFocus,
  children,
}: {
  /** `hero` for the board's first, wide card; `compact` for the four that plug into it. */
  readonly kind: 'hero' | 'compact';
  /** The eyebrow's accent colour classes. */
  readonly eyebrow: string;
  readonly step: string;
  readonly icon: ReactNode;
  readonly lead: string;
  readonly action: string;
  readonly title: string;
  readonly onFocus: () => void;
  readonly children?: ReactNode;
}) {
  return (
    <div
      className={`drag-handle cursor-grab items-center active:cursor-grabbing ${CARD_HEADING}`}
      onDoubleClick={onFocus}
      title="Double-click to focus this card"
    >
      <div className="min-w-0">
        <span className={`${eyebrow} ${EYEBROW}`}>
          <b className={STEP_BADGE}>{step}</b>
          {icon} {lead} <i className={ACTION_BADGE}>{action}</i>
        </span>
        <h2 className={kind === 'hero' ? HERO_TITLE : COMPACT_TITLE}>{title}</h2>
      </div>
      {children}
    </div>
  );
}
