import { useState } from 'react';
import { DatabaseBackupIcon, XIcon } from 'lucide-react';
import { Admonition, cn, focusRing } from '@linearbits/sdk/ui';
import { useErpBootstrap } from '@erp/hooks/useErpSession';

/**
 * Tells the administrator of a shop's own install that its nightly backup has
 * stopped. The server sends `lateBackup` to nobody else.
 */
export function ErpBackupNotice() {
  const late = useErpBootstrap().data?.lateBackup;
  const [hidden, setHidden] = useState(false);
  if (!late || hidden) return null;
  return (
    <div
      data-print="hide"
      className="flex shrink-0 flex-col border-b border-border-default bg-surface-75 px-3 py-1.5 sm:px-4"
    >
      <Admonition
        type="warning"
        role="alert"
        icon={<DatabaseBackupIcon aria-hidden="true" className="size-3.5" />}
        title={
          late.lastGoodAt
            ? `The last good backup of this shop is from ${new Date(late.lastGoodAt).toLocaleString()}.`
            : 'This shop has no backup yet.'
        }
        description={`${late.lastError ? `The last try failed: ${late.lastError}. ` : ''}Check that the backup disk is plugged in, then run self-host.sh up and self-host.sh backup on the shop computer.`}
        className="px-3 py-2"
        actions={
          <button
            type="button"
            tabIndex={0}
            aria-label="Hide the backup warning until the page is opened again"
            onClick={() => setHidden(true)}
            className={cn(
              focusRing,
              'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
            )}
          >
            <XIcon aria-hidden="true" className="size-3.5" />
          </button>
        }
      />
    </div>
  );
}
