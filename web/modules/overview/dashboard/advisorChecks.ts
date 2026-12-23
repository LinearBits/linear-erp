import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import {
  lowStockFindings,
  OPEN_INVOICE_STATUSES,
  overdueInvoiceFindings,
  payrollFindings,
  sortFindings,
  type AdvisorFinding,
  type AdvisorPage,
  type AdvisorRow,
  type RawLowStock,
} from './lib/advisors';
import { approvalFindings, APPROVAL_META, type ApprovalKind } from './lib/advisorApprovals';
import { contractFindings, contractsEndingBy, subscriptionFindings } from './lib/advisorRenewals';

/**
 * The advisor checks: each reads a bounded slice through the list filter or a
 * read-only ERP function and hands it to a pure shaper in `lib/advisors.ts` (or its renewals and approvals siblings).
 * A check runs only when its backend module is on and the viewer may read
 * what it reads; a refusal (403) or a missing module (404) leaves it out.
 */

export interface AdvisorContext {
  readonly today: string;
  readonly currency: string | undefined;
  readonly signal: AbortSignal;
}

export interface AdvisorCheck {
  readonly id: string;
  /** What the check looks at, for "could not run" notices. */
  readonly title: string;
  readonly permission: string;
  /** Any one enabled is enough. */
  readonly backendModules: readonly string[];
  readonly run: (ctx: AdvisorContext) => Promise<readonly AdvisorFinding[]>;
}

/** Rows one list read returns at most. */
const LIST_LIMIT = 200;

/** Rows a check that adds its rows up reads at most, a page at a time. */
const READ_LIMIT = 2000;

async function page(
  entity: string,
  ctx: AdvisorContext,
  options: {
    readonly filter: Readonly<Record<string, unknown>>;
    readonly fields: readonly string[];
    readonly sort?: string;
  },
): Promise<AdvisorPage> {
  const result = await listEntities(entity, {
    filter: options.filter,
    fields: ['id', ...options.fields],
    sort: options.sort,
    size: 5,
    signal: ctx.signal,
  });
  return { items: result.items, total: result.total };
}

/**
 * Every matching row, read page after page: an amount owed, a net pay or a
 * count of lapsed contracts is only whole when no matching row is left unread.
 */
async function everyRow(
  entity: string,
  ctx: AdvisorContext,
  options: {
    readonly filter: Readonly<Record<string, unknown>>;
    readonly fields: readonly string[];
    readonly sort?: string;
  },
): Promise<AdvisorPage> {
  const items: AdvisorRow[] = [];
  let total = 0;
  for (let pageNumber = 1; items.length < READ_LIMIT; pageNumber += 1) {
    const result = await listEntities(entity, {
      filter: options.filter,
      fields: ['id', ...options.fields],
      sort: options.sort,
      page: pageNumber,
      size: LIST_LIMIT,
      signal: ctx.signal,
    });
    total = result.total;
    items.push(...result.items);
    if (result.items.length < LIST_LIMIT || items.length >= total) break;
  }
  return { items, total: Math.max(total, items.length) };
}

/** A read the viewer may not make answers null instead of failing the check. */
async function optional(read: Promise<AdvisorPage>): Promise<AdvisorPage | null> {
  try {
    return await read;
  } catch (err) {
    if (err instanceof ErpApiError && (err.status === 403 || err.status === 404)) return null;
    throw err;
  }
}

const RUN_FIELDS = ['run_number', 'pay_date', 'total_net', 'currency', 'period_start'];

const APPROVAL_READS: Readonly<
  Record<ApprovalKind, { entity: string; fields: readonly string[] }>
> = {
  'purchase-orders': {
    entity: 'PurchaseOrder',
    fields: ['order_number', 'total', 'currency', 'created_at'],
  },
  'sales-orders': {
    entity: 'SalesOrder',
    fields: ['order_number', 'customer_name', 'total', 'created_at'],
  },
  leave: { entity: 'LeaveRequest', fields: ['start_date', 'end_date', 'days', 'created_at'] },
  timesheets: { entity: 'Timesheet', fields: ['name', 'period_start', 'period_end', 'created_at'] },
};

function approvalCheck(
  kind: ApprovalKind,
  permission: string,
  backendModules: readonly string[],
): AdvisorCheck {
  const read = APPROVAL_READS[kind];
  const meta = APPROVAL_META[kind];
  return {
    id: `approvals-${kind}`,
    title: `${meta.many.charAt(0).toUpperCase()}${meta.many.slice(1)} waiting for approval`,
    permission,
    backendModules,
    run: async (ctx) =>
      approvalFindings(
        kind,
        await page(read.entity, ctx, {
          filter: { status: meta.status },
          fields: read.fields,
          sort: 'created_at',
        }),
        ctx.today,
        ctx.currency,
      ),
  };
}

