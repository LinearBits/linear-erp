import { useState } from 'react';
import { TrendingUpIcon } from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { ConfirmDialog } from '@erp/components/Sheet';

const LOYALTY = ['loyalty'] as const;

/**
 * Checks every active member against the points they already have. Shown while
 * the Loyalty app is on and a tier asks for points; from then on points move a
 * member up as they are earned.
 */
export function MoveMembersUpButton({ tiersAskPoints }: { readonly tiersAskPoints: boolean }) {
  const can = useErpCan();
  const toast = useToast();
  const enabledModules = useErpBootstrap().data?.enabledModules;
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  if (!tiersAskPoints || !can('members:edit') || !areBackendCodesEnabled(LOYALTY, enabledModules)) {
    return null;
  }

  const run = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const { checked, moved } = await callErpFunction<{ checked: number; moved: unknown[] }>(
        'moveMembersUp',
        {},
      );
      setOpen(false);
      invalidateErpResources('entity:Member:');
      toast.push(
        moved.length > 0
          ? `Moved ${countOf(moved.length, 'member')} up`
          : `Checked ${countOf(checked, 'active member')}. Nobody has the points for a higher tier.`,
        moved.length > 0 ? 'success' : 'info',
      );
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'The members were not checked.',
        'error',
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Btn
        variant="quiet"
        icon={<TrendingUpIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => setOpen(true)}
      >
        Move members up
      </Btn>
      <ConfirmDialog
        open={open}
        title="Move members up by their points?"
        body="Every active member whose points reach a higher tier moves to it now and gets its discount. Nobody is moved down and nothing is charged."
        confirmLabel="Move members up"
        cancelLabel="Not now"
        tone="primary"
        busy={busy}
        onConfirm={() => void run()}
        onClose={() => setOpen(false)}
      />
    </>
  );
}
