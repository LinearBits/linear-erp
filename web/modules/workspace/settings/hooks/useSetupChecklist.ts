import { callErpFunction, erpRequest, listEntities } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { groupApps } from '../lib/apps';
import { oldestRead } from '@erp/kit/format';
import { isRefused, modulesOn, readTimes } from '../lib/common';
import { missingPostingAccounts } from '../lib/financeSettings';
import {
  checklistProgress,
  anySale,
  hasTeam,
  isCompanyProfileComplete,
  resolveChecklist,
  type SetupFacts,
} from '../lib/gettingStarted';
import { useAppCatalogue, useCompanyRecord, usePostingAccounts } from '../lib/data';

function useSetupCount(
  entity: string,
  enabled: boolean,
  filter?: Readonly<Record<string, unknown>>,
) {
  return useErpResource(
    enabled ? `entity:${entity}:setup:${JSON.stringify(filter ?? {})}` : null,
    async (signal) =>
      (await listEntities(entity, { size: 1, fields: ['id'], filter, signal })).total,
  );
}

async function pendingInvites(companyId: string, signal: AbortSignal): Promise<number> {
  const data = unwrapData<unknown>(
    await erpRequest(`/api/v1/companies/${encodeURIComponent(companyId)}/invitations`, { signal }),
  );
  const list = Array.isArray(data)
    ? data
    : data && typeof data === 'object'
      ? (data as Record<string, unknown>)['items']
      : null;
  if (!Array.isArray(list)) throw new Error('The invitation list could not be read.');
  return list.filter(
    (r) =>
      r &&
      typeof r === 'object' &&
      String((r as Record<string, unknown>)['status'] ?? 'pending') === 'pending',
  ).length;
}

export function useSetupChecklist() {
  const can = useErpCan();
  const company = useErpCompany();
  const bootstrap = useErpBootstrap();
  const enabled = bootstrap.data?.enabledModules;
  const has = (codes: readonly string[]) =>
    Boolean(company?.id && bootstrap.data) && modulesOn(enabled, codes);
  const canProfile = has([]) && can('companies:view') && can('companies:update');
  const canAccounts = has(['accounting']) && can('account:view');
  const canApps = has([]) && can('plugins:view');
  const canProducts = has(['catalog']) && can('product:view') && can('product:create');
  const canStock = has(['inventory']) && can('stockmovement:view') && can('stocklevel:edit');
  const canOpening = has(['accounting']) && can('journalentry:create');
  const canCustomers = has(['customers']) && can('customers:view') && can('customers:create');
  const salesOn = has(['sales']);
  const posOn = salesOn && has(['pos']);
  const canSellAtTill = posOn && can('sale:create');
  const canInvoice = salesOn && can('quotations:create') && can('invoices:create');
  const canTeam = has(['invitations']) && can('users:view') && can('invitation:create');
  const canInvites = canTeam && can('invitation:view');
  const record = useCompanyRecord(canProfile ? company?.id : undefined);
  const apps = useAppCatalogue(canApps);
  const posting = usePostingAccounts(canAccounts);
  const products = useSetupCount('Product', canProducts, { is_active: true });
  const stock = useSetupCount('StockMovement', canStock);
  // A draft is not in the books yet.
  const opening = useSetupCount('OpeningBalance', canOpening, { status: 'posted' });
  const customers = useSetupCount('Customer', canCustomers && canInvoice);
  const sales = useSetupCount('Sale', posOn && can('sales:view'), {
    status: { $in: ['completed', 'refunded', 'partially_refunded'] },
  });
  const invoices = useSetupCount('Invoice', salesOn && can('invoices:view'), {
    invoice_type: 'sales',
    status: { $in: ['sent', 'partially_paid', 'paid', 'overdue'] },
  });
  const people = useErpResource(canTeam ? 'access:people:setup' : null, async (signal) => {
    const result = await callErpFunction<{ readonly total?: number | undefined } | null>(
      'getUsers',
      { company_id: company?.id, page: 1, size: 1 },
      signal,
    );
    if (typeof result?.total !== 'number')
      throw new Error('The company member count could not be read.');
    return result.total;
  });
  const invites = useErpResource(
    canInvites && company ? `access:invitations:${company.id}:setup` : null,
    (signal) => pendingInvites(company?.id ?? '', signal),
  );
  const hasRecords = (count: number | undefined) => (count === undefined ? null : count > 0);

  const facts: SetupFacts = {
    profile: record.data ? isCompanyProfileComplete(record.data) : null,
    apps: apps.data ? groupApps(apps.data).switchable.some((a) => a.enabled) : null,
    product: hasRecords(products.data),
    stock: hasRecords(stock.data),
    opening: hasRecords(opening.data),
    customer: hasRecords(customers.data),
    accounts: posting.data
      ? posting.data.length > 0 && missingPostingAccounts(posting.data) === 0
      : null,
    sale: anySale([...(posOn ? [sales.data ?? null] : []), invoices.data ?? null]),
    team: hasTeam(people.data ?? null, invites.data ?? null),
  };
  const available = {
    profile: canProfile,
    apps: canApps,
    accounts: canAccounts,
    product: canProducts,
    stock: canStock,
    opening: canOpening,
    customer: canCustomers && canInvoice,
    sale: canSellAtTill || canInvoice,
    team: canTeam,
  };
  const items = resolveChecklist(facts, (step) => available[step.id]);
  const progress = checklistProgress(items);
  const reads = [
    ...(canProfile ? [record] : []),
    ...(canApps ? [apps] : []),
    ...(canAccounts ? [posting] : []),
    ...(canProducts ? [products] : []),
    ...(canStock ? [stock] : []),
    ...(canOpening ? [opening] : []),
    ...(canCustomers && canInvoice ? [customers] : []),
    ...(posOn && can('sales:view') ? [sales] : []),
    ...(salesOn && can('invoices:view') ? [invoices] : []),
    ...(canTeam ? [people] : []),
    ...(canInvites ? [invites] : []),
  ];
  return {
    items,
    progress,
    companyId: company?.id,
    salePath: canInvoice ? ('invoice' as const) : ('pos' as const),
    loading: bootstrap.loading || reads.some((read) => read.loading),
    ready:
      bootstrap.data !== undefined &&
      !reads.some((read) => read.loading && read.data === undefined),
    error:
      bootstrap.error ??
      reads.find((read) => read.error && !isRefused(read.errorStatus))?.error ??
      null,
    updatedAt: oldestRead(...readTimes(reads)),
    reload: () => {
      bootstrap.reload();
      for (const read of reads) read.reload();
    },
  };
}
