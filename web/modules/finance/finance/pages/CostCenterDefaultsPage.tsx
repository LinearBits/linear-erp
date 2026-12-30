import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { NetworkIcon } from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { useReviewResource } from '@erp/components/useReviewResource';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import {
  costSourceRows,
  type CostCenterDefaults,
  type CostSourceRow,
  type CostSourceType,
} from '../lib/costCenterDefaults';
import { financePath } from '../lib/links';
import { CostCenterSelect } from '../components/CostCenterSelect';
import { CELL, HEAD_CELL, PanelSkeleton } from '../components/ReportParts';
import { Notice } from '../components/Notice';
import { useCostCenters } from '../components/useCostCenters';

const DEFAULTS_KEY = 'fn:getCostCenterDefaults:all';

/**
 * The cost center each warehouse and till is booked to. A sale takes its
 * till's, else its warehouse's; stock and invoices take the warehouse's. A
 * change applies to what is posted from then on.
 */
export default function CostCenterDefaultsPage() {
  const can = useErpCan();
  const toast = useToast();
  const enabled = useErpBootstrap().data?.enabledModules;
  const directory = useCostCenters();
  const { centers, known: centersKnown, labelOf } = directory;
  const canEdit = can('costcenter:edit');
  const mayCreate = can('costcenter:create');
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const [undo, setUndo] = useState<{
    type: CostSourceType;
    row: CostSourceRow;
    chosen: string;
  } | null>(null);
  const writing = useRef(false);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState<string | null>(null);

  const defaults = useReviewResource<CostCenterDefaults>(DEFAULTS_KEY, (signal) =>
    callErpFunction('getCostCenterDefaults', {}, signal),
  );
  const readsWarehouses = areBackendCodesEnabled(['inventory'], enabled) && can('warehouse:view');
  const readsTills = areBackendCodesEnabled(['pos'], enabled) && can('register:view');
  const warehouses = useReviewResource<EntityPage>(
    readsWarehouses ? 'entity:Warehouse:cost-center-defaults' : null,
    (signal) =>
      listEntities('Warehouse', {
        sort: 'name',
        size: 500,
        fields: ['name', 'code'],
        signal,
      }),
  );
  const tills = useReviewResource<EntityPage>(
    readsTills ? 'entity:Register:cost-center-defaults' : null,
    (signal) =>
      listEntities('Register', {
        sort: 'name',
        size: 500,
        fields: ['name', 'register_number', 'location'],
        signal,
      }),
  );

  const sources = (type: CostSourceType, read: typeof warehouses) => {
    const term = query.trim().toLowerCase();
    return costSourceRows(read.data?.items ?? [], defaults.data?.defaults, type).filter((row) => {
      const assigned = Boolean(row.costCenterId);
      return (
        (!filter || (filter === 'assigned') === assigned) &&
        (!term ||
          [row.name, row.note, labelOf(row.costCenterId)].some((value) =>
            value.toLowerCase().includes(term),
          ))
      );
    });
  };
  const sourceReady = (read: typeof warehouses) =>
    Boolean(read.data && !read.loading && !read.error && !read.lastError);
  const ready = Boolean(
    defaults.data &&
    !defaults.loading &&
    !defaults.error &&
    !defaults.lastError &&
    directory.ready &&
    !busy,
  );
  const registerRows = readsTills ? sources('register', tills) : [];
  const warehouseRows = readsWarehouses ? sources('warehouse', warehouses) : [];
  const partial = [tills, warehouses].some(
    (read) => read.data && (read.data.hasMore || read.data.items.length < read.data.total),
  );
  const canExport =
    ready &&
    !partial &&
    (!readsTills || sourceReady(tills)) &&
    (!readsWarehouses || sourceReady(warehouses));
  const filtered = Boolean(query.trim() || filter);
  const book = async (
    type: CostSourceType,
    row: CostSourceRow,
    costCenterId: string,
    restoring = false,
  ) => {
    if (
      !canEdit ||
      !ready ||
      writing.current ||
      !sourceReady(type === 'register' ? tills : warehouses)
    )
      return;
    writing.current = true;
    setBusy(row.id);
    setError(null);
    try {
      await callErpFunction('setCostCenterDefault', {
        source_type: type,
        source_id: row.id,
        cost_center_id: costCenterId,
      });
      setUndo(restoring ? null : { type, row, chosen: costCenterId });
      invalidateErpResources('fn:getCostCenterDefaults:');
      toast.push(`${row.name} saved`, 'success');
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : `${row.name} was not saved. Try again.`,
      );
    } finally {
      writing.current = false;
      setBusy('');
    }
  };

  const table = (
    type: CostSourceType,
    title: string,
    read: typeof warehouses,
    empty: string,
    hint: string,
  ) => {
    const rows = type === 'register' ? registerRows : warehouseRows;
    return (
      <ErpSection title={title} description={hint} count={read.data ? rows.length : undefined}>
        {read.error && !read.data ? (
          <LoadFailed
            title={`Could not load the ${title.toLowerCase()}`}
            error={read.error}
            onRetry={read.reload}
          />
        ) : !read.data || !defaults.data ? (
          <PanelSkeleton label={`Loading the ${title.toLowerCase()}`} lines={3} />
        ) : rows.length === 0 ? (
          <p className={cn(chromeText.sm, 'm-0 px-3 py-4 text-ink3')}>
            {filtered ? 'No matching sources.' : empty}
          </p>
        ) : (
          <table aria-label={title} className="w-full">
            <thead>
              <tr className={cn(chromeText.xs, 'border-b border-edge text-start text-ink3')}>
                <th scope="col" className={HEAD_CELL}>
                  Name
                </th>
                <th scope="col" className={cn(HEAD_CELL, 'w-1/2')}>
                  Booked to
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr
                  key={row.id}
                  className={cn(chromeText.sm, 'border-b border-edge last:border-0')}
                >
                  <th scope="row" className={cn(CELL, 'text-start font-medium text-ink')}>
                    {row.name}
                    {row.note && (
                      <span className={cn(chromeText.xs, 'block font-normal text-ink3')}>
                        {row.note}
                      </span>
                    )}
                  </th>
                  <td className={CELL}>
                    <CostCenterSelect
                      aria-label={`Cost center of ${row.name}`}
                      centers={centers}
                      value={row.costCenterId}
                      emptyLabel="Unassigned"
                      disabled={!canEdit || !ready || !sourceReady(read)}
                      onChange={(id) => void book(type, row, id)}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </ErpSection>
    );
  };

  return (
    <ErpPage
      icon={NetworkIcon}
      eyebrow="Finance"
      title="Where sales and stock are booked"
      description="Choose the branch, department or project each warehouse and till belongs to. It applies to what is posted from now on."
      actions={
        <>
          <ReportCsvButton
            title="Cost center defaults"
            header={['Source', 'Name', 'Location or code', 'Cost center']}
            disabled={!canExport || (!registerRows.length && !warehouseRows.length)}
            rows={() => [
              ...registerRows.map((row) => ['Till', row.name, row.note, labelOf(row.costCenterId)]),
              ...warehouseRows.map((row) => [
                'Warehouse',
                row.name,
                row.note,
                labelOf(row.costCenterId),
              ]),
            ]}
          />
          <RefreshButton
            updatedAt={[
              defaults.updatedAt,
              ...(readsTills ? [tills.updatedAt] : []),
              ...(readsWarehouses ? [warehouses.updatedAt] : []),
            ]}
            loading={defaults.loading || tills.loading || warehouses.loading}
            onClick={() => {
              defaults.reload();
              directory.reload();
              if (readsTills) tills.reload();
              if (readsWarehouses) warehouses.reload();
            }}
          />
          <ButtonLink size="sm" variant="quiet" to={financePath('cost-centers')}>
            Cost centers
          </ButtonLink>
        </>
      }
    >
      <ErpStack>
        {error && <ErpFormError>{error}</ErpFormError>}
        {(directory.error ||
          defaults.lastError ||
          (defaults.data && defaults.error) ||
          tills.lastError ||
          warehouses.lastError) && (
          <Notice tone="warn">
            Some assignments could not be refreshed. Retry before editing the affected sources.
          </Notice>
        )}
        {partial && (
          <Notice tone="warn">
            Only part of the source list is available. Refresh or open the full register or
            warehouse list.
          </Notice>
        )}
        {undo &&
          ready &&
          canEdit &&
          (defaults.data?.defaults?.find(
            (d) => d.source_id === undo.row.id && d.source_type === undo.type,
          )?.cost_center_id ?? '') === undo.chosen && (
            <Notice>
              {undo.row.name} saved.
              <Btn
                size="sm"
                variant="quiet"
                disabled={!sourceReady(undo.type === 'register' ? tills : warehouses)}
                onClick={() => void book(undo.type, undo.row, undo.row.costCenterId, true)}
              >
                Undo assignment
              </Btn>
            </Notice>
          )}
        {defaults.error && !defaults.data ? (
          <LoadFailed
            title="Could not load where sales and stock are booked"
            error={defaults.error}
            onRetry={defaults.reload}
          />
        ) : centersKnown && centers.length === 0 && defaults.data?.defaults?.length === 0 ? (
          <FirstVisitOrArchived
            entity="CostCenter"
            scope="cost-center-defaults"
            plural="cost centers"
            icon={NetworkIcon}
            listPath={financePath('cost-centers')}
            action={
              mayCreate && (
                <NewButton
                  noun="cost center"
                  to={financePath('cost-centers', { new: '1' })}
                  shortcut={false}
                />
              )
            }
          >
            <EmptyStatePresentational
              icon={NetworkIcon}
              title={mayCreate ? 'Add your first cost center' : 'No cost centers yet'}
              description={
                mayCreate
                  ? 'Add one for each branch, department or project, then choose here which warehouses and tills belong to it.'
                  : 'Once a cost center is added, choose here which warehouses and tills belong to it.'
              }
            >
              {mayCreate && (
                <NewButton
                  noun="cost center"
                  to={financePath('cost-centers', { new: '1' })}
                  shortcut={false}
                />
              )}
            </EmptyStatePresentational>
          </FirstVisitOrArchived>
        ) : (
          <>
            {(readsTills || readsWarehouses) && (
              <ErpToolbar
                label="Assignment filters"
                start={
                  <>
                    <SearchField
                      label="Find assignments"
                      placeholder="Till, warehouse or cost center"
                      value={query}
                      onChange={setQuery}
                    />
                    <select
                      aria-label="Assignment status"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={filter}
                      onChange={(e) => setFilter(e.target.value)}
                    >
                      <option value="">All sources</option>
                      <option value="assigned">Assigned</option>
                      <option value="unassigned">Unassigned</option>
                    </select>
                    {filtered && (
                      <Btn
                        variant="quiet"
                        onClick={() => {
                          setQuery('');
                          setFilter('');
                        }}
                      >
                        Clear filters
                      </Btn>
                    )}
                  </>
                }
              />
            )}
            {readsTills &&
              table(
                'register',
                'Tills',
                tills,
                'No tills yet.',
                'Sales, returns and cash of a till. A till left unassigned takes its warehouse’s.',
              )}
            {readsWarehouses &&
              table(
                'warehouse',
                'Warehouses',
                warehouses,
                'No warehouses yet.',
                'Stock counts, goods received, and invoices shipped from a warehouse.',
              )}
            <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
              Pay and expenses follow the employee’s department: give each{' '}
              <Link
                to={erpModulePath('hr', 'departments')}
                className={cn(
                  focusRing,
                  'rounded font-medium text-[var(--eh-ink)] hover:underline',
                )}
              >
                department
              </Link>{' '}
              its cost center code. Projects are chosen by hand on bills, expenses and journals.
            </p>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
