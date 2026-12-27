import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ShieldOffIcon, Trash2Icon, UserCheckIcon, UserXIcon } from 'lucide-react';
import { Btn, TextConfirmDialog, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ConfirmDialog } from '@erp/components/Sheet';
import { errorText } from '../lib/format';

type Pending = 'deactivate' | 'reactivate' | 'mfa' | 'delete';

interface Rights {
  /** users:edit: switch the login off and on. */
  readonly canChangeStatus: boolean;
  /** users:admin: turn off a lost authenticator. */
  readonly canResetMfa: boolean;
  /** users:delete. */
  readonly canDelete: boolean;
}

const COPY: Record<
  Pending,
  { title: string; body: (name: string) => string; confirm: string; done: (name: string) => string }
> = {
  deactivate: {
    title: 'Deactivate this login?',
    body: (name) =>
      `${name} is signed out everywhere and cannot sign in to any company until the login is reactivated. Their records and roles stay.`,
    confirm: 'Deactivate',
    done: (name) => `${name} can no longer sign in.`,
  },
  reactivate: {
    title: 'Reactivate this login?',
    body: (name) => `${name} can sign in again, with the roles they still hold.`,
    confirm: 'Reactivate',
    done: (name) => `${name} can sign in again.`,
  },
  mfa: {
    title: 'Turn off two-step sign-in?',
    body: (name) =>
      `For when ${name} lost their authenticator and recovery codes. They sign in with their password alone until they set it up again.`,
    confirm: 'Turn off two-step sign-in',
    done: (name) => `Two-step sign-in is off for ${name}.`,
  },
  delete: {
    title: 'Delete this login?',
    body: (name) =>
      `${name} loses every role and can no longer sign in. Their sales, documents and employee records stay. This cannot be undone.`,
    confirm: 'Delete login',
    done: (name) => `${name}'s login is deleted.`,
  },
};

/**
 * The account actions on a member's page: deactivate or reactivate the login,
 * turn off a lost authenticator, and delete the login. The server still
 * refuses anyone of equal or higher rank.
 */
export function PersonAccountActions({
  userId,
  name,
  status,
  rights,
  onChanged,
}: {
  readonly userId: string;
  readonly name: string;
  readonly status: string;
  readonly rights: Rights;
  readonly onChanged: () => void;
}) {
  const toast = useToast();
  const navigate = useNavigate();
  const [pending, setPending] = useState<Pending | null>(null);
  const [busy, setBusy] = useState(false);
  const active = (status || 'active').toLowerCase() === 'active';

  const run = async () => {
    if (!pending) return;
    setBusy(true);
    try {
      if (pending === 'deactivate' || pending === 'reactivate') {
        await callErpFunction('updateUser', {
          user_id: userId,
          status: pending === 'deactivate' ? 'suspended' : 'active',
        });
      } else if (pending === 'mfa') {
        await callErpFunction('resetUserMFA', { user_id: userId });
      } else {
        await callErpFunction('deleteUser', { user_id: userId });
      }
      toast.push(COPY[pending].done(name), 'success');
      invalidateErpResources('access:');
      setPending(null);
      if (pending === 'delete') {
        void navigate(erpModulePath('access', 'people'));
        return;
      }
      onChanged();
    } catch (err) {
      toast.push(errorText(err, 'That did not go through.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const copy = pending ? COPY[pending] : null;
  return (
    <>
      {rights.canChangeStatus &&
        (active ? (
          <Btn
            variant="quiet"
            size="sm"
            icon={<UserXIcon className="size-3.5" />}
            onClick={() => setPending('deactivate')}
          >
            Deactivate
          </Btn>
        ) : (
          <Btn
            variant="quiet"
            size="sm"
            icon={<UserCheckIcon className="size-3.5" />}
            onClick={() => setPending('reactivate')}
          >
            Reactivate
          </Btn>
        ))}
      {rights.canResetMfa && (
        <Btn
          variant="quiet"
          size="sm"
          icon={<ShieldOffIcon className="size-3.5" />}
          onClick={() => setPending('mfa')}
        >
          Turn off two-step sign-in
        </Btn>
      )}
      {rights.canDelete && (
        <Btn
          variant="quiet"
          size="sm"
          icon={<Trash2Icon className="size-3.5" />}
          onClick={() => setPending('delete')}
        >
          Delete login
        </Btn>
      )}
      <ConfirmDialog
        open={copy !== null && pending !== 'delete'}
        title={copy?.title ?? ''}
        body={copy?.body(name) ?? ''}
        confirmLabel={copy?.confirm ?? ''}
        tone={pending === 'reactivate' ? 'primary' : 'danger'}
        busy={busy}
        onConfirm={() => void run()}
        onClose={() => setPending(null)}
      />
      <TextConfirmDialog
        open={pending === 'delete'}
        title={COPY.delete.title}
        description={COPY.delete.body(name)}
        confirmString={name}
        confirmLabel={COPY.delete.confirm}
        loading={busy}
        onConfirm={() => void run()}
        onClose={() => setPending(null)}
      />
    </>
  );
}
