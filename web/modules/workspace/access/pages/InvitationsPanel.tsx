import { useRef, useState } from 'react';
import { MailPlusIcon } from 'lucide-react';
import { Btn, Chip, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { useFocusRescue, type FocusTarget } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ConfirmDialog } from '@erp/components/Sheet';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import {
  listInvitations,
  resendInvitation,
  revokeInvitation,
  type CreatedInvitation,
  type Invitation,
} from '../lib/api';
import { canGrantRole, heldRoleLabel } from '../lib/roles';
import { errorText } from '../lib/format';
import { When } from '../components/When';

const LABEL = 'Invitations waiting';

/**
 * Invitations sent to people who already had an ERP account, until they
 * accept. `pageFailed` keeps its own load failure quiet when the page has
 * already announced one. `fallback` takes focus when revoking the last
 * invitation takes the whole panel away.
 */
export function InvitationsPanel({
  companyId,
  canRevoke,
  callerRole,
  canRenew,
  onRenewed,
  pageFailed = false,
  fallback,
}: {
  readonly companyId: string;
  readonly canRevoke: boolean;
  readonly callerRole: string | undefined;
  readonly canRenew: boolean;
  readonly onRenewed: (invitation: CreatedInvitation) => void;
  readonly pageFailed?: boolean | undefined;
  readonly fallback?: FocusTarget;
}) {
  const toast = useToast();
  const [revoking, setRevoking] = useState<Invitation | null>(null);
  const [busy, setBusy] = useState(false);
  const invitations = useErpResource('access:invitations', (signal) =>
    listInvitations(companyId, signal),
  );
  const rows = invitations.data ?? [];
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef, { fallback });

  const [renewing, setRenewing] = useState<string | null>(null);
  const renew = async (inv: Invitation) => {
    setRenewing(inv.id);
    try {
      const renewed = await resendInvitation(companyId, inv.id);
      invalidateErpResources('access:invitations');
      onRenewed(renewed);
    } catch (err) {
      toast.push(errorText(err, 'Could not renew the invitation.'), 'error');
    } finally {
      setRenewing(null);
    }
  };

  const revoke = async () => {
    if (!revoking) return;
    setBusy(true);
    try {
      await revokeInvitation(companyId, revoking.id);
      rescue();
      invalidateErpResources('access:invitations');
      toast.push(`The invitation to ${revoking.email} is revoked`, 'success');
      setRevoking(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not revoke the invitation.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const columns: DataTableColumn<Invitation>[] = [
    { key: 'email', header: 'Email', render: (inv) => inv.email },
    {
      key: 'role',
      header: 'Roles',
      render: (inv) => (
        <span className="flex flex-wrap gap-1">
          {inv.roles.map((role) => (
            <Chip key={role.roleId || role.roleType} tone="accent" icon={null}>
              {heldRoleLabel(role.roleType, role.name, role.branches)}
            </Chip>
          ))}
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      render: (inv) => (
        <Chip tone={inv.status === 'expired' ? 'bad' : 'warn'} icon={null}>
          {inv.status === 'expired' ? 'Expired' : 'Waiting'}
        </Chip>
      ),
    },
    { key: 'sent', header: 'Sent', render: (inv) => <When value={inv.invitedAt} /> },
    { key: 'expires', header: 'Expires', render: (inv) => <When value={inv.expiresAt} /> },
    ...(canRenew
      ? [
          {
            key: '__renew',
            header: 'Renew',
            headerHidden: true,
            render: (inv: Invitation) =>
              inv.roles.every((role) => canGrantRole(callerRole, role.roleType)) && (
                <Btn
                  size="xs"
                  variant="quiet"
                  disabled={renewing !== null}
                  loading={renewing === inv.id}
                  aria-label={`Renew the invitation to ${inv.email}`}
                  onClick={() => void renew(inv)}
                >
                  Renew link
                </Btn>
              ),
          },
        ]
      : []),
    ...(canRevoke
      ? [
          {
            key: '__revoke',
            header: 'Revoke',
            headerHidden: true,
            align: 'right' as const,
            render: (inv: Invitation) => (
              <Btn
                size="xs"
                variant="danger"
                aria-label={`Revoke the invitation to ${inv.email}`}
                onClick={() => setRevoking(inv)}
              >
                Revoke
              </Btn>
            ),
          },
        ]
      : []),
  ];

  if (rows.length === 0 && !invitations.error) return null;
  return (
    <ErpSection
      title={LABEL}
      icon={MailPlusIcon}
      count={invitations.data ? rows.length : undefined}
      description="People can join from their invitation link or their workspace list. Renewing a link replaces the earlier one."
    >
      {invitations.data && invitations.lastError && (
        <RefreshFailed
          quiet
          what="the latest invitations"
          error={invitations.lastError}
          onRetry={invitations.reload}
        />
      )}
      {invitations.error && !invitations.data ? (
        <LoadFailed
          bare
          quiet={pageFailed}
          title="Invitations could not load"
          error={invitations.error}
          onRetry={invitations.reload}
        />
      ) : (
        <div ref={listRef} className="min-w-0">
          <DataTable
            label={LABEL}
            columns={columns}
            rows={rows}
            rowKey={(inv) => inv.id}
            loading={invitations.loading}
            empty={{ title: 'No invitations waiting' }}
          />
        </div>
      )}
      <ConfirmDialog
        open={revoking !== null}
        title="Revoke this invitation?"
        body={`The invitation to ${revoking?.email ?? 'this person'} stops working at once.`}
        confirmLabel="Revoke"
        busy={busy}
        onConfirm={() => void revoke()}
        onClose={() => setRevoking(null)}
      />
    </ErpSection>
  );
}
