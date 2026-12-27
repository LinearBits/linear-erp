import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import {
  readChanges,
  readExplanation,
  type TraceChange,
  type TraceStep,
} from '../decision-graph/trace';
import { objects, record, strings, text } from './value';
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

/** What one step of a rule that works in several did in a run. */
export interface StepRun {
  readonly id: string;
  readonly type: string;
  readonly title: string;
  /** `waits` for somebody to decide, which a try does not wait for. */
  readonly ended: 'done' | 'waits' | 'failed' | 'not-reached';
  readonly error: string;
  readonly changed: readonly TraceChange[];
}

const WAIT_STEP = 'logic-wait-signal';

const ENDS: Readonly<Record<string, StepRun['ended']>> = {
  error: 'failed',
  failed: 'failed',
  waiting: 'waits',
  skipped: 'not-reached',
};

/** What went wrong, without the code the server puts in front of it. */
export const failureWords = (error: string): string =>
  error.replace(/^\[\d+\]\s*(?:[a-z_]+:\s*)?/, '').trim();

function readStepRuns(raw: unknown): StepRun[] {
  return objects<Record<string, unknown>>(raw)
    .map((step) => {
      const type = text(step['type']);
      const ended = ENDS[text(step['status'])] ?? 'done';
      return {
        id: text(step['node_id']),
        type,
        title: text(step['title']) || text(step['node_id']),
        ended: ended === 'failed' && type === WAIT_STEP ? 'waits' : ended,
        error: failureWords(text(step['error'])),
        changed: readChanges(step['changed']),
      };
    })
    .filter((step) => step.id !== '');
}

/** What a rule the ERP or a workflow asks answered to typed facts. */
export interface RuleAnswer {
  readonly result: Values;
  readonly trace: readonly TraceStep[];
  /** The steps around the table, for a rule that was asked with them. */
  readonly steps: readonly StepRun[];
  /** A step failed, so the ERP asked the table alone. */
  readonly onlyTable: boolean;
  /** The rule could not decide, and why. */
  readonly error: string;
}

/** A step inside the table of a rule with several is named after both; what stays is its own part. */
const inTable = (step: TraceStep): TraceStep =>
  step.nodeId.includes('/')
    ? {
        ...step,
        nodeId: step.nodeId.slice(step.nodeId.lastIndexOf('/') + 1),
        name: step.name.split(' · ').slice(1).join(' · ') || step.name,
      }
    : step;

/** The answer of one table (`{ result, trace }`) or of the whole rule (`{ output, trace: { decision_path } }`). */
export function parseRuleAnswer(raw: unknown): RuleAnswer {
  const body = record(raw);
  const trace = record(body['trace']);
  const attempt = record(trace['graph_attempt'])['graph_steps'];
  return {
    result: record(body['result'] ?? body['output']),
    trace: readExplanation({
      trace: Array.isArray(body['trace']) ? body['trace'] : trace['decision_path'],
    }).trace.map(inTable),
    steps: readStepRuns(trace['graph_steps'] ?? trace['steps'] ?? attempt),
    onlyTable: attempt !== undefined,
    error: failureWords(text(body['error'])),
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
