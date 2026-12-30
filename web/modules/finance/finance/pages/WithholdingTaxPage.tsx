import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  FileCheck2Icon,
  FileQuestionIcon,
  PercentIcon,
  ReceiptTextIcon,
  SigmaIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { financePath, recordPath } from '../lib/links';
import { rangeTitle } from '../lib/periods';
import {
  missesCertificate,
  WITHHOLDING_CSV_HEADER,
  withholdingCsvRow,
  type WithholdingReport,
  type WithholdingRow,
  type WithholdingSide,
} from '../lib/withholding';
import { PeriodControls } from '../components/PeriodControls';
import { usePeriodRange } from '../components/usePeriodRange';
import { statementPayload } from '../components/useStatement';
import {
  PrintCertificateSheet,
  RecordCertificateSheet,
} from '../components/WithholdingCertificateSheets';

const SIDES: readonly { readonly value: WithholdingSide; readonly label: string }[] = [
  { value: 'supplier', label: 'Deducted from suppliers' },
  { value: 'customer', label: 'Deducted by customers' },
];

/**
 * The tax deducted at source over a period (`getWithholdingReport`): from
 * suppliers, owed to the tax authority and certified to them; or by customers,
 * recoverable once their certificate arrives.
 */
export default function WithholdingTaxPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const period = usePeriodRange('this-quarter', 'off');
  const { from, to } = period.range;
  const [side, setSide] = useQueryParam<WithholdingSide>('side', 'supplier', {
    allowed: ['supplier', 'customer'],
  });
  const [selection, setOpen] = useState<{ row: WithholdingRow; scope: string } | null>(null);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const scope = [side, from, to].join(':');
  const report = useReviewResource<WithholdingReport>(
    period.problem ? null : `fn:getWithholdingReport:${side}:${from}:${to}`,
    (signal) =>
      callErpFunction('getWithholdingReport', { side, ...statementPayload(from, to) }, signal),
  );
  const data = report.data;
  const fromSuppliers = side === 'supplier';
  const ready = Boolean(data && !report.loading && !report.error && !report.lastError);
  const canRecord = can('payment:edit');
  const open =
    ready && selection?.scope === scope && (fromSuppliers || canRecord)
      ? data?.rows.find(
          (row) =>
            row.payment_id === selection.row.payment_id &&
            !row.voided &&
            row.certificate_number === selection.row.certificate_number,
        )
      : undefined;
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || filter);
  const visible = (data?.rows ?? []).filter((row) => {
    const status = row.voided ? 'voided' : missesCertificate(row) ? 'missing' : 'issued';
    return (
      (!filter || filter === status) &&
      (!term ||
        [
          row.payment_number,
          row.party_name,
          row.party_tax_id,
          row.document_number,
          row.certificate_number,
          row.type_code,
          row.type_name,
        ].some((value) => value?.toLowerCase().includes(term)))
    );
  });
  const decimals = currencyMinorUnits(currency);
  const scale = 10 ** decimals;
  const filteredTotal =
    visible.reduce((sum, row) => sum + Math.round(row.withheld * scale), 0) / scale;

  const columns = useMemo<DataTableColumn<WithholdingRow>[]>(
    () => [
      {
        key: 'date',
        header: 'Date',
        render: (row) => (
          <span className="flex flex-col leading-tight">
            <span>{dayMediumLabel(row.date)}</span>
            <Link
              to={recordPath('finance', 'payments', row.payment_id)}
              className={cn(focusRing, chromeText.tight, 'rounded text-[var(--eh-ink)]')}
            >
              {row.payment_number}
            </Link>
          </span>
        ),
      },
      {
        key: 'party',
        header: fromSuppliers ? 'Supplier' : 'Customer',
        wrap: true,
        render: (row) => (
          <span className="flex flex-col leading-tight">
            <span className="font-medium text-ink">{row.party_name || 'No name'}</span>
            <span className={cn(chromeText.tight, 'text-ink3')}>
              {[row.document_number, row.party_tax_id && `Tax number ${row.party_tax_id}`]
                .filter(Boolean)
                .join(', ')}
            </span>
          </span>
        ),
      },
      {
        key: 'type',
        header: 'Tax',
        render: (row) => `${row.type_name || row.type_code}, ${row.rate}%`,
      },
      {
        key: 'base',
        header: 'Before VAT',
        align: 'right',
        render: (row) => formatMoney(row.base, currency),
      },
      {
        key: 'withheld',
        header: 'Tax deducted',
        align: 'right',
        render: (row) => <span className="font-medium">{formatMoney(row.withheld, currency)}</span>,
      },
      {
        key: 'certificate',
        header: 'Certificate',
        align: 'right',
        render: (row) => {
          if (row.voided) {
            return (
              <Chip tone="bad" icon={null}>
                {row.reversal ? 'Taken back' : 'Voided'}
              </Chip>
            );
          }
          if (fromSuppliers) {
            if (!row.certificate_number) return <span className="text-ink3">Missing</span>;
            return (
              <Btn
                size="xs"
                variant="quiet"
                disabled={!ready}
                onClick={() => setOpen({ row, scope })}
              >
                {row.certificate_number}
              </Btn>
            );
          }
          if (canRecord) {
            return (
              <Btn
                size="xs"
                variant={row.certificate_number ? 'quiet' : 'primary'}
                disabled={!ready}
                onClick={() => setOpen({ row, scope })}
              >
                {row.certificate_number || 'Record'}
              </Btn>
            );
          }
          return row.certificate_number || <span className="text-ink3">Not received</span>;
        },
      },
    ],
    [canRecord, currency, fromSuppliers, ready, scope],
  );

  return (
    <ErpPage
      icon={ReceiptTextIcon}
      eyebrow="Finance"
      title="Withholding tax"
      description="Tax kept back when a payment is made: what you deducted from suppliers and owe, and what customers deducted from you."
      actions={
        <>
          <ReportCsvButton
            title={`Withholding tax ${side} ${from} ${to}`}
            header={WITHHOLDING_CSV_HEADER}
            rows={() => visible.map((row) => withholdingCsvRow(row, decimals))}
            disabled={!ready || visible.length === 0}
          />
          <ButtonLink
            size="sm"
            variant="quiet"
            to={financePath('withholding-types')}
            icon={<PercentIcon className="size-3.5" />}
          >
            Rates
          </ButtonLink>
          {fromSuppliers && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('tax-compliance', { type: 'withholding' })}
              icon={<FileCheck2Icon className="size-3.5" />}
            >
              File and pay
            </ButtonLink>
          )}
          <RefreshButton
            updatedAt={[report.updatedAt]}
            loading={report.loading}
            onClick={report.reload}
          />
        </>
      }
    >
      <ErpStack>
        <PeriodControls
          period={period}
          withCompare={false}
          end={
            <Segments<WithholdingSide>
              label="Who deducted the tax"
              options={SIDES}
              value={side}
              onChange={(next) => {
                setSide(next);
                setOpen(null);
                setFilter('');
                setQuery('');
              }}
            />
          }
        />
        {report.data && report.lastError && (
          <RefreshFailed
            quiet
            what="the withholding tax"
            error={report.lastError}
            onRetry={report.reload}
          />
        )}
        {report.loading && !data ? (
          <KpiStripSkeleton count={2} />
        ) : data ? (
          <KpiRow label="Withholding tax" busy={report.loading}>
            <StatTile
              icon={SigmaIcon}
              label="Tax deducted"
              value={money(data.withheld)}
              hint={`On ${money(data.base)} before VAT, ${rangeTitle(from, to)}`}
            />
            {!fromSuppliers && (
              <StatTile
                icon={FileQuestionIcon}
                label="Certificates to come"
                value={formatCount(data.missing_certificates)}
                tone={data.missing_certificates > 0 ? 'warn' : 'good'}
                hint={
                  data.missing_certificates > 0
                    ? `Ask ${data.missing_certificates === 1 ? 'the customer' : 'the customers'} for them`
                    : 'Every certificate has arrived'
                }
              />
            )}
          </KpiRow>
        ) : null}

        {report.error && !data ? (
          <LoadFailed
            title="Could not load the withholding tax"
            error={report.error}
            onRetry={report.reload}
          />
        ) : (
          <ErpSection
            title="Payments"
            count={data ? visible.length : undefined}
            description={
              fromSuppliers
                ? 'Open a certificate to print it for the supplier.'
                : data && data.rows.some(missesCertificate)
                  ? `${countOf(data.missing_certificates, 'certificate')} not received yet.`
                  : 'What they deducted is on Withholding tax recoverable. Take it off with a journal when you file your income tax.'
            }
            landmark
            resetKeys={[side, from, to]}
          >
            {data && data.rows.length > 0 && (
              <ErpToolbar
                label="Withholding filters"
                start={
                  <>
                    <SearchField
                      label="Find payments"
                      placeholder="Party, payment, invoice or certificate"
                      value={query}
                      onChange={setQuery}
                    />
                    <select
                      aria-label="Certificate status"
                      className={cn(INPUT_CLS, 'w-auto')}
                      value={filter}
                      onChange={(e) => setFilter(e.target.value)}
                    >
                      <option value="">All payments</option>
                      <option value="missing">
                        {fromSuppliers ? 'Missing certificate' : 'Awaiting certificate'}
                      </option>
                      <option value="issued">
                        {fromSuppliers ? 'Certificate issued' : 'Received'}
                      </option>
                      <option value="voided">Voids and reversals</option>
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
                end={
                  filtered && (
                    <span className={cn(chromeText.sm, 'text-ink2')} role="status">
                      {countOf(visible.length, 'payment')} · {money(filteredTotal)} deducted
                    </span>
                  )
                }
              />
            )}
            <DataTable
              label="Payments with withholding tax"
              columns={columns}
              rows={visible}
              rowKey={(row) => `${row.payment_id}:${row.reversal ? 'void' : 'paid'}`}
              loading={report.loading}
              failed={report.error !== null}
              empty={{
                icon: <ReceiptTextIcon />,
                title: filtered ? 'No matching payments' : 'No tax deducted in this period',
                hint: filtered
                  ? 'Try a different search or certificate status.'
                  : fromSuppliers
                    ? 'Add the rate under Rates, then choose it on the supplier or when you record their payment.'
                    : 'Add the rate under Rates, then choose it on the customer or when you record their payment.',
              }}
            />
          </ErpSection>
        )}
      </ErpStack>
      {open &&
        (fromSuppliers ? (
          <PrintCertificateSheet row={open} onClose={() => setOpen(null)} />
        ) : (
          <RecordCertificateSheet row={open} onClose={() => setOpen(null)} />
        ))}
    </ErpPage>
  );
}