export const ADVISOR_CHECKS: readonly AdvisorCheck[] = [
  {
    id: 'low-stock',
    title: 'Low stock',
    permission: 'stocklevel:view',
    backendModules: ['inventory'],
    run: async (ctx) =>
      lowStockFindings(
        await callErpFunction<RawLowStock>(
          'getLowStockItems',
          { limit: 5, by_product: true },
          ctx.signal,
        ),
      ),
  },
  {
    id: 'overdue-invoices',
    title: 'Overdue invoices',
    permission: 'invoices:view',
    backendModules: ['sales', 'accounting'],
    run: async (ctx) =>
      overdueInvoiceFindings(
        await everyRow('Invoice', ctx, {
          filter: {
            invoice_type: 'sales',
            status: { $in: [...OPEN_INVOICE_STATUSES] },
            due_at: { $lt: ctx.today },
          },
          fields: ['invoice_number', 'customer_name', 'due_at', 'balance_due', 'currency'],
          sort: 'due_at',
        }),
        ctx.today,
        ctx.currency,
      ),
  },
  {
    id: 'payroll',
    title: 'Payroll runs',
    permission: 'payroll_runs:view',
    backendModules: ['payroll'],
    run: async (ctx) => {
      const options = (status: string) => ({
        filter: { status },
        fields: RUN_FIELDS,
        sort: 'period_start',
      });
      const [calculated, approved, partlyPaid, failed, loanRequests] = await Promise.all([
        optional(everyRow('PayrollRun', ctx, options('calculated'))),
        optional(everyRow('PayrollRun', ctx, options('approved'))),
        optional(page('PayrollRun', ctx, options('partially_paid'))),
        optional(page('PayrollRun', ctx, options('error'))),
        optional(
          page('EmployeeLoan', ctx, {
            filter: { status: 'requested' },
            fields: ['id', 'kind', 'principal', 'first_deduction_date'],
            sort: 'first_deduction_date',
          }),
        ),
      ]);
      return payrollFindings(
        { calculated, approved, partlyPaid, failed, loanRequests },
        ctx.today,
        ctx.currency,
      );
    },
  },
  {
    id: 'vendor-contracts',
    title: 'Supplier contracts',
    permission: 'vendorcontracts:view',
    backendModules: ['purchasing', 'vendors'],
    run: async (ctx) =>
      contractFindings(
        'vendor',
        await everyRow('VendorContract', ctx, {
          filter: { status: 'active', end_date: contractsEndingBy(ctx.today) },
          fields: ['contract_number', 'name', 'end_date'],
          sort: 'end_date',
        }),
        ctx.today,
      ),
  },
  {
    id: 'b2b-contracts',
    title: 'B2B contracts',
    permission: 'b2bcontract:view',
    backendModules: ['b2b'],
    run: async (ctx) =>
      contractFindings(
        'customer',
        await everyRow('B2bContract', ctx, {
          filter: { status: 'active', end_date: contractsEndingBy(ctx.today) },
          fields: ['contract_number', 'name', 'end_date'],
          sort: 'end_date',
        }),
        ctx.today,
      ),
  },
  {
    id: 'subscriptions',
    title: 'Customer subscriptions',
    permission: 'customer_subscriptions:view',
    backendModules: ['subscriptions'],
    run: async (ctx) => {
      const fields = [
        'subscription_number',
        'customer_name',
        'amount',
        'currency',
        'next_billing_date',
      ];
      const [overdue, active] = await Promise.all([
        optional(page('CustomerSubscription', ctx, { filter: { status: 'overdue' }, fields })),
        optional(everyRow('CustomerSubscription', ctx, { filter: { status: 'active' }, fields })),
      ]);
      return subscriptionFindings({ overdue, active }, ctx.today, ctx.currency);
    },
  },
  approvalCheck('purchase-orders', 'purchaseorder:approve', ['purchasing']),
  approvalCheck('sales-orders', 'sales_orders:view', ['sales']),
  approvalCheck('leave', 'leave_requests:approve', ['hr']),
  approvalCheck('timesheets', 'timesheets:approve', ['timesheets']),
];

export interface AdvisorRun {
  readonly findings: readonly AdvisorFinding[];
  /** Checks that answered. */
  readonly ran: number;
  /** Checks that failed for a reason other than access or a disabled module. */
  readonly failed: readonly { readonly title: string; readonly message: string }[];
}

const SKIPPED = new Set([403, 404]);

/** Runs every check side by side; one failing check never hides the others. */
export async function runAdvisorChecks(
  checks: readonly AdvisorCheck[],
  ctx: AdvisorContext,
): Promise<AdvisorRun> {
  const results = await Promise.allSettled(checks.map((check) => check.run(ctx)));
  const findings: AdvisorFinding[] = [];
  const failed: { title: string; message: string }[] = [];
  const errors: unknown[] = [];
  let ran = 0;
  for (const [i, result] of results.entries()) {
    if (result.status === 'fulfilled') {
      ran += 1;
      findings.push(...result.value);
      continue;
    }
    const err: unknown = result.reason;
    if (err instanceof ErpApiError && SKIPPED.has(err.status)) continue;
    errors.push(err);
    failed.push({
      title: checks[i]?.title ?? 'A check',
      message: err instanceof Error && err.message ? err.message : 'It could not run.',
    });
  }
  if (ran === 0 && errors.length > 0) throw errors[0];
  return { findings: sortFindings(findings), ran, failed };
}
