import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { readExplanation, type TraceStep } from '../decision-graph/trace';
import { record, strings, text } from './value';
import { tenantPath } from './workflowApi';

/** Trying a rule out: nothing is changed, sent or kept. */

type Values = Readonly<Record<string, unknown>>;

/** What a rule on a record or an action is put to. */
export interface TrialRequest {
  readonly recordId?: string | undefined;
  /** Fields of the record as the change would make them. */
  readonly changes?: Values | undefined;
  /** What an action is asked to do. */
  readonly request?: Values | undefined;
  /** The rule as it stands in the editor; the saved draft without it. */
  readonly content?: unknown;
}

/** What a rule on a record or an action would have said. */
export interface RuleTrial {
  /** Whether a row fit at all; the change goes on when none does. */
  readonly answered: boolean;
  /** The answer for the person who tries it. */
  readonly allowed: boolean;
  readonly message: string;
  /** Any one of these roles may make the change. */
  readonly roles: readonly string[];
  readonly fills: Values;
  /** What the rule was told. */
  readonly facts: Values;
  readonly trace: readonly TraceStep[];
}

export function parseRuleTrial(raw: unknown): RuleTrial {
  const body = record(raw);
  return {
    answered: body['answered'] === true,
    allowed: body['allowed'] !== false,
    message: text(body['message']),
    roles: strings(body['roles']),
    fills: record(body['fills']),
    facts: record(body['facts']),
    trace: readExplanation(body).trace,
  };
}

/** `POST /logic/{key}/try` */
export async function tryRule(ruleKey: string, request: TrialRequest): Promise<RuleTrial> {
  return parseRuleTrial(
    unwrapData<unknown>(
      await erpRequest(tenantPath(`/logic/${encodeURIComponent(ruleKey)}/try`), {
        method: 'POST',
        body: request,
        read: true,
      }),
    ),
  );
}

/** What a rule the ERP or a workflow asks answered to typed facts. */
export interface RuleAnswer {
  readonly result: Values;
  readonly trace: readonly TraceStep[];
  /** The rule could not decide, and why. */
  readonly error: string;
}

/** The answer of one table (`{ result, trace }`) or of the whole rule (`{ output, trace: { decision_path } }`). */
export function parseRuleAnswer(raw: unknown): RuleAnswer {
  const body = record(raw);
  const steps = Array.isArray(body['trace'])
    ? body['trace']
    : record(body['trace'])['decision_path'];
  return {
    result: record(body['result'] ?? body['output']),
    trace: readExplanation({ trace: steps }).trace,
    error: text(body['error']),
  };
}

/** Whether a run that was kept tried the draft: a run of the version in use names its revision. */
export function wasTry(trace: unknown): boolean {
  const { source, revision_id: revision } = record(trace);
  return source === 'company' && text(revision) === '';
}

/** The rows that decided, by table step. */
export const matchedRows = (trace: readonly TraceStep[], stepId?: string): ReadonlySet<string> =>
  new Set(
    trace
      .filter((step) => stepId === undefined || step.nodeId === stepId)
      .flatMap((step) => step.matchedRules),
  );
