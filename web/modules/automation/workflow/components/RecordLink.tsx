import { Link } from 'react-router-dom';
import { cn, focusRing } from '@linearbits/sdk/ui';
import { entityNoun } from '@erp/kit/entity';
import { useRecordPath } from '../lib/recordLink';

/** A record by its name, as a link for somebody who may open it. */
export function RecordLink({
  entityType,
  id,
  name,
  className,
}: {
  readonly entityType: string;
  readonly id: string;
  readonly name: string;
  readonly className?: string | undefined;
}) {
  const path = useRecordPath()(entityType, id);
  const shown = name || (entityType ? `A ${entityNoun(entityType)}` : 'A record');
  return path ? (
    <Link
      to={path}
      className={cn(focusRing, 'text-accent underline-offset-2 hover:underline', className)}
      onClick={(event) => event.stopPropagation()}
    >
      {shown}
    </Link>
  ) : (
    <span className={className}>{shown}</span>
  );
}
