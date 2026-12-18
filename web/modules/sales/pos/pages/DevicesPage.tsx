import { useMemo, useRef, useState } from 'react';
import { ExternalLink, Link2, MonitorSmartphone, Unlink, UserPlus, UserRound } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { humanize, pickRecordLabel, type ErpEntityField } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { usePageKeys } from '@erp/components/pageKeys';
import { AddPosStaffSheet } from '../components/AddPosStaffSheet';
import { HardwarePrinterPanel } from '../components/HardwarePrinterPanel';
import { PairSheet } from '../components/PairSheet';
import { fetchPosUsers } from '../lib/posRegisterApi';
import { listDevices, unpairDevice, type PairedDevice } from '../lib/posApi';
import { errorText } from '../lib/errors';

const REGISTER_REF: readonly ErpEntityField[] = [
  { key: 'register_id', label: 'Register', type: 'ref', refEntity: 'Register' },
];

/** The device list reports `bound_at` and `last_seen_at` in Unix milliseconds. */
function When({
  ms,
  show,
}: {
  readonly ms: number | undefined;
  readonly show: 'datetime' | 'relative';
}) {
  return ms ? <Timestamp value={ms} show={show} /> : <>—</>;
}

/** Device pairing: the terminals bound to registers, a pairing code for a new one, and unpairing. */
export default function DevicesPage() {
  const can = useErpCan();
  const toast = useToast();
  const devices = useErpResource('pos:devices', listDevices);
  const posUsers = useErpResource('pos:users', fetchPosUsers);
  const rows = useMemo(() => devices.data ?? [], [devices.data]);
  const registerRefs = useMemo(() => rows.map((d) => ({ register_id: d.register_id })), [rows]);
  const registerNames = useRefLabels(REGISTER_REF, registerRefs);
  const operators = posUsers.data ?? [];
  const [pairing, setPairing] = useState(false);
  const [addingStaff, setAddingStaff] = useState(false);
  const [unpairing, setUnpairing] = useState<PairedDevice | null>(null);
  const [busy, setBusy] = useState(false);
  const mayManage = can('pos:manage');
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef);
  const [scannerTest, setScannerTest] = useState(false);
  const pairKey = mayManage && !scannerTest;
  usePageKeys({ n: { run: () => setPairing(true), label: 'Pair a terminal' } }, pairKey);

  const unpair = async () => {
    if (!unpairing) return;
    setBusy(true);
    try {
      await unpairDevice(unpairing.device_id);
      toast.push('Terminal unpaired', 'success');
      setUnpairing(null);
      devices.reload();
    } catch (err) {
      toast.push(errorText(err, 'The terminal was not unpaired.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const columns: DataTableColumn<PairedDevice>[] = [
    {
      key: 'register_id',
      header: 'Register',
      render: (d) => registerNames.get(d.register_id) ?? d.register_id.slice(0, 8),
    },
    { key: 'label', header: 'Terminal', render: (d) => d.label || '—' },
    {
      key: 'status',
      header: 'Status',
      render: (d) => (
        <Chip tone={d.status === 'active' ? 'good' : 'default'} icon={null}>
          {humanize(d.status || 'unknown')}
        </Chip>
      ),
    },
    {
      key: 'bound_at',
      header: 'Paired',
      render: (d) => <When ms={d.bound_at} show="datetime" />,
    },
    {
      key: 'last_seen_at',
      header: 'Last seen',
      render: (d) => <When ms={d.last_seen_at} show="relative" />,
    },
    ...(mayManage
      ? [
          {
            key: '__actions',
            header: 'Actions',
            align: 'right' as const,
            render: (d: PairedDevice) => (
              <Btn
                size="xs"
                variant="danger"
                icon={<Unlink className="size-3" />}
                data-print="hide"
                onClick={() => setUnpairing(d)}
              >
                Unpair
              </Btn>
            ),
          },
        ]
      : []),
  ];

  return (
    <ErpPage
      icon={MonitorSmartphone}
      eyebrow="Point of sale"
      title="Device pairing"
      description="Terminals paired to a register. Cashiers sign in on a paired terminal with their PIN."
      actions={
        <>
          <RefreshButton
            loading={devices.loading}
            onClick={devices.reload}
            updatedAt={devices.updatedAt}
          />
          <a
            href="/erp/pos/terminal"
            target="_blank"
            rel="noopener noreferrer"
            className={cn(
              chromeText.xs,
              'inline-flex items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-1.5 font-medium text-ink hover:bg-panel2',
            )}
          >
            <ExternalLink className="size-3.5" aria-hidden="true" />
            Open POS terminal
          </a>
          {mayManage && (
            <Btn
              variant="primary"
              icon={<Link2 className="size-3.5" />}
              aria-keyshortcuts={pairKey ? 'n' : undefined}
              onClick={() => setPairing(true)}
            >
              Pair a terminal
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        {devices.error && (
          <LoadFailed
            title="Could not load the paired terminals."
            error={devices.error}
            onRetry={devices.reload}
          />
        )}
        <div ref={listRef}>
          <ErpSection
            id="paired-terminals"
            title="Paired terminals"
            icon={MonitorSmartphone}
            count={devices.data ? rows.length : undefined}
            landmark
          >
            <DataTable
              label="Paired terminals"
              columns={columns}
              rows={rows}
              rowKey={(d) => d.device_id}
              loading={devices.loading}
              failed={devices.error !== null}
              empty={{
                icon: <MonitorSmartphone />,
                title: 'No terminal is paired',
                hint: 'Pair a terminal to a register with a one-time code.',
                ...(mayManage
                  ? {
                      action: (
                        <Btn
                          size="xs"
                          variant="primary"
                          icon={<Link2 className="size-3" />}
                          onClick={() => setPairing(true)}
                        >
                          Pair a terminal
                        </Btn>
                      ),
                    }
                  : {}),
              }}
            />
          </ErpSection>
        </div>
        <HardwarePrinterPanel onScannerTest={setScannerTest} />
        <ErpSection
          id="pos-cashiers-operators"
          title="POS cashiers & operators"
          description="Eligible to sign in on a paired terminal; a PIN lets them sign in at the till."
          icon={UserRound}
          count={posUsers.data ? operators.length : undefined}
          actions={
            mayManage ? (
              <Btn
                size="xs"
                variant="primary"
                icon={<UserPlus className="size-3" />}
                onClick={() => setAddingStaff(true)}
              >
                Add POS staff
              </Btn>
            ) : undefined
          }
          padded
        >
          {posUsers.error && !posUsers.data ? (
            <LoadFailed
              bare
              title="Could not load the POS operators."
              error={posUsers.error}
              onRetry={posUsers.reload}
            />
          ) : posUsers.loading && operators.length === 0 ? (
            <ErpGrid min="15rem" aria-busy="true">
              {[0, 1, 2].map((i) => (
                <Skeleton
                  key={i}
                  className="h-12 w-full"
                  {...(i === 0 ? { ariaLabel: 'Loading POS operators' } : {})}
                />
              ))}
            </ErpGrid>
          ) : operators.length === 0 ? (
            <EmptyState
              className="py-4"
              icon={<UserRound />}
              title="No POS cashiers with PIN access found for this company."
              hint="Give a cashier POS access and a PIN in People to let them sign in at a terminal."
            />
          ) : (
            <ErpGrid as="ul" min="15rem" label="POS operators">
              {operators.map((u, idx) => (
                <li
                  key={String(u.id ?? idx)}
                  className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2"
                >
                  <div className="min-w-0">
                    <p className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                      {pickRecordLabel(u)}
                    </p>
                    <p className={cn(chromeText.xs, 'truncate text-ink3')}>
                      {String(u['role'] ?? u['email'] ?? 'Cashier')}
                    </p>
                  </div>
                  <Chip tone={u['has_pin'] === true ? 'good' : 'default'} icon={null}>
                    {u['has_pin'] === true ? 'PIN set' : 'Active'}
                  </Chip>
                </li>
              ))}
            </ErpGrid>
          )}
        </ErpSection>
      </ErpStack>
      {pairing && <PairSheet onClose={() => setPairing(false)} onPaired={devices.reload} />}
      {addingStaff && (
        <AddPosStaffSheet onClose={() => setAddingStaff(false)} onCreated={posUsers.reload} />
      )}
      <ConfirmDialog
        open={unpairing !== null}
        title="Unpair this terminal?"
        body="It signs out at once and needs a new pairing code before it can take sales again."
        confirmLabel="Unpair"
        busy={busy}
        onConfirm={() => void unpair()}
        onClose={() => setUnpairing(null)}
      />
    </ErpPage>
  );
}
