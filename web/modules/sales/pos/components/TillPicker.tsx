import { useState } from 'react';
import { Plus, Wallet } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useOpenTills } from '../lib/usePos';
import { PickList } from './PickList';
import { OpenTillSheet, tillLabel } from './TillSheets';

/** Picks the open till a sale is rung on, or opens one (on the paired terminal's own register). */
export function TillPicker({
  onPick,
  terminalRegisterId,
}: {
  readonly onPick: (session: ErpRecord) => void;
  readonly terminalRegisterId?: string | undefined;
}) {
  const can = useErpCan();
  const tills = useOpenTills();
  const [opening, setOpening] = useState(false);
  const rows = tills.data?.items ?? [];
  const mayOpen = can('cashier_sessions:create');
  const openButton = (size: 'xs' | 'sm') =>
    mayOpen && (
      <Btn
        size={size}
        variant="primary"
        icon={<Plus className="size-3" />}
        onClick={() => setOpening(true)}
      >
        Open a till
      </Btn>
    );
  return (
    <>
      <PickList
        id="choose-till"
        title="Choose a till"
        what="the open tills"
        options={rows.map((session) => ({
          id: String(session.id ?? ''),
          label: tillLabel(session),
        }))}
        loading={tills.loading}
        error={tills.error}
        onRetry={tills.reload}
        onPick={(id) => {
          const session = rows.find((row) => String(row.id ?? '') === id);
          if (session) onPick(session);
        }}
        actions={rows.length > 0 || tills.error !== null ? openButton('xs') : null}
        empty={{
          icon: <Wallet />,
          title: 'No till is open',
          hint: 'A sale is rung on an open cashier session. Open a till on a register to start.',
          action: openButton('sm'),
        }}
      />
      {opening && (
        <OpenTillSheet
          onClose={() => setOpening(false)}
          onOpened={onPick}
          terminalRegisterId={terminalRegisterId}
        />
      )}
    </>
  );
}
