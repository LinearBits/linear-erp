import { callErpFunction } from '@erp-platform/api/client';
import { ruleBehind, type RefusingRule } from '@erp-platform/api/ruleRefusal';
import { num } from '@erp/kit/salesAnalytics';

/**
 * The POS policies the logic engine evaluates before a step: an override, a
 * discount, a return, a checkout, and opening or closing a session. Each
 * answers what the rules decided and whether the engine ran (`usedLogic`).
 */

interface OverringPolicyResult {
  readonly requiresManagerPin: boolean;
  readonly rejectionReason: string;
  /** The company's own rule, when it answered. */
  readonly rule: RefusingRule | null;
  readonly usedLogic: boolean;
}

export async function evaluateOverringPolicy(
  input: {
    readonly amount: number;
    readonly cashierRole: string;
    /** The rule knows only these: for any other it errs, and asks for a manager every time. */
    readonly operation: 'void' | 'price_override' | 'discount';
  },
  signal?: AbortSignal,
): Promise<OverringPolicyResult> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'evaluateOverringPolicy',
    {
      amount: input.amount,
      cashier_role: input.cashierRole,
      operation: input.operation,
    },
    signal,
  );
  return {
    requiresManagerPin: res?.['requires_manager_pin'] === true,
    rejectionReason: String(res?.['rejection_reason'] ?? ''),
    rule: ruleBehind(res),
    usedLogic: res?.['used_logic'] === true,
  };
}

interface DiscountPolicyResult {
  readonly requiresManager: boolean;
  readonly autoApprove: boolean;
  readonly rejectionReason: string;
  readonly usedLogic: boolean;
}

export async function evaluateDiscountApproval(
  input: { readonly discountPct: number; readonly role: string; readonly saleTotal: number },
  signal?: AbortSignal,
): Promise<DiscountPolicyResult> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'evaluateDiscountApproval',
    {
      discount_pct: input.discountPct,
      role: input.role,
      sale_total: input.saleTotal,
    },
    signal,
  );
  return {
    requiresManager: res?.['requires_manager'] === true,
    autoApprove: res?.['auto_approve'] === true,
    rejectionReason: String(res?.['rejection_reason'] ?? ''),
    usedLogic: res?.['used_logic'] === true,
  };
}

export interface ReturnPolicyResult {
  readonly allowed: boolean;
  readonly restockingFeePct: number;
  readonly rejectionReason: string;
  readonly usedLogic: boolean;
}

export async function evaluatePosReturnPolicy(
  input: {
    readonly saleAgeDays: number;
    readonly reason: string;
    readonly itemCount: number;
    readonly returnValue: number;
  },
  signal?: AbortSignal,
): Promise<ReturnPolicyResult> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'evaluatePosReturnPolicy',
    {
      sale_age_days: input.saleAgeDays,
      reason: input.reason,
      item_count: input.itemCount,
      return_value: input.returnValue,
    },
    signal,
  );
  return {
    allowed: res?.['allowed'] !== false,
    restockingFeePct: num(res?.['restocking_fee_pct']),
    rejectionReason: String(res?.['rejection_reason'] ?? ''),
    usedLogic: res?.['used_logic'] === true,
  };
}

interface CheckoutPolicyResult {
  readonly valid: boolean;
  readonly rejectionReason: string;
  readonly usedLogic: boolean;
}

export async function evaluatePosCheckoutValidate(
  input: {
    readonly itemCount: number;
    readonly cartTotal: number;
    readonly paymentMethod: string;
    readonly amountReceived: number;
    readonly customerId?: string | undefined;
    /** `web` for an order from the online page. */
    readonly channel: 'pos' | 'web';
    /** What each payment method pays, net of change. */
    readonly paymentAmounts: Readonly<Record<string, number>>;
  },
  signal?: AbortSignal,
): Promise<CheckoutPolicyResult> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'evaluatePosCheckoutValidate',
    {
      item_count: input.itemCount,
      cart_total: input.cartTotal,
      payment_method: input.paymentMethod,
      amount_received: input.amountReceived,
      customer_id: input.customerId ?? '',
      channel: input.channel,
      payment_amounts: input.paymentAmounts,
    },
    signal,
  );
  return {
    valid: res?.['valid'] !== false,
    rejectionReason: String(res?.['rejection_reason'] ?? ''),
    usedLogic: res?.['used_logic'] === true,
  };
}

interface SessionOpenPolicyResult {
  readonly allowed: boolean;
  readonly requireManager: boolean;
  readonly rejectionReason: string;
  readonly usedLogic: boolean;
}

export async function evaluatePosSessionOpenPolicy(
  input: {
    readonly registerId: string;
    readonly cashierId?: string | undefined;
    readonly cashierRole: string;
    readonly openingFloat: number;
  },
  signal?: AbortSignal,
): Promise<SessionOpenPolicyResult> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'evaluatePosSessionOpenPolicy',
    {
      register_id: input.registerId,
      cashier_id: input.cashierId ?? '',
      cashier_role: input.cashierRole,
      opening_float: input.openingFloat,
    },
    signal,
  );
  return {
    allowed: res?.['allowed'] !== false,
    requireManager: res?.['require_manager'] === true,
    rejectionReason: String(res?.['rejection_reason'] ?? ''),
    usedLogic: res?.['used_logic'] === true,
  };
}

interface SessionClosePolicyResult {
  readonly varianceAction: string;
  readonly requireRecount: boolean;
  readonly rejectionReason: string;
  readonly usedLogic: boolean;
}

export async function evaluatePosSessionClosePolicy(
  input: {
    readonly sessionId: string;
    readonly countedCash: number;
    readonly expectedCash: number;
    /** The drawer was counted a second time. */
    readonly recountConfirmed?: boolean | undefined;
    /** A supervisor closes a colleague's till. */
    readonly forced?: boolean | undefined;
  },
  signal?: AbortSignal,
): Promise<SessionClosePolicyResult> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'evaluatePosSessionClosePolicy',
    {
      session_id: input.sessionId,
      counted_cash: input.countedCash,
      expected_cash: input.expectedCash,
      ...(input.recountConfirmed ? { recount_confirmed: true } : {}),
      ...(input.forced ? { forced: true } : {}),
    },
    signal,
  );
  return {
    varianceAction: String(res?.['variance_action'] ?? ''),
    requireRecount: res?.['require_recount'] === true,
    rejectionReason: String(res?.['rejection_reason'] ?? ''),
    usedLogic: res?.['used_logic'] === true,
  };
}
