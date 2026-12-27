import { describe, expect, it } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import type { CatalogRuleSummary } from './automationCatalog';
import { issueWords, refusalWords, withMissingSettings, type IssueNames } from './issueWords';
import type { CompanyDecisionTableSummary } from './logicStudio';
import type { WorkflowNode, WorkflowNodeData } from './types';

const names: IssueNames = {
  catalog: {
    rules: [{ key: 'custom.gifts', title: 'Gifts for big orders' }] as CatalogRuleSummary[],
    decisionTables: [{ id: 't-1', name: 'Discounts' }] as CompanyDecisionTableSummary[],
  },
  appTitle: (module) => (module === 'sales' ? 'Sales' : module),
};
const step = (type: WorkflowNode['type'], data: Partial<WorkflowNodeData>): WorkflowNode => ({
  id: 'n1',
  type,
  position: { x: 0, y: 0 },
  data: { title: 'Step', ...data },
});
const action = (actionType: string, params: Record<string, unknown> = {}) =>
  step('action', { actionType, params });
const say = (
  issue: { code: string; field?: string; message?: string; params?: Record<string, unknown> },
  on?: WorkflowNode,
) => issueWords({ severity: 'error', message: 'From the server', ...issue }, on, names);

describe('issueWords', () => {
  it('names a missing setting as the step labels it', () => {
    const missing = {
      code: 'missing_required_input',
      field: 'message',
      message: 'required input "message" has no value and nothing is connected to it',
    };
    expect(say(missing, action('notify'))).toBe('“Message” is still empty. The step needs it.');
    expect(say({ ...missing, field: 'eventName' }, step('trigger', {}))).toBe(
      '“What happens” is still empty. The step needs it.',
    );
    expect(say({ ...missing, field: 'priceList' }, step('logic', {}))).toContain('“Price list”');
  });

  it('tells a text that cannot be read from one that reads a deleted step', () => {
    const gone = 'node["find-1"].outputs.record.name';
    expect(
      say(
        {
          code: 'invalid_expression',
          field: 'text',
          message: `input "text": ${gone} reads step "find-1", which this workflow does not have`,
          params: { input: 'text', expression: gone },
        },
        action('send_email'),
      ),
    ).toBe(`“Message” uses a value of a step that is not there any more: ${gone}`);
    expect(
      say(
        {
          code: 'invalid_expression',
          field: 'cel_expression',
          message: `input "cel_expression": Syntax error: mismatched input '<EOF>' expecting {'[', '{', '('}`,
        },
        step('condition', {}),
      ),
    ).toBe('“Condition as text” cannot be read: something is missing at its end.');
    expect(
      say(
        {
          code: 'invalid_expression',
          field: 'text',
          message: `input "text": expression {{ sum(1) }}: undeclared reference to 'sum'`,
        },
        action('send_email'),
      ),
    ).toBe(`“Message” holds {{ sum(1) }}, which cannot be read: undeclared reference to 'sum'.`);
  });

  it('says what keeps a version from going live, by name', () => {
    const refused = (field: string, message: string) => ({
      code: 'invalid_node_setting',
      field,
      message,
    });
    expect(
      say(
        refused(
          'tableId',
          'decision table "t-1" must be published in Logic Studio before publishing this workflow',
        ),
        action('decision_table', { tableId: 't-1' }),
      ),
    ).toMatch(/^“Discounts” is not published yet/);
    expect(
      say(
        refused(
          'ruleKey',
          'custom rule "custom.gifts" must be published in Logic Studio before publishing this workflow',
        ),
        action('business_rule', { ruleKey: 'custom.gifts' }),
      ),
    ).toMatch(/^“Gifts for big orders” is not published yet/);
    expect(
      say(
        refused(
          'entityType',
          'module "sales" is disabled for this workspace (required by SalesOrder)',
        ),
        action('update_record', { entityType: 'SalesOrder' }),
      ),
    ).toMatch(/^The app “Sales” is turned off/);
    expect(
      say(
        refused('action', 'action "approve" is not supported on SalesOrder'),
        action('record_action', { entityType: 'SalesOrder', action: 'approve' }),
      ),
    ).toBe('What was chosen for “What to do with it” is not there any more. Choose again.');
    expect(
      say(
        refused(
          'functionName',
          'edge function "round" is not published (active) in Edge Functions',
        ),
        action('edge_function', { functionName: 'round' }),
      ),
    ).toMatch(/^The edge function “round” is turned off/);
    expect(
      say(
        refused('ruleKey', 'business rule "sales.credit_check" is switched off for this company'),
        action('business_rule', { ruleKey: 'sales.credit_check' }),
      ),
    ).toMatch(/^The rule “[^”.]+” is turned off for your company/);
  });

  it('shows what it does not know as the server says it', () => {
    expect(say({ code: 'something_new' })).toBe('From the server');
    expect(say({ code: 'invalid_node_setting', field: '_retries' })).toBe('From the server');
    expect(say({ code: 'constructor' })).toBe('From the server');
  });

  it('gives the numbers, roles and kinds of record the server names', () => {
    const longest = (maxMs: number) => say({ code: 'delay_too_long', params: { maxMs } });
    expect(longest(365 * 86_400_000)).toBe('The wait is too long. The longest is 365 days.');
    expect(longest(7_200_000)).toBe('The wait is too long. The longest is 2 hours.');
    const tooMany = (params: Record<string, unknown>) =>
      say({ code: 'node_limit_exceeded', params });
    expect(tooMany({ count: 240, limit: 200 })).toBe(
      'The workflow has too many steps. 200 is the most it can have.',
    );
    expect(tooMany({})).toBe('The workflow has too many steps.');
    expect(say({ code: 'role_without_members', params: { role: 'inventory_manager' } })).toMatch(
      /^Nobody in your company has the role Stock manager/,
    );
    expect(
      say({
        code: 'role_without_members',
        params: { role: '0c1f6a52-5b1e-4a3e-9a3b-2f8f1b6c7d10' },
      }),
    ).toMatch(/^Nobody in your company has this role/);
    expect(
      say({ code: 'trigger_owner_cannot_view', params: { entityType: 'SalesOrder' } }),
    ).toContain('may not see sales orders.');
  });
});

describe('refusalWords', () => {
  it('says why a whole version was refused, by its first problem or in the words of the server', () => {
    const refused = new ErpApiError('validation failed', 422, 'validation_failed', {
      issues: [{ severity: 'error', code: 'duplicate_node_id', message: 'raw' }],
    });
    expect(refusalWords(refused, 'Not published.', names)).toBe(
      'Not published. This step is there twice. Delete it and add it again.',
    );
    expect(refusalWords(new Error('The server is busy.'), 'Not published.', names)).toBe(
      'The server is busy.',
    );
  });
});

describe('withMissingSettings', () => {
  it('words what the server does not see coming like the rest', () => {
    const approval = action('request_approval', { title: 'Approve it', approverType: 'role' });
    const [missing] = withMissingSettings([], [approval], undefined);
    expect(missing).toMatchObject({ nodeId: 'n1', severity: 'warning' });
    expect(issueWords(missing!, approval, names)).toBe('“Role” is still empty. The step needs it.');
    const told = [{ ...missing!, message: 'required input "approverRole" has no value' }];
    expect(withMissingSettings(told, [approval], undefined)).toEqual(told);
  });
});
