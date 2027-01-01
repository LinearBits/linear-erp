import { useState } from 'react';
import { TrendingUpIcon } from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { RECORD_AUTOMATION_KEY } from '@erp/hooks/automationSync';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { fetchRuleIndex } from '@erp/components/automationIndex';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { ConfirmDialog } from '@erp/components/Sheet';

const LOYALTY = ['loyalty'] as const;
const TIER_RULE = 'memberships.tier_policy';

/** Whether a tier rule the company wrote is live; false for somebody who may not see rules. */
function useOwnTierRule(): boolean {
  const { rules } = useAutomationAccess();
  const { data } = useErpResource(rules ? `${RECORD_AUTOMATION_KEY}logic:Member` : null, (signal) =>
    fetchRuleIndex(signal, 'Member'),
  );
  return (
    data?.some((rule) => rule.key === TIER_RULE && rule.source !== 'platform' && rule.published) ??
    false
  );
}

interface Moved {
  readonly checked: number;
  readonly moved: readonly { readonly down?: boolean }[];
}

/**
 * Checks every active member against the points they already have, or against the
 * company's own tier rule. Shown while such a rule is live, and while the Loyalty
 * app is on and a tier asks for points; from then on a member moves as they earn
 * points and buy.
 */
export function MoveMembersUpButton({ tiersAskPoints }: { readonly tiersAskPoints: boolean }) {
  const can = useErpCan();
  const toast = useToast();
  const enabledModules = useErpBootstrap().data?.enabledModules;
  const ownRule = useOwnTierRule();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const byPoints = tiersAskPoints && areBackendCodesEnabled(LOYALTY, enabledModules);
  if (!can('members:edit') || (!ownRule && !byPoints)) return null;

  const run = async () => {
    if (busy) return;
    setBusy(true);
    try {
      const { checked, moved } = await callErpFunction<Moved>('moveMembersUp', {});
      setOpen(false);
      invalidateErpResources('entity:Member:');
      const down = moved.filter((member) => member.down).length;
      const nobody = ownRule
        ? 'Everybody is on the tier your rule gives them.'
        : 'Nobody has the points for a higher tier.';
      toast.push(
        moved.length > 0
          ? `Moved ${[
              ...(moved.length > down ? [`${countOf(moved.length - down, 'member')} up`] : []),
              ...(down > 0 ? [`${countOf(down, 'member')} down`] : []),
            ].join(' and ')}`
          : `Checked ${countOf(checked, 'active member')}. ${nobody}`,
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
      <span className="inline-flex flex-wrap items-center gap-2">
        <Btn
          variant="quiet"
          icon={<TrendingUpIcon aria-hidden="true" className="size-3.5" />}
          onClick={() => setOpen(true)}
        >
          {ownRule ? 'Move members' : 'Move members up'}
        </Btn>
        {ownRule && (
          <LogicFlowInlineLink
            target={{ kind: 'rule', id: TIER_RULE, title: 'Membership tier policy' }}
          >
            View tier rule
          </LogicFlowInlineLink>
        )}
      </span>
      <ConfirmDialog
        open={open}
        title={ownRule ? 'Move members by your tier rule?' : 'Move members up by their points?'}
        body={
          ownRule
            ? 'Every active member moves to the tier your rule gives them, up or down, and gets its discount. A tier somebody paid for stays until that period ends. Nothing is charged.'
            : 'Every active member whose points reach a higher tier moves to it now and gets its discount. Nothing is charged.'
        }
        confirmLabel={ownRule ? 'Move members' : 'Move members up'}
        cancelLabel="Not now"
        tone="primary"
        busy={busy}
        onConfirm={() => void run()}
        onClose={() => setOpen(false)}
      />
    </>
  );
}
