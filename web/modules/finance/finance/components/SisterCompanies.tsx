import { useId, useState } from 'react';
import { BanknoteIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, useToast } from '@linearbits/sdk/ui';
import { formatList, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpGrid } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import type { SisterBalance, SisterCompany } from '../lib/betweenCompanies';

const amounts = (balances: readonly SisterBalance[]) =>
  formatList(balances.map((b) => formatMoney(b.amount, b.currency)));

function Owed({ company }: { readonly company: SisterCompany }) {
  const lines = [
    company.owed_to_us.length > 0 && `They owe you ${amounts(company.owed_to_us)}`,
    company.owed_by_us.length > 0 && `You owe them ${amounts(company.owed_by_us)}`,
  ].filter((line): line is string => Boolean(line));
  return (
    <span className={cn(chromeText.sm, 'erp-num text-ink2')}>
      {lines.length > 0 ? lines.join('. ') : 'Nothing paid for each other is open'}
    </span>
  );
}

/**
 * One other company of the workspace: the customer and the supplier it is
 * here, and what the two paid for each other.
 */
export function SisterCompanyCard({
  company,
  canEdit,
  picks,
  onPay,
}: {
  readonly company: SisterCompany;
  readonly canEdit: boolean;
  /** Which of the two records the viewer can look up. */
  readonly picks: { readonly customer: boolean; readonly supplier: boolean };
  /** Records a payment for it; left out for a viewer who may not. */
  readonly onPay?: (() => void) | undefined;
}) {
  const toast = useToast();
  const headingId = useId();
  const [customer, setCustomer] = useState(company.customer_id);
  const [supplier, setSupplier] = useState(company.supplier_id);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const changed = customer !== company.customer_id || supplier !== company.supplier_id;
  const name = company.name ?? '';

  if (!company.known) {
    return (
      <li className={cn(chromeText.sm, 'border-b border-edge px-3 py-3 text-ink2 last:border-0')}>
        <span className="font-medium text-ink">
          {formatList([company.customer_name, company.supplier_name].filter(Boolean)) ||
            'A customer or supplier'}
        </span>{' '}
        is another company of your workspace that you have no role in.
      </li>
    );
  }

  const save = async () => {
    if (busy || !changed || !canEdit) return;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('setSisterCompany', {
        company_id: company.company_id,
        customer_id: customer,
        supplier_id: supplier,
      });
      for (const prefix of ['fn:getSister', 'fn:getConsolidatedStatements:']) {
        invalidateErpResources(prefix);
      }
      toast.push(`${name} saved`, 'success');
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : `${name} was not saved. Try again.`,
      );
    } finally {
      setBusy(false);
    }
  };

  const missing = [
    !company.supplier_there &&
      company.customer_id &&
      'a supplier there, so your invoices can be drafted as its bills',
    !company.customer_there &&
      company.supplier_id &&
      'a customer there, so its invoices can be drafted as your bills',
  ].filter((line): line is string => Boolean(line));

  return (
    <li
      aria-labelledby={headingId}
      className="flex flex-col gap-2 border-b border-edge px-3 py-3 last:border-0"
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h3 id={headingId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
          {name}
        </h3>
        <Chip tone="muted">{company.currency}</Chip>
        <span className="min-w-0 flex-1">
          <Owed company={company} />
        </span>
        {onPay && company.can_pay && (
          <Btn
            size="xs"
            variant="ghost"
            icon={<BanknoteIcon aria-hidden="true" className="size-3.5" />}
            aria-label={`Record a payment for ${name}`}
            onClick={onPay}
          >
            Record a payment
          </Btn>
        )}
      </div>
      {error && <ErpFormError>{error}</ErpFormError>}
      <ErpGrid min="14rem" fit>
        <Field label="Customer" hint="Who you invoice when you sell to it.">
          {canEdit && picks.customer ? (
            <RefPicker
              entity="Customer"
              name={`customer-${company.company_id}`}
              label={`${name} as a customer`}
              value={customer}
              onChange={setCustomer}
            />
          ) : (
            <span className={cn(chromeText.sm, 'text-ink')}>
              {company.customer_name || 'Not set'}
            </span>
          )}
        </Field>
        <Field label="Supplier" hint="Whose bills you pay when you buy from it.">
          {canEdit && picks.supplier ? (
            <RefPicker
              entity="Vendor"
              name={`supplier-${company.company_id}`}
              label={`${name} as a supplier`}
              value={supplier}
              onChange={setSupplier}
            />
          ) : (
            <span className={cn(chromeText.sm, 'text-ink')}>
              {company.supplier_name || 'Not set'}
            </span>
          )}
        </Field>
      </ErpGrid>
      {missing.length > 0 && !changed && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          {`Switch to ${name} and mark this company as ${formatList(missing)}.`}
        </p>
      )}
      {changed && (
        <div className="flex justify-end gap-2">
          <Btn
            variant="ghost"
            disabled={busy}
            onClick={() => {
              setCustomer(company.customer_id);
              setSupplier(company.supplier_id);
              setError(null);
            }}
          >
            Undo
          </Btn>
          <Btn variant="primary" loading={busy} disabled={!canEdit} onClick={() => void save()}>
            {busy ? 'Saving…' : 'Save'}
          </Btn>
        </div>
      )}
    </li>
  );
}
