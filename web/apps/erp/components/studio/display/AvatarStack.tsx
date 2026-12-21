import { chromeText, cn } from '@linearbits/sdk/ui';

export interface AvatarStackPerson {
  readonly name: string;
  readonly image?: string | undefined;
}

export interface AvatarStackProps {
  readonly avatars: readonly AvatarStackPerson[];
  readonly maxVisible?: number | undefined;
  readonly orientation?: 'horizontal' | 'vertical' | undefined;
  readonly className?: string | undefined;
}

export function getAvatarInitials(name: string): string {
  return name
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0]!.toUpperCase())
    .join('');
}

/**
 * AvatarStack — overlapping avatar group with initials fallback, hover title
 * tooltips, and `+N` overflow counter pill for approvers, task assignees, and
 * shift crews.
 *
 * Adapted from Supabase UI Library
 * `apps/ui-library/registry/default/blocks/realtime-avatar-stack/components/avatar-stack.tsx`
 * (Apache-2.0).
 */
export function AvatarStack({
  avatars,
  maxVisible = 3,
  orientation = 'horizontal',
  className,
}: AvatarStackProps) {
  const safeMax = Math.max(1, maxVisible);
  const shown = avatars.slice(0, safeMax);
  const hidden = avatars.slice(safeMax);

  return (
    <div
      role="list"
      aria-label={`${avatars.length} ${avatars.length === 1 ? 'person' : 'people'}`}
      className={cn(
        'flex items-center',
        orientation === 'vertical'
          ? 'flex-col -space-y-2'
          : 'flex-row -space-x-2 rtl:space-x-reverse',
        className,
      )}
    >
      {shown.map((person, idx) => (
        <div
          key={`${person.name}-${idx}`}
          role="listitem"
          title={person.name}
          className="relative inline-flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-full border-2 border-surface-100 bg-surface-200 text-ink hover:z-10"
        >
          {person.image ? (
            <img src={person.image} alt={person.name} className="size-full object-cover" />
          ) : (
            <span className={cn(chromeText.tight, 'font-medium')}>
              {getAvatarInitials(person.name) || '?'}
            </span>
          )}
        </div>
      ))}
      {hidden.length > 0 && (
        <div
          role="listitem"
          title={hidden.map((p) => p.name).join(', ')}
          aria-label={`${hidden.length} more: ${hidden.map((p) => p.name).join(', ')}`}
          className={cn(
            chromeText.tight,
            'relative inline-flex size-7 shrink-0 items-center justify-center rounded-full border-2 border-surface-100 bg-surface-75 font-medium text-ink2 tabular-nums',
          )}
        >
          +{hidden.length}
        </div>
      )}
    </div>
  );
}
