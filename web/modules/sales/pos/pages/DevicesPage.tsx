import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ExternalLinkIcon,
  Link2Icon,
  MonitorSmartphoneIcon,
  QrCodeIcon,
  UnlinkIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { matchTerms } from '@erp/kit/termSearch';
import { humanize, type ErpEntityField } from '@erp/kit/entity';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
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
  const devices = useReviewResource('pos:devices', listDevices);
  const rows = useMemo(() => devices.data ?? [], [devices.data]);
  const registerRefs = useMemo(() => rows.map((d) => ({ register_id: d.register_id })), [rows]);
  const registerNames = useRefLabels(REGISTER_REF, registerRefs);
  const [pairing, setPairing] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [register, setRegister] = useState('');
  const submitting = useRef(false);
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
  const matches = matchTerms(search);
  const registers = [...new Set(rows.map((d) => d.register_id).filter(Boolean))];
  const filteredRows = rows.filter((d) => {
    if (register && d.register_id !== register) return false;
    if (!matches(d.label ?? '', d.device_id, registerNames.get(d.register_id) ?? '')) return false;
    if (fleetFilter === 'recent') {
      return Boolean(d.last_seen_at && nowMs - d.last_seen_at <= 5 * 60_000);
    }
    if (fleetFilter === 'stale') {
      return !d.last_seen_at || nowMs - d.last_seen_at > 60 * 60_000;
    }
    return true;
  });
  const mayManage = can('pos:manage');
  const readError = devices.lastError ?? devices.error;
  const ready = mayManage && !devices.loading && !readError;
  const canUnpair =
    ready && Boolean(unpairing) && rows.some((d) => d.device_id === unpairing?.device_id);
  useEffect(() => {
    if (unpairing && !canUnpair) setUnpairing(null);
    if (!mayManage) setPairing(null);
  }, [unpairing, canUnpair, mayManage]);
  const listRef = useRef<HTMLDivElement>(null);
  useFocusRescue(listRef, { control: 'button[data-variant="danger"]' });
  const [scannerTest, setScannerTest] = useState(false);
  const pairKey = mayManage && !scannerTest;
  usePageKeys({ n: { run: () => setPairing(''), label: 'Pair a terminal' } }, pairKey);

  const unpair = async () => {
    if (!unpairing || !canUnpair || submitting.current) return;
    submitting.current = true;
    setBusy(true);
    try {
      await unpairDevice(unpairing.device_id);
      toast.push('Terminal unpaired', 'success');
      setUnpairing(null);
      devices.reload();
    } catch (err) {
      toast.push(errorText(err, 'The terminal was not unpaired.'), 'error');
    } finally {
      submitting.current = false;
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
              <span className="inline-flex flex-wrap gap-1">
                {d.register_id && (
                  <Btn
                    size="xs"
                    variant="quiet"
                    data-print="hide"
                    disabled={!ready || busy}
                    onClick={() => setPairing(d.register_id)}
                  >
                    Pair another
                  </Btn>
                )}
                <Btn
                  size="xs"
                  variant="danger"
                  disabled={!ready || busy}
                  icon={<UnlinkIcon className="size-3" />}
                  data-print="hide"
                  onClick={() => setUnpairing(d)}
                >
                  Unpair
                </Btn>
              </span>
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
              onClick={() => setPairing('')}
            >
              Pair a terminal
            </Btn>
          )}
        </>
      }
    >
      <ErpStack tight>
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
          <ErpToolbar
            label="Find terminals"
            start={
              <>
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
                <SearchField
                  label="Search terminals"
                  placeholder="Name, register or device ID"
                  value={search}
                  onChange={setSearch}
                />
                <select
                  aria-label="Terminal register"
                  className={cn(INPUT_CLS, 'erp-select max-w-full')}
                  value={register}
                  onChange={(event) => setRegister(event.target.value)}
                >
                  <option value="">All registers</option>
                  {registers.map((id) => (
                    <option key={id} value={id}>
                      {registerNames.get(id) ?? id}
                    </option>
                  ))}
                </select>
              </>
            }
          />
        )}
        {readError && (
          <LoadFailed
            title="Could not load the paired terminals."
            error={readError}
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
              failed={Boolean(readError)}
              empty={
                rows.length > 0
                  ? noMatchesEmpty({
                      onClear: () => {
                        setSearch('');
                        setRegister('');
                        setFleetFilter('all');
                      },
                      title:
                        search.trim() || register
                          ? 'No matching terminals'
                          : fleetFilter === 'recent'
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
                                onClick={() => setPairing('')}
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
      {pairing !== null && mayManage && (
        <PairSheet
          initialRegisterId={pairing}
          onClose={() => setPairing(null)}
          onPaired={devices.reload}
        />
      )}
      <ConfirmDialog
        open={Boolean(canUnpair)}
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
