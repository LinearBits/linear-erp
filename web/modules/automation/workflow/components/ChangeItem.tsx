import type { ReactNode } from 'react';
import { Chip } from '@linearbits/sdk/ui';

const KINDS = {
  added: { label: 'New', tone: 'good' },
  removed: { label: 'Gone', tone: 'bad' },
  changed: { label: 'Changed', tone: 'warn' },
} as const;

/** One thing a version does otherwise than the one before it, as an item of a list. */
export function ChangeItem({
  kind,
  place,
  before,
  after,
}: {
  readonly kind: keyof typeof KINDS;
  readonly place: ReactNode;
  readonly before?: string | undefined;
  readonly after?: string | undefined;
}) {
  return (
    <li className="space-y-1 text-sm">
      <p className="m-0 flex flex-wrap items-center gap-2">
        <Chip tone={KINDS[kind].tone} icon={null}>
          {KINDS[kind].label}
        </Chip>
        <span className="font-medium text-ink">{place}</span>
      </p>
      {before !== undefined && (
        <p className="m-0 wrap-anywhere whitespace-pre-line text-ink3">
          {after === undefined ? '' : 'Was: '}
          {before}
        </p>
      )}
      {after !== undefined && (
        <p className="m-0 wrap-anywhere whitespace-pre-line text-ink">
          {before === undefined ? '' : 'Becomes: '}
          {after}
        </p>
      )}
    </li>
  );
}
