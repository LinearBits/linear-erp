import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { AlertTriangleIcon, Trash2Icon } from 'lucide-react';
import { Btn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpSession } from '@erp-platform/api/session';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { errorText } from '../lib/format';
import { restoreUntilText, useWorkspaceCopies } from '../lib/workspaceCopy';
import { SettingsSection } from '../ui/SettingsSection';

/** The owner's way to delete the whole workspace, confirmed by typing its name. */
export function DangerZoneSection({ workspaceName }: { readonly workspaceName: string }) {
  const toast = useToast();
  const navigate = useNavigate();
  const [confirmText, setConfirmText] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const restoreDays = useWorkspaceCopies().data?.restoreDays ?? 0;
  const matches = workspaceName.trim().length > 0 && confirmText.trim() === workspaceName.trim();

  const handleDelete = async (e: FormEvent) => {
    e.preventDefault();
    if (!matches) return;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('deleteTenantWorkspace', {
        confirmation_name: confirmText.trim(),
      });
      toast.push(`Workspace "${workspaceName}" deleted.`, 'success');
      resetErpSession();
      invalidateErpResources('pad:workspaces:');
      void navigate(ERP_PATHS.workspaces, { replace: true });
    } catch (err) {
      setError(errorText(err, 'Could not delete workspace.'));
    } finally {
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
      <ErpStack
        as="form"
        tight
        onSubmit={(e) => {
          void handleDelete(e);
        }}
      >
        <Field
          label={`Type "${workspaceName || 'workspace name'}" to confirm deletion`}
          hint="Only the workspace owner may delete the workspace."
        >
          <TextInput
            value={confirmText}
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => setConfirmText(e.target.value)}
            placeholder={workspaceName || 'Workspace name'}
            disabled={busy || !workspaceName}
          />
        </Field>
        <div>
          <Btn
            type="submit"
            variant="danger"
            disabled={!matches}
            loading={busy}
            icon={<Trash2Icon className="size-3.5" />}
          >
            Delete workspace
          </Btn>
        </div>
      </ErpStack>
    </SettingsSection>
  );
}
