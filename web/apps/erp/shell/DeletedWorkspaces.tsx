import { useState } from 'react';
import { ArchiveRestoreIcon } from 'lucide-react';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { formatDate } from '@erp/kit/format';
import { restoreErpWorkspace, type ErpDeletedWorkspace } from '@erp/platform/bridgeApi';

function DeletedWorkspace({ workspace }: { readonly workspace: ErpDeletedWorkspace }) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const restore = async () => {
    setBusy(true);
    setError(null);
    try {
      const restored = await restoreErpWorkspace(workspace.tenantId);
      toast.push(
        restored.lostHost
          ? `${workspace.tenantName} is back. Its web address "${restored.lostHost}" was taken meanwhile, so open it from this list.`
          : `${workspace.tenantName} is back`,
        'success',
      );
      invalidateErpResources('pad:workspaces');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'The workspace could not be restored.');
      setBusy(false);
    }
  };

  return (
    <li className="flex flex-col gap-2 rounded-[var(--radius)] border border-border-default bg-surface-100 p-4 sm:flex-row sm:items-center">
      <div className="min-w-0 flex-1">
        <h3 className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
          {workspace.tenantName}
        </h3>
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {`Deleted ${formatDate(workspace.deletedAt)}. You can bring it back until ${formatDate(workspace.restoreUntil)}.`}
        </p>
        {error && <ErpFormError>{error}</ErpFormError>}
      </div>
      <Btn
        loading={busy}
        aria-label={`Restore ${workspace.tenantName}`}
        icon={<ArchiveRestoreIcon className="size-3.5" />}
        onClick={() => void restore()}
      >
        Restore
      </Btn>
    </li>
  );
}

/** Workspaces the member deleted and can still bring back. */
export function DeletedWorkspaces({
  workspaces,
}: {
  readonly workspaces: readonly ErpDeletedWorkspace[];
}) {
  if (!workspaces.length) return null;
  return (
    <section
      aria-labelledby="deleted-workspaces"
      className="mt-6 flex flex-col gap-3 border-t border-border-muted pt-5"
    >
      <h2 id="deleted-workspaces" className={cn(chromeText.title, 'text-ink')}>
        Deleted workspaces
      </h2>
      <ul className="flex flex-col gap-2">
        {workspaces.map((workspace) => (
          <DeletedWorkspace key={workspace.tenantId} workspace={workspace} />
        ))}
      </ul>
    </section>
  );
}
