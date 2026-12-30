import { useMemo, useRef, useState } from 'react';
import {
  ExternalLinkIcon,
  Link2Icon,
  MonitorSmartphoneIcon,
  QrCodeIcon,
  UnlinkIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { humanize, type ErpEntityField } from '@erp/kit/entity';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { StudioFilterPills, StudioStatBar } from '@erp/components/StudioStatBar';
import { Timestamp } from '@erp/components/Timestamp';
import { usePageKeys } from '@erp/components/pageKeys';
import { HardwarePrinterPanel } from '../components/HardwarePrinterPanel';
import { PairSheet } from '../components/PairSheet';
import { PosSecurityPanel } from '../components/PosSecurityPanel';
import { TerminalAccessSheet } from '../components/TerminalAccessSheet';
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
  const rows = useMemo(() => devices.data ?? [], [devices.data]);
  const registerRefs = useMemo(() => rows.map((d) => ({ register_id: d.register_id })), [rows]);
  const registerNames = useRefLabels(REGISTER_REF, registerRefs);
  const [pairing, setPairing] = useState(false);
  const [showAccess, setShowAccess] = useState(false);
  const [unpairing, setUnpairing] = useState<PairedDevice | null>(null);
  const [fleetFilter, setFleetFilter] = useState<'all' | 'recent' | 'stale'>('all');
  const [busy, setBusy] = useState(false);
  const nowMs = Date.now();
  const recentCount = rows.filter(
    (d) => d.last_seen_at && nowMs - d.last_seen_at <= 5 * 60_000,
  ).length;
  const staleCount = rows.filter(
    (d) => !d.last_seen_at || nowMs - d.last_seen_at > 60 * 60_000,
  ).length;
  const activeCount = rows.filter((d) => d.status === 'active').length;
  const filteredRows = useMemo(() => {
    if (fleetFilter === 'recent') {
      return rows.filter((d) => d.last_seen_at && nowMs - d.last_seen_at <= 5 * 60_000);
    }
    if (fleetFilter === 'stale') {
      return rows.filter((d) => !d.last_seen_at || nowMs - d.last_seen_at > 60 * 60_000);
    }
    return rows;
  }, [fleetFilter, nowMs, rows]);
  const mayManage = can('pos:manage');
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef, { control: 'button[data-variant="danger"]' });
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
      render: (d) => registerNames.get(d.register_id) ?? '—',
    },
    {
      key: 'label',
      header: 'Terminal',
      render: (d) => (
        <span className="inline-flex items-center gap-1">
          <span>{d.label || 'Unnamed terminal'}</span>
          <CopyButton value={d.device_id} label="Copy device ID" revealOnHover />
        </span>
      ),
    },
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
                icon={<UnlinkIcon className="size-3" />}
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
      size="default"
      icon={MonitorSmartphoneIcon}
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
          <ButtonLink
            to={erpModulePath('pos', 'staff')}
            variant="quiet"
            icon={<UsersIcon className="size-3.5" />}
          >
            Till staff
          </ButtonLink>
          <a
            href={ERP_PATHS.posTerminal}
            target="_blank"
            rel="noopener noreferrer"
            className={cn(
              chromeText.xs,
              'inline-flex items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-1.5 font-medium text-ink hover:bg-panel2',
            )}
          >
            <ExternalLinkIcon className="size-3.5" aria-hidden="true" />
            Open POS terminal
          </a>
          <Btn
            variant="quiet"
            icon={<QrCodeIcon className="size-3.5" />}
            onClick={() => setShowAccess(true)}
          >
            Terminal QR
          </Btn>
          {mayManage && (
            <Btn
              variant="primary"
              icon={<Link2Icon className="size-3.5" />}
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
        {showAccess && <TerminalAccessSheet onClose={() => setShowAccess(false)} />}
        {devices.data && (
          <StudioStatBar
            label="Paired terminal health"
            items={[
              {
                id: 'all',
                label: 'Paired',
                value: rows.length,
                active: fleetFilter === 'all',
                onClick: () => setFleetFilter('all'),
              },
              {
                id: 'active',
                label: 'Active',
                value: activeCount,
                tone: activeCount > 0 ? 'good' : 'neutral',
              },
              {
                id: 'recent',
                label: 'Seen < 5m',
                value: recentCount,
                tone: recentCount > 0 ? 'accent' : 'neutral',
                active: fleetFilter === 'recent',
                onClick: () => setFleetFilter('recent'),
              },
              {
                id: 'stale',
                label: 'Idle > 1h',
                value: staleCount,
                tone: staleCount > 0 ? 'warn' : 'neutral',
                active: fleetFilter === 'stale',
                onClick: () => setFleetFilter('stale'),
              },
            ]}
          />
        )}
        {rows.length > 0 && (
          <StudioFilterPills
            label="Filter terminals"
            value={fleetFilter}
            onChange={setFleetFilter}
            options={[
              { value: 'all', label: 'All', count: rows.length },
              { value: 'recent', label: 'Seen recently', count: recentCount, tone: 'good' },
              { value: 'stale', label: 'Idle / offline', count: staleCount, tone: 'warn' },
            ]}
          />
        )}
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
            icon={MonitorSmartphoneIcon}
            count={devices.data ? filteredRows.length : undefined}
            landmark
          >
            <DataTable
              label="Paired terminals"
              columns={columns}
              rows={filteredRows}
              rowKey={(d) => d.device_id}
              loading={devices.loading}
              failed={devices.error !== null}
              empty={
                rows.length > 0
                  ? noMatchesEmpty({
                      onClear: () => setFleetFilter('all'),
                      title:
                        fleetFilter === 'recent'
                          ? 'No terminal was seen recently'
                          : 'No terminal is idle or offline',
                      hint: 'Clear the filter to see every paired terminal.',
                      clearLabel: 'Clear filter',
                    })
                  : {
                      icon: <MonitorSmartphoneIcon />,
                      title: 'No terminal is paired',
                      hint: 'Pair a terminal to a register with a one-time code.',
                      ...(mayManage
                        ? {
                            action: (
                              <Btn
                                size="xs"
                                variant="primary"
                                icon={<Link2Icon className="size-3" />}
                                onClick={() => setPairing(true)}
                              >
                                Pair a terminal
                              </Btn>
                            ),
                          }
                        : {}),
                    }
              }
            />
          </ErpSection>
        </div>
        <PosSecurityPanel canManage={mayManage} />
        <HardwarePrinterPanel onScannerTest={setScannerTest} />
      </ErpStack>
      {pairing && <PairSheet onClose={() => setPairing(false)} onPaired={devices.reload} />}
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
