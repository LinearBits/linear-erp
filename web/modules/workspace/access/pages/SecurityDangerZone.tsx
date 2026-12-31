import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertTriangleIcon, Trash2Icon } from 'lucide-react';
import { Btn, TextConfirmDialog, useToast } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpSession } from '@erp-platform/api/session';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { errorText } from '../lib/format';
import { restoreUntilText, useWorkspaceCopies } from '../lib/workspaceCopy';
import { SettingsSection } from '../components/SettingsSection';

/** The owner's way to delete the whole workspace, confirmed by typing its name. */
export function DangerZoneSection({ workspaceName }: { readonly workspaceName: string }) {
  const toast = useToast();
  const navigate = useNavigate();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const deletingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const restoreDays = useWorkspaceCopies().data?.restoreDays ?? 0;
  const name = workspaceName.trim();

  const handleDelete = async () => {
    if (!name || busy || deletingRef.current) return;
    deletingRef.current = true;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('deleteTenantWorkspace', {
        confirmation_name: name,
      });
      toast.push(`Workspace "${workspaceName}" deleted.`, 'success');
      resetErpSession();
      invalidateErpResources('pad:workspaces:');
      void navigate(ERP_PATHS.workspaces, { replace: true });
    } catch (err) {
      setError(errorText(err, 'Could not delete workspace.'));
      setAsking(false);
    } finally {
      deletingRef.current = false;
      setBusy(false);
    }
  };

  return (
    <SettingsSection
      title="Delete the workspace"
      icon={AlertTriangleIcon}
      description={`Everyone loses access at once, in every company. ${restoreUntilText(restoreDays)} Make a copy first if you need the records, and cancel your subscription under Billing.`}
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <Btn
        variant="danger"
        disabled={!name}
        icon={<Trash2Icon className="size-3.5" />}
        onClick={() => setAsking(true)}
      >
        Delete workspace
      </Btn>
      <TextConfirmDialog
        open={asking}
        onClose={() => {
          if (!busy) setAsking(false);
        }}
        onConfirm={() => void handleDelete()}
        title={`Delete ${name}?`}
        description={`Everyone loses access at once, in every company. ${restoreUntilText(restoreDays)}`}
        confirmString={name}
        confirmLabel="Delete workspace"
        loading={busy}
      />
    </SettingsSection>
  );
}
