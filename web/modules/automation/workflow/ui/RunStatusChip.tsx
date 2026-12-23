import { Loader2Icon } from 'lucide-react';
import { Chip } from '@linearbits/sdk/ui';
import { runPresentation, stepPresentation } from '../lib/runs';

/** A run's status (or one step's, with `step`) as a toned chip; a live one spins. */
export function RunStatusChip({
  status,
  step = false,
}: {
  readonly status: string;
  readonly step?: boolean | undefined;
}) {
  const shown = step ? stepPresentation(status) : runPresentation(status);
  const spinning = shown.live && shown.phase !== 'waiting' && shown.label !== 'Not started';
  return (
    <Chip
      tone={shown.tone}
      icon={
        spinning ? (
          <Loader2Icon
            aria-hidden="true"
            className="size-3 animate-spin motion-reduce:animate-none"
          />
        ) : null
      }
    >
      {shown.label}
    </Chip>
  );
}
