import type { SVGProps } from 'react';
import { cn } from '@linearbits/sdk/ui';

export type StatusIconVariant = 'default' | 'success' | 'warning' | 'destructive';

export interface StatusIconProps extends SVGProps<SVGSVGElement> {
  readonly variant?: StatusIconVariant | undefined;
  readonly hideBackground?: boolean | undefined;
}

export function InfoStatusIcon({ hideBackground = false, className, ...props }: StatusIconProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
      className={cn(
        hideBackground
          ? 'size-3.5 text-ink3'
          : 'size-4 rounded-xs bg-ink3/85 p-0.5 text-[var(--bg)]',
        className,
      )}
      {...props}
    >
      <path
        fillRule="evenodd"
        clipRule="evenodd"
        d="M15 8A7 7 0 1 1 1 8a7 7 0 0 1 14 0ZM9 5a1 1 0 1 1-2 0 1 1 0 0 1 2 0ZM6.75 8a.75.75 0 0 0 0 1.5h.75v1.75a.75.75 0 0 0 1.5 0v-2.5A.75.75 0 0 0 8.25 8h-1.5Z"
      />
    </svg>
  );
}

export function CriticalStatusIcon({
  hideBackground = false,
  className,
  ...props
}: StatusIconProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
      className={cn(
        hideBackground
          ? 'size-3.5 text-bad'
          : 'size-4 rounded-xs bg-bad p-0.5 text-[var(--bad-contrast)]',
        className,
      )}
      {...props}
    >
      <path
        fillRule="evenodd"
        clipRule="evenodd"
        d="M6.701 2.25c.577-1 2.02-1 2.598 0l5.196 9a1.5 1.5 0 0 1-1.299 2.25H2.804a1.5 1.5 0 0 1-1.3-2.25l5.197-9ZM8 4a.75.75 0 0 1 .75.75v3a.75.75 0 0 1-1.5 0v-3A.75.75 0 0 1 8 4Zm0 8a1 1 0 1 0 0-2 1 1 0 0 0 0 2Z"
      />
    </svg>
  );
}

export function WarningStatusIcon({
  hideBackground = false,
  className,
  ...props
}: StatusIconProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
      className={cn(
        hideBackground
          ? 'size-3.5 text-warn'
          : 'size-4 rounded-xs bg-warn p-0.5 text-[var(--warn-contrast)]',
        className,
      )}
      {...props}
    >
      <path
        fillRule="evenodd"
        clipRule="evenodd"
        d="M8 15A7 7 0 1 0 8 1a7 7 0 0 0 0 14ZM8 4a.75.75 0 0 1 .75.75v3a.75.75 0 0 1-1.5 0v-3A.75.75 0 0 1 8 4Zm0 8a1 1 0 1 0 0-2 1 1 0 0 0 0 2Z"
      />
    </svg>
  );
}

export function CheckStatusIcon({ hideBackground = false, className, ...props }: StatusIconProps) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      aria-hidden="true"
      className={cn(
        hideBackground
          ? 'size-3.5 text-good'
          : 'size-4 rounded-xs bg-good p-0.5 text-[var(--good-contrast)]',
        className,
      )}
      {...props}
    >
      <path
        strokeLinecap="round"
        strokeLinejoin="round"
        strokeWidth={3}
        d="m4.5 12.75 6 6 9-13.5"
      />
    </svg>
  );
}

/**
 * StatusIcon — semantic filled/glyph status icon family (`default`, `success`,
 * `warning`, `destructive`) with optional solid badge backing.
 *
 * Adapted from Supabase `packages/ui/src/components/StatusIcon.tsx`
 * (Apache-2.0).
 */
export function StatusIcon({ variant = 'default', ...props }: StatusIconProps) {
  if (variant === 'warning') return <WarningStatusIcon {...props} />;
  if (variant === 'destructive') return <CriticalStatusIcon {...props} />;
  if (variant === 'success') return <CheckStatusIcon {...props} />;
  return <InfoStatusIcon {...props} />;
}
