import { useState, type ReactNode } from 'react';
import { PlusIcon, ShoppingCartIcon, WalletIcon } from 'lucide-react';
import { Btn, EmptyState, Notice } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack } from '@erp/components/PageKit';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useOpenTills, useRegisters } from '../lib/usePos';
import { PickList } from './PickList';
import { OpenTillSheet, tillLabel } from './TillSheets';

/** Picks the open till a sale is rung on, or opens one (on the paired terminal's own register). */
function TillPicker({
  onPick,
  gone,
  terminalRegisterId,
}: {
  readonly onPick: (session: ErpRecord) => void;
  readonly gone: boolean;
  readonly terminalRegisterId?: string | undefined;
}) {
  const can = useErpCan();
  const tills = useOpenTills();
  const registers = useRegisters();
  const [opening, setOpening] = useState(false);
  const rows = tills.data?.items ?? [];
  const mayOpen = can('cashier_sessions:create');
  // A cashier sees only their own till, so a colleague's looks like none at all.
  const colleaguesTill =
    terminalRegisterId !== undefined &&
    tills.data !== undefined &&
    rows.length === 0 &&
    registers.data?.items.find((r) => r.id === terminalRegisterId)?.['status'] === 'open';
  const checkAgain = () => {
    registers.reload();
    tills.reload();
  };
  const openButton = (size: 'xs' | 'sm') =>
    mayOpen && (
      <Btn
        size={size}
        variant="primary"
        icon={<PlusIcon className="size-3" />}
        onClick={() => setOpening(true)}
      >
        Open a till
      </Btn>
    );
  return (
    <>
      {gone && !colleaguesTill && (
        <Notice
          badge="Closed"
          badgeTone="warning"
          title="That till is no longer open"
          description="Choose another open till, or open one."
        />
      )}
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
        empty={
          colleaguesTill
            ? {
                icon: <WalletIcon />,
                title: 'A colleague’s till is still open here',
                hint: 'They close it on this register, or a supervisor or manager signs in and closes it for them. Then you open yours.',
                action: (
                  <Btn size="sm" onClick={checkAgain}>
                    Check again
                  </Btn>
                ),
              }
            : {
                icon: <WalletIcon />,
                title: 'No till is open',
                hint: 'A sale is rung on an open cashier session. Open a till on a register to start.',
                action: openButton('sm'),
              }
        }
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

export interface ColleagueTill {
  readonly session: ErpRecord;
  readonly onReport: () => void;
  /** Absent for somebody who may only look. */
  readonly onCloseTill: (() => void) | null;
  readonly onLeave: (() => void) | null;
}

/** A till somebody else opened: its cashier sells on it, a supervisor counts and closes it. */
function ColleaguesTill({ session, onReport, onCloseTill, onLeave }: ColleagueTill) {
  const cashier = String(session['cashier_name'] ?? '').trim() || 'A colleague';
  return (
    <EmptyState
      icon={<WalletIcon />}
      title={`This till is ${cashier}’s`}
      hint={
        onCloseTill
          ? `Only ${cashier} sells on it. To take over the register, count the drawer and close it, then open your own till.`
          : `Only ${cashier} sells on it. They, or a supervisor or manager, close it first.`
      }
      action={
        <span className="flex flex-wrap justify-center gap-2">
          {onCloseTill && (
            <Btn variant="primary" onClick={onCloseTill}>
              Count and close it
            </Btn>
          )}
          <Btn onClick={onReport}>Shift report</Btn>
          {onLeave && <Btn onClick={onLeave}>Choose another till</Btn>}
        </span>
      }
    />
  );
}

/** Sell before a till is chosen. On a paired terminal there is no app around it to frame. */
export function TillStart({
  colleague = null,
  gone,
  paired,
  terminalRegisterId,
  onPick,
  children,
}: {
  readonly colleague?: ColleagueTill | null;
  /** The till in the address was closed since. */
  readonly gone: boolean;
  readonly paired: boolean;
  readonly terminalRegisterId?: string | undefined;
  readonly onPick: (session: ErpRecord) => void;
  readonly children: ReactNode;
}) {
  const start = (
    <>
      <ErpStack>
        {colleague ? (
          <ColleaguesTill {...colleague} />
        ) : (
          <TillPicker gone={gone} terminalRegisterId={terminalRegisterId} onPick={onPick} />
        )}
      </ErpStack>
      {children}
    </>
  );
  if (paired) return <div className="mx-auto w-full max-w-2xl flex-1 p-4 sm:p-8">{start}</div>;
  return (
    <ErpPage
      size="default"
      icon={ShoppingCartIcon}
      eyebrow="Point of sale"
      title="Sell"
      description="Ring up a sale on an open till."
    >
      {start}
    </ErpPage>
  );
}
