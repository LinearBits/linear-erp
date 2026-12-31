// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowNode, WorkflowNodeData } from '../lib/types';
import type { WorkflowDocument } from '../lib/workflowApi';

type Answer = (body: Readonly<Record<string, unknown>>) => unknown;

const server = vi.hoisted(() => ({
  answers: new Map<string, Answer>(),
  calls: [] as { readonly name: string; readonly body: unknown }[],
  denied: new Set<string>(),
  /** Who has the page open. */
  viewer: 'u-1',
  toast: vi.fn<(message: string, tone: string, action?: { onClick: () => void }) => void>(),
  /** What the page does when the server tells of a change. */
  hear: undefined as ((event: { readonly kind: string; readonly id?: string }) => void) | undefined,
  flow: {
    getViewport: () => ({ x: 0, y: 0, zoom: 1 }),
    fitView: () => Promise.resolve(true),
    getZoom: () => 1,
    deleteElements: () => Promise.resolve({ deletedNodes: [], deletedEdges: [] }),
    screenToFlowPosition: (point: { x: number; y: number }) => point,
  },
}));

vi.mock('@xyflow/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@xyflow/react')>()),
  ReactFlow: ({
    nodes,
    children,
  }: {
    readonly nodes: readonly WorkflowNode[];
    readonly children?: ReactNode;
  }) => (
    <div>
      <ul aria-label="Steps on the canvas">
        {nodes.map((node) => (
          <li key={node.id}>{node.data.title || node.type}</li>
        ))}
      </ul>
      {children}
    </div>
  ),
  Controls: () => null,
  MiniMap: () => null,
  Panel: ({ children }: { readonly children?: ReactNode }) => <div>{children}</div>,
  useReactFlow: () => server.flow,
}));
vi.mock('@erp/components/workflowCanvas/canvasDotGrid', () => ({
  CanvasDotBackground: () => null,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => {
  const toaster = { push: server.toast };
  return {
    ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
    useToast: () => toaster,
  };
});
vi.mock('@erp-platform/api/client', async (importOriginal) => {
  const { ErpApiError } = await import('@erp-platform/api/http');
  const ask = async (name: string, body: unknown) => {
    server.calls.push({ name, body });
    const answer = server.answers.get(name);
    await Promise.resolve();
    if (!answer) throw new ErpApiError(`Nothing answers ${name}`, 404);
    return answer(body as Readonly<Record<string, unknown>>);
  };
  return {
    ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
    erpRequest: async (path: string, options: { method?: string; body?: unknown } = {}) => {
      const short = path.replace('/api/v1/workflow/tenants/t1', '');
      return { data: await ask(`${options.method ?? 'GET'} ${short}`, options.body ?? {}) };
    },
    getEntity: (entity: string, id: string) => ask(`record ${entity} ${id}`, {}),
  };
});
vi.mock('@erp/hooks/automationSync', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/automationSync')>()),
  useAutomationChangeSync: (onEvent: typeof server.hear) => {
    server.hear = onEvent;
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !server.denied.has(permission),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({ userId: server.viewer }),
}));
vi.mock('@erp/hooks/useRefLabels', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useRefLabels')>()),
  useRefLabels: () => new Map(),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    meta,
    actions,
    children,
  }: {
    readonly title: string;
    readonly meta?: ReactNode;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{meta}</div>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { canvasGraphToBackend } from '../lib/graph';
import { WorkflowDesigner } from './WorkflowDesigner';

const node = (
  id: string,
  type: WorkflowNode['type'],
  data: Partial<WorkflowNodeData>,
): WorkflowNode => ({ id, type, position: { x: 0, y: 0 }, data: { title: id, ...data } });

const graphOf = (start: Partial<WorkflowNodeData>, message = 'Thank you') =>
  canvasGraphToBackend({
    nodes: [
      node('start', 'trigger', start),
      node('tell', 'action', {
        title: 'Tell the buyer',
        actionType: 'notify',
        params: { title: 'Order confirmed', message, notificationType: 'workflow' },
      }),
    ],
    edges: [{ id: 'e1', source: 'start', target: 'tell' }],
  });

const DOC: WorkflowDocument = {
  id: 'w1',
  name: 'Confirm orders',
  tags: [],
  enabled: false,
  updatedAt: 'v1',
  draftStatus: 'draft',
  publishedRevisionId: '',
  publishedRevisionNumber: 0,
  hasUnpublishedChanges: true,
  pendingRevisionId: '',
  canChange: true,
  issues: [],
  ...graphOf({ event: 'entity.created', entityType: 'SalesOrder' }),
};
const PUBLISHED = {
  updatedAt: 'v2',
  draftStatus: 'published',
  publishedRevisionId: 'r-3',
  publishedRevisionNumber: 3,
  hasUnpublishedChanges: false,
} as const;
const PENDING = { updatedAt: 'v2', pendingRevisionId: 'r-4' } as const;
const APPROVED = {
  updatedAt: 'v3',
  pendingRevisionId: '',
  publishedRevisionId: 'r-4',
  publishedRevisionNumber: 4,
  hasUnpublishedChanges: false,
} as const;
const contentOf = (message: string) => ({
  name: DOC.name,
  description: '',
  ...graphOf({ event: 'entity.created', entityType: 'SalesOrder' }, message),
});
const REVISIONS = [
  {
    id: 'r-4',
    revisionNumber: 4,
    status: 'pending_approval',
    changeSummary: 'Thank the buyer by name',
    submittedById: 'u-2',
    submittedByName: 'Mona Adel',
    createdAt: '2026-12-26T09:00:00Z',
    content: contentOf('Thank you, {{entity.customer_name}}'),
  },
  {
    id: 'r-3',
    revisionNumber: 3,
    status: 'published',
    changeSummary: 'Submit workflow for approval',
    submittedById: 'u-2',
    submittedByName: 'Mona Adel',
    createdAt: '2026-12-20T09:00:00Z',
    content: contentOf('Thank you'),
  },
];

const NOBODY_THERE = new ErpApiError('The workflow has problems', 422, 'validation_failed', {
  issues: [
    {
      nodeId: 'ask',
      severity: 'error',
      code: 'role_without_members',
      field: 'approverRole',
      message: 'nobody has the role "manager"',
      params: { role: 'manager' },
    },
  ],
});

const on = (name: string, answer: Answer) => server.answers.set(name, answer);
const callsOf = (name: string) =>
  server.calls.filter((call) => call.name === name).map(({ body }) => body);
const settled = () =>
  act(async () => {
    for (let turn = 0; turn < 10; turn += 1) await Promise.resolve();
  });
const press = async (name: string | RegExp, inside: HTMLElement = document.body) => {
  fireEvent.click(within(inside).getByRole('button', { name }));
  await settled();
};

/** What the settings of the workflow say of it: is it on, and which version. */
const runsNow = () =>
  screen.getByRole('complementary', { name: 'Workflow settings' }).querySelector('p')?.textContent;

const reloaded = vi.fn();
function Address() {
  const { search } = useLocation();
  return <output aria-label="Address">{search}</output>;
}
async function open(patch: Partial<WorkflowDocument> = {}, search = '') {
  render(
    <MemoryRouter initialEntries={[`/erp/workflow/canvas/w1${search}`]}>
      <WorkflowDesigner doc={{ ...DOC, ...patch }} onReload={reloaded} />
      <Address />
    </MemoryRouter>,
  );
  await settled();
}

beforeEach(() => {
  server.answers.clear();
  server.calls.length = 0;
  server.denied.clear();
  server.viewer = 'u-1';
  server.toast.mockClear();
  reloaded.mockClear();
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't1', companyId: 'c1' });
  resetErpResourcesForTests();
  on('GET /workflows/w1', () => DOC);
  on('GET /workflows/w1/revisions', () => ({ revisions: REVISIONS }));
});
afterEach(cleanup);

describe('publishing a workflow', () => {
  it('says that a published version does not run while the workflow is off, and turns it on', async () => {
    on('POST /workflows/w1/publish', () => ({
      workflow: { ...DOC, ...PUBLISHED },
      revision: { id: 'r-3', status: 'published', revisionNumber: 3 },
    }));
    on('PATCH /workflows/w1/enabled', () => ({ ...DOC, ...PUBLISHED, enabled: true }));
    await open();
    expect(runsNow()).toBe('Draft');
    await press('Publish');
    const notice = screen
      .getByText('Version 3 is published, but the workflow is turned off')
      .closest<HTMLElement>('[role="status"]')!;
    expect(notice).toBeTruthy();
    expect(server.toast).not.toHaveBeenCalled();
    await press('Turn it on', notice);
    expect(screen.queryByText(/but the workflow is turned off/)).toBeNull();
    expect(runsNow()).toBe('Version 3 runs');
    expect(server.toast).toHaveBeenCalledWith('The workflow is on and runs version 3.', 'success');
  });

  it('says that runs use the version when the workflow is on', async () => {
    on('POST /workflows/w1/publish', () => ({
      workflow: { ...DOC, ...PUBLISHED, enabled: true },
      revision: { id: 'r-3', status: 'published', revisionNumber: 3 },
    }));
    await open({ enabled: true });
    expect(runsNow()).toBe('Runs what is saved');
    await press('Publish');
    expect(screen.queryByText(/but the workflow is turned off/)).toBeNull();
    expect(server.toast).toHaveBeenCalledWith(
      'Version 3 is published. Runs use it from now on.',
      'success',
    );
  });

  it('saves what was typed before it publishes, and publishes nothing when that fails', async () => {
    await open();
    fireEvent.click(screen.getByRole('button', { name: /^Output/ }));
    on('PUT /workflows/w1', () => {
      throw new ErpApiError('Offline', 503);
    });
    await press('Publish');
    expect(callsOf('PUT /workflows/w1')).toHaveLength(1);
    expect(callsOf('POST /workflows/w1/publish')).toEqual([]);
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
  });

  it('publishes nothing when somebody else has saved the workflow since it was opened', async () => {
    on('POST /workflows/w1/publish', () => {
      throw new ErpApiError('workflow was updated by another session', 409, 'conflict');
    });
    await open({ updatedAt: '2026-12-27T09:00:00Z' });
    await press('Publish');
    expect(callsOf('POST /workflows/w1/publish')).toEqual([{ version: '2026-12-27T09:00:00Z' }]);
    expect(screen.getByText('Someone else saved this workflow since you opened it')).toBeTruthy();
    expect(screen.queryByText(/your unsaved changes here are discarded/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Publish' })).toHaveProperty('disabled', true);
    await press('Reload their version');
    expect(reloaded).toHaveBeenCalledTimes(1);
  });

  it('publishes the version it has just saved', async () => {
    on('PUT /workflows/w1', () => ({ ...DOC, updatedAt: 'v2' }));
    on('POST /workflows/w1/publish', () => ({ workflow: { ...DOC, ...PUBLISHED } }));
    await open();
    fireEvent.click(screen.getByRole('button', { name: /^Output/ }));
    await press('Publish');
    expect(
      server.calls
        .map(({ name }) => name)
        .filter((name) => /workflows\/w1(\/publish)?$/.test(name)),
    ).toEqual(['PUT /workflows/w1', 'POST /workflows/w1/publish']);
    expect(callsOf('POST /workflows/w1/publish')).toEqual([{ version: 'v2' }]);
  });

  it('leads to the step a refused version fails on', async () => {
    on('POST /workflows/w1/publish', () => {
      throw new ErpApiError('The workflow has problems', 422, 'validation_failed', {
        issues: [
          {
            nodeId: 'tell',
            severity: 'error',
            code: 'missing_required_input',
            field: 'message',
            message: 'required input "message" has no value and nothing is connected to it',
          },
        ],
      });
    });
    await open();
    await press('Publish');
    const settings = within(screen.getByRole('complementary', { name: 'Step settings' }));
    expect(settings.getByText('“Message” is still empty. The step needs it.')).toBeTruthy();
    expect(settings.getByLabelText('Name')).toHaveProperty('value', 'Tell the buyer');
    expect(server.toast).toHaveBeenCalledWith(
      'Could not publish the workflow. One issue needs attention.',
      'error',
    );
    // The list of the workflow names the step, and leads back to it.
    fireEvent.click(settings.getByRole('button', { name: 'Close the step settings' }));
    const listed = within(screen.getByRole('complementary', { name: 'Workflow settings' }));
    fireEvent.click(listed.getByRole('button', { name: /^Tell the buyer/ }));
    expect(screen.getByRole('complementary', { name: 'Step settings' })).toBeTruthy();
  });

  it('names the rule that is not published yet, and says where to publish it', async () => {
    on('GET /catalog', () => ({
      rules: [{ key: 'custom.gifts', title: 'Gifts for big orders', moduleEnabled: true }],
    }));
    on('POST /workflows/w1/publish', () => {
      throw new ErpApiError('The workflow has problems', 422, 'validation_failed', {
        issues: [
          {
            nodeId: 'ask',
            severity: 'error',
            code: 'invalid_node_setting',
            field: 'ruleKey',
            message:
              'custom rule "custom.gifts" must be published in Logic Studio before publishing this workflow',
          },
        ],
      });
    });
    await open(
      canvasGraphToBackend({
        nodes: [
          node('start', 'trigger', { event: 'entity.created', entityType: 'SalesOrder' }),
          node('ask', 'action', {
            actionType: 'business_rule',
            params: { ruleKey: 'custom.gifts' },
          }),
        ],
        edges: [{ id: 'e1', source: 'start', target: 'ask' }],
      }),
    );
    await press('Publish');
    const settings = within(screen.getByRole('complementary', { name: 'Step settings' }));
    expect(
      settings.getByText(/^“Gifts for big orders” is not published yet.*under Business rules/),
    ).toBeTruthy();
  });

  it('says that an approval has nobody to decide, which the server only finds in a run', async () => {
    on('PATCH /workflows/w1/enabled', () => ({ enabled: true, updatedAt: 'v3' }));
    await open(
      canvasGraphToBackend({
        nodes: [
          node('start', 'trigger', { event: 'entity.created', entityType: 'SalesOrder' }),
          node('ask', 'action', {
            title: 'Ask for approval',
            actionType: 'request_approval',
            params: { title: 'Approve the order', approverType: 'role' },
          }),
        ],
        edges: [{ id: 'e1', source: 'start', target: 'ask' }],
      }),
    );
    const settings = within(screen.getByRole('complementary', { name: 'Workflow settings' }));
    expect(settings.getByRole('button', { name: /^Ask for approval/ }).textContent).toBe(
      'Ask for approval“Role” is still empty. The step needs it.',
    );
    fireEvent.click(settings.getByRole('switch'));
    await settled();
    expect(server.toast.mock.calls.at(-1)?.[0]).toMatch(/One issue needs attention\.$/);
  });

  it('shows a refusal that names no step in the settings of the workflow', async () => {
    on('POST /workflows/w1/publish', () => {
      throw new ErpApiError('The workflow has problems', 422, 'validation_failed', {
        issues: [
          {
            severity: 'error',
            code: 'cycle',
            message: 'workflow contains a cycle: a step cannot lead back to itself',
          },
        ],
      });
    });
    await open();
    await press('Publish');
    const settings = within(screen.getByRole('complementary', { name: 'Workflow settings' }));
    expect(settings.getByText(/^The steps go round in a circle/)).toBeTruthy();
  });

  it('has no Publish for somebody who may only edit, and says who can', async () => {
    server.denied.add('workflowlogic:publish').add('config_revision:publish');
    await open();
    expect(screen.queryByRole('button', { name: 'Publish' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Save draft' })).toBeTruthy();
    expect(screen.getByText('Somebody else has to publish your changes')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy a link for them' })).toBeTruthy();
  });
});

describe('a version that waits for approval', () => {
  it('says that it is not live, who can approve it and where', async () => {
    on('GET /logic/approval-gate', () => ({ enabled: true }));
    on('POST /workflows/w1/publish', () => ({
      workflow: { ...DOC, ...PENDING },
      revision: { id: 'r-4', status: 'pending_approval', revisionNumber: 4 },
    }));
    await open();
    expect(screen.queryByRole('button', { name: 'Publish' })).toBeNull();
    await press('Send for approval');
    const notice = screen
      .getByText('Your version waits for approval')
      .closest<HTMLElement>('[role="status"]')!;
    expect(notice.textContent).toContain('an administrator, or a person whose role may approve');
    expect(screen.getByRole('button', { name: 'Send for approval' })).toHaveProperty(
      'disabled',
      true,
    );
    await press('See the version', notice);
    expect(screen.getByRole('status', { name: 'Address' }).textContent).toBe('?versions=1');
    const waiting = within(screen.getByRole('region', { name: 'Waits for approval' }));
    expect(waiting.getByText('Version 4 waits for approval')).toBeTruthy();
    expect(document.body.textContent).toContain('Mona Adel sent it');
    expect(document.body.textContent).toContain('“Thank the buyer by name”. ');
    // Nothing was said about the version before it.
    expect(screen.getByText(/^By Mona Adel/)).toBeTruthy();
  });

  it('shows whoever decides what it would change in what runs now', async () => {
    await open(PENDING, '?versions=1');
    const changes = screen.getByRole('list', { name: 'What would change' });
    const [only, ...others] = within(changes).getAllByRole('listitem');
    expect(others).toEqual([]);
    expect(only?.textContent).toContain('Tell the buyer · Message');
    expect(only?.textContent).toContain('Was: Thank you');
    expect(only?.textContent).toContain('Becomes: Thank you, ‹Customer name›');
    fireEvent.click(screen.getByRole('button', { name: 'What would change', expanded: true }));
    expect(screen.queryByRole('list', { name: 'What would change' })).toBeNull();
  });

  it('is shown whole when nothing runs yet, and as nothing new when it says the same', async () => {
    const [waiting, running] = REVISIONS;
    on('GET /workflows/w1/revisions', () => ({ revisions: [waiting] }));
    await open(PENDING, '?versions=1');
    expect(screen.getByText('Nothing runs yet. This is the whole workflow:')).toBeTruthy();
    const steps = within(screen.getByRole('list', { name: 'What would change' }));
    expect(steps.getAllByRole('listitem')).toHaveLength(2);
    cleanup();
    resetErpResourcesForTests();
    on('GET /workflows/w1/revisions', () => ({
      revisions: [{ ...waiting, content: running?.content }, running],
    }));
    await open(PENDING, '?versions=1');
    expect(screen.getByText('It does the same as what runs now.')).toBeTruthy();
  });

  it('is found by whoever opens the workflow later', async () => {
    await open(PENDING);
    await press('See the version');
    expect(screen.getByRole('status', { name: 'Address' }).textContent).toBe('?versions=1');
    expect(screen.getByRole('region', { name: 'Waits for approval' })).toBeTruthy();
    cleanup();
    await open();
    expect(screen.queryByRole('button', { name: 'See the version' })).toBeNull();
  });

  it('is approved from the link that was sent, and leaves the draft of this page alone', async () => {
    on('POST /workflows/w1/revisions/r-4/approve', () => ({ ...DOC, ...APPROVED, enabled: true }));
    on('PUT /workflows/w1', (body) => ({ ...DOC, ...APPROVED, ...body, updatedAt: 'v4' }));
    await open(PENDING, '?versions=1');
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Confirm big orders' } });
    await press('Approve');
    const confirm = screen.getByRole('alertdialog', { name: 'Approve version 4?' });
    expect(confirm.textContent).toContain('The draft stays as it is');
    expect(callsOf('POST /workflows/w1/revisions/r-4/approve')).toEqual([]);
    await press('Approve', confirm);
    expect(callsOf('POST /workflows/w1/revisions/r-4/approve')).toHaveLength(1);
    expect(screen.queryByRole('dialog', { name: 'Versions' })).toBeNull();
    expect(reloaded).not.toHaveBeenCalled();
    expect(screen.getByLabelText('Name')).toHaveProperty('value', 'Confirm big orders');
    expect(runsNow()).toContain('Version 4 runs');
    await press('Save draft');
    expect(callsOf('PUT /workflows/w1')).toEqual([
      expect.objectContaining({ name: 'Confirm big orders', version: 'v3' }),
    ]);
  });

  it('is shown anew after its approval when somebody saved the draft meanwhile', async () => {
    on('POST /workflows/w1/revisions/r-4/approve', () => ({
      ...DOC,
      ...APPROVED,
      name: 'Confirm small orders',
    }));
    await open(PENDING, '?versions=1');
    await press('Approve');
    await press('Approve', screen.getByRole('alertdialog'));
    expect(reloaded).toHaveBeenCalledTimes(1);
  });

  it('is taken back by the person who sent it, who is not asked to approve it', async () => {
    server.viewer = 'u-2';
    on('POST /workflows/w1/revisions/r-4/withdraw', () => ({}));
    await open(PENDING, '?versions=1');
    const waiting = within(screen.getByRole('region', { name: 'Waits for approval' }));
    expect(waiting.getByText(/^You sent it/)).toBeTruthy();
    expect(waiting.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(waiting.queryByRole('button', { name: /^Send it back/ })).toBeNull();
    expect(waiting.getByRole('button', { name: 'Copy a link for them' })).toBeTruthy();
    await press('Take it back');
    const confirm = screen.getByRole('alertdialog', { name: 'Take version 4 back?' });
    expect(confirm.textContent).toContain('The draft stays as it is');
    await press('Take it back', confirm);
    expect(callsOf('POST /workflows/w1/revisions/r-4/withdraw')).toEqual([{}]);
    expect(server.toast).toHaveBeenCalledWith(
      'Version 4 is taken back. The draft stays as it is.',
      'success',
    );
    expect(reloaded).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Publish', hidden: true })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('is told apart later from one that was sent back', async () => {
    on('GET /workflows/w1/revisions', () => ({
      revisions: REVISIONS.map((revision, index) => ({
        ...revision,
        status: 'rejected',
        rejectedById: index === 0 ? 'u-2' : 'u-1',
      })),
    }));
    await open({}, '?versions=1');
    const [taken, sent] = within(screen.getByRole('list', { name: 'Versions' })).getAllByRole(
      'listitem',
    );
    expect(taken?.textContent).toContain('Taken back');
    expect(sent?.textContent).toContain('Sent back');
  });

  it('is sent back with the reason, and can then be published again', async () => {
    on('POST /workflows/w1/revisions/r-4/reject', () => ({}));
    await open(PENDING, '?versions=1');
    await press('Send it back…');
    fireEvent.change(screen.getByLabelText('Why it goes back'), {
      target: { value: ' Say thank you first ' },
    });
    await press('Send it back');
    expect(callsOf('POST /workflows/w1/revisions/r-4/reject')).toEqual([
      { reason: 'Say thank you first' },
    ]);
    expect(reloaded).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Publish', hidden: true })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('says why the person who sent it cannot approve it', async () => {
    on('POST /workflows/w1/revisions/r-4/approve', () => {
      throw new ErpApiError('forbidden', 403);
    });
    await open(PENDING, '?versions=1');
    await press('Approve');
    await press('Approve', screen.getByRole('alertdialog'));
    expect(server.toast).toHaveBeenCalledWith(
      expect.stringContaining('Whoever sent it cannot approve it'),
      'error',
    );
    expect(reloaded).not.toHaveBeenCalled();
  });

  it('says in plain words what keeps a waiting version from running', async () => {
    on('POST /workflows/w1/revisions/r-4/approve', () => {
      throw NOBODY_THERE;
    });
    await open(PENDING, '?versions=1');
    await press('Approve');
    await press('Approve', screen.getByRole('alertdialog'));
    expect(server.toast).toHaveBeenCalledWith(
      expect.stringMatching(
        /^Version 4 cannot run as it is\. Nobody in your company has the role Manager/,
      ),
      'error',
    );
    expect(screen.getByRole('region', { name: 'Waits for approval', hidden: true })).toBeTruthy();
    expect(reloaded).not.toHaveBeenCalled();
  });

  it('offers no decision to somebody whose role cannot take it', async () => {
    server.denied.add('workflowlogic:approve').add('config_revision:approve');
    await open(PENDING, '?versions=1');
    const waiting = within(screen.getByRole('region', { name: 'Waits for approval' }));
    expect(waiting.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(waiting.getByRole('button', { name: 'Copy a link for them' })).toBeTruthy();
  });
});

describe('a version somebody else decides about', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const decide = async (patch: Partial<WorkflowDocument>, event: { kind: string; id?: string }) => {
    on('GET /workflows/w1', () => ({ ...DOC, ...PENDING, ...patch }));
    act(() => server.hear?.(event));
    await act(() => vi.advanceTimersByTimeAsync(1500));
    await settled();
  };
  it('shows what runs now once it is approved', async () => {
    await open(PENDING);
    await decide({ ...APPROVED, enabled: true }, { kind: 'workflow', id: 'w1' });
    expect(server.toast).toHaveBeenCalledWith(
      'Version 4 was approved. Runs use it from now on.',
      'success',
    );
    expect(reloaded).not.toHaveBeenCalled();
    expect(runsNow()).toContain('Version 4 runs');
  });

  it('shows the draft somebody saved meanwhile', async () => {
    await open(PENDING);
    await decide({ ...APPROVED, name: 'Confirm small orders' }, { kind: 'workflow', id: 'w1' });
    expect(reloaded).toHaveBeenCalledTimes(1);
  });

  it('says that an approved version does not run while the workflow is off', async () => {
    await open(PENDING);
    await decide({ ...APPROVED, enabled: false }, { kind: 'module' });
    expect(server.toast).toHaveBeenCalledWith(
      'Version 4 was approved. Nothing starts the workflow until you turn it on.',
      'warn',
    );
  });

  it('keeps what was typed here, which can still be saved', async () => {
    on('PUT /workflows/w1', (body) => ({ ...DOC, ...APPROVED, ...body, updatedAt: 'v4' }));
    await open(PENDING);
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Confirm big orders' } });
    await decide({ ...APPROVED, enabled: true }, { kind: 'workflow', id: 'w1' });
    expect(reloaded).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Reload their version' })).toBeNull();
    await press('Save draft');
    expect(callsOf('PUT /workflows/w1')).toEqual([
      expect.objectContaining({ name: 'Confirm big orders', version: 'v3' }),
    ]);
  });

  it('says that what was typed here can no longer be saved once somebody saved the draft', async () => {
    await open(PENDING);
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Confirm big orders' } });
    await decide(
      { ...APPROVED, enabled: true, name: 'Confirm small orders' },
      { kind: 'workflow', id: 'w1' },
    );
    expect(reloaded).not.toHaveBeenCalled();
    expect(screen.getByLabelText('Name')).toHaveProperty('value', 'Confirm big orders');
    expect(screen.getByRole('button', { name: 'Reload their version' })).toBeTruthy();
    expect(screen.getByText(/your unsaved changes here are discarded\.$/)).toBeTruthy();
    expect(runsNow()).toContain('Version 4 runs');
  });

  it('can be published again once it was sent back, and leads to the reason', async () => {
    await open(PENDING);
    await decide({ pendingRevisionId: '' }, { kind: 'workflow', id: 'w1' });
    expect(server.toast).toHaveBeenCalledWith(
      'The version that waited for approval went back to whoever sent it.',
      'warn',
      expect.objectContaining({ label: 'See why' }),
    );
    expect(reloaded).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Publish' })).toHaveProperty('disabled', false);
    act(() => server.toast.mock.lastCall?.[2]?.onClick());
    expect(screen.getByRole('dialog', { name: 'Versions' })).toBeTruthy();
  });

  it('takes the time of the server in another time zone for the version it is', async () => {
    await open({ ...PENDING, updatedAt: '2026-12-27T09:00:00.25Z' });
    await decide(
      { pendingRevisionId: '', updatedAt: '2026-12-27T11:00:00.25+02:00' },
      { kind: 'workflow', id: 'w1' },
    );
    expect(server.toast).toHaveBeenCalledTimes(1);
    expect(screen.queryByText(/^Someone else saved this workflow/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Publish' })).toHaveProperty('disabled', false);
  });

  it('stays as it is while the version waits, and for changes of other workflows', async () => {
    await open(PENDING);
    await decide({}, { kind: 'workflow', id: 'w1' });
    expect(callsOf('GET /workflows/w1')).toHaveLength(1);
    await decide({}, { kind: 'workflow', id: 'w2' });
    await decide({}, { kind: 'logic', id: 'w1' });
    expect(callsOf('GET /workflows/w1')).toHaveLength(1);
    expect(server.toast).not.toHaveBeenCalled();
    expect(reloaded).not.toHaveBeenCalled();
  });

  it('is not told twice when it was decided on this page', async () => {
    on('POST /workflows/w1/revisions/r-4/reject', () => ({}));
    await open(PENDING, '?versions=1');
    await press('Send it back…');
    on('GET /workflows/w1', () => ({ ...DOC, updatedAt: 'v2' }));
    act(() => server.hear?.({ kind: 'workflow', id: 'w1' }));
    await press('Send it back');
    await act(() => vi.advanceTimersByTimeAsync(1500));
    expect(callsOf('GET /workflows/w1')).toHaveLength(0);
    expect(server.toast).toHaveBeenCalledTimes(1);
  });
});

describe('going back to an earlier version', () => {
  it('finds earlier versions, compares with the published version and keeps approval separate', async () => {
    on('GET /workflows/w1/revisions', () => ({
      revisions: [
        ...REVISIONS,
        {
          id: 'r-2',
          revisionNumber: 2,
          status: 'superseded',
          changeSummary: 'Original message',
          submittedByName: 'Ada',
          content: contentOf('Welcome'),
        },
      ],
    }));
    await open(PENDING, '?versions=1');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search versions' }), {
      target: { value: 'Ada original' },
    });
    expect(screen.queryByText('Version 3')).toBeNull();
    expect(screen.getByText('Version 2')).toBeTruthy();
    expect(screen.getByText('Version 4 waits for approval')).toBeTruthy();
    await press('Compare version 2');
    const preview = screen.getByRole('region', { name: 'Version 2 compared with version 3' });
    expect(preview.textContent).toContain('Welcome');
    expect(preview.textContent).toContain('Thank you');
    fireEvent.change(screen.getByRole('combobox', { name: 'Version status' }), {
      target: { value: 'published' },
    });
    expect(screen.getByText('No matching versions')).toBeTruthy();
    expect(screen.queryByRole('region', { name: 'Version 2 compared with version 3' })).toBeNull();
    await press('Clear filters');
    expect(screen.getByText('Version 3')).toBeTruthy();
    expect(callsOf('POST /workflows/w1/revisions/r-2/restore-draft')).toHaveLength(0);
  });

  it('does not offer to restore a version without a usable revision ID', async () => {
    on('GET /workflows/w1/revisions', () => ({ revisions: [{ ...REVISIONS[1], id: '' }] }));
    await open({}, '?versions=1');
    expect(screen.queryByRole('button', { name: 'Restore' })).toBeNull();
  });

  const restore = async () => {
    await open(PENDING, '?versions=1');
    await press('Restore');
    await press('Restore version', screen.getByRole('alertdialog', { name: 'Restore version 3?' }));
  };

  it('puts it in the draft that was opened, and reloads the designer', async () => {
    on('POST /workflows/w1/revisions/r-3/restore-draft', () => ({ ...DOC, updatedAt: 'v3' }));
    await restore();
    expect(callsOf('POST /workflows/w1/revisions/r-3/restore-draft')).toEqual([{ version: 'v2' }]);
    expect(server.toast).toHaveBeenCalledWith(
      'Version 3 is in the draft. Publish it to run it.',
      'success',
    );
    expect(reloaded).toHaveBeenCalledTimes(1);
  });

  it('says in plain words why it cannot come back', async () => {
    on('POST /workflows/w1/revisions/r-3/restore-draft', () => {
      throw NOBODY_THERE;
    });
    await restore();
    expect(server.toast).toHaveBeenCalledWith(
      expect.stringMatching(
        /^Could not restore this version\. Nobody in your company has the role Manager/,
      ),
      'error',
    );
    expect(reloaded).not.toHaveBeenCalled();
  });
});

describe('trying a workflow', () => {
  it('can locate a waiting step and refresh a stale test run without starting another', async () => {
    on('POST /workflows/w1/execute/dev', () => ({ id: 'run-1', status: 'submitted' }));
    on('GET /executions/run-1', () => ({
      id: 'run-1',
      status: 'waiting',
      nodeExecutions: [{ nodeId: 'tell', status: 'waiting' }],
    }));
    await open(graphOf({ event: 'manual' }));
    await press('Test run');
    const panel = screen.getByRole('region', { name: 'Test run' });
    expect(within(panel).getByRole('button', { name: 'Copy test run ID' })).toBeTruthy();
    await press('Show waiting step', panel);
    expect(screen.getByRole('complementary', { name: 'Step settings' })).toBeTruthy();
    on('GET /executions/run-1', () => {
      throw new ErpApiError('Offline', 503);
    });
    await press('Refresh test run', panel);
    expect(within(panel).getByRole('alert').textContent).toContain('Offline');
    expect(within(panel).getByText('Waiting')).toBeTruthy();
    on('GET /executions/run-1', () => {
      throw new ErpApiError('Forbidden', 403);
    });
    await press('Refresh test run', panel);
    expect(within(panel).queryByText('Waiting')).toBeNull();
    expect(within(panel).queryByRole('button', { name: 'Copy test run ID' })).toBeNull();
    expect(callsOf('POST /workflows/w1/execute/dev')).toHaveLength(1);
  });

  it('asks for a record and starts as if the event had happened to it', async () => {
    on('record SalesOrder so-1', () => ({ id: 'so-1', status: 'draft', total: '12.50' }));
    on('POST /workflows/w1/execute/dev', () => ({ id: 'run-1', status: 'running' }));
    on('GET /executions/run-1', () => ({ id: 'run-1', workflowId: 'w1', status: 'success' }));
    await open();
    await press('Test run');
    const sheet = screen.getByRole('dialog', { name: 'Try it on a record' });
    expect(sheet.textContent).toContain('messages are sent and records change');
    expect(within(sheet).getByRole('button', { name: 'Test run' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.change(within(sheet).getByLabelText('Sales order'), { target: { value: 'so-1' } });
    await press('Test run', sheet);
    expect(callsOf('POST /workflows/w1/execute/dev')).toEqual([
      {
        parameters: {
          _test_trigger: {
            kind: 'erp_event',
            eventType: 'entity.created',
            entityId: 'so-1',
            payload: expect.objectContaining({ total: '12.50', entity_type: 'SalesOrder' }),
          },
        },
      },
    ]);
    expect(screen.queryByRole('dialog', { name: 'Try it on a record' })).toBeNull();
  });

  it('runs without a record where nobody can choose one, and says what that means', async () => {
    on('GET /catalog', () => ({
      entities: [{ type: 'Invitation', module: 'invitations', readable: false, announced: true }],
    }));
    on('POST /workflows/w1/execute/dev', () => ({ id: 'run-1', status: 'running' }));
    await open(graphOf({ event: 'entity.created', entityType: 'Invitation' }));
    await press('Test run');
    const sheet = screen.getByRole('dialog', { name: 'Try it without a record' });
    expect(sheet.textContent).toContain(
      'Invitations cannot be chosen here, so the steps run without one',
    );
    expect(within(sheet).queryByLabelText('Invitation')).toBeNull();
    expect(within(sheet).queryByRole('button', { name: /^Without/ })).toBeNull();
    await press('Test run', sheet);
    expect(callsOf('POST /workflows/w1/execute/dev')).toEqual([{}]);
  });

  it('starts at once when the workflow is about no record', async () => {
    on('POST /workflows/w1/execute/dev', () => ({ id: 'run-1', status: 'running' }));
    await open(graphOf({ event: 'manual' }));
    await press('Test run');
    expect(callsOf('POST /workflows/w1/execute/dev')).toHaveLength(1);
  });
});

describe('opening the designer from a link', () => {
  it('shows the settings of the step the link names', async () => {
    await open({}, '?step=tell');
    const settings = within(screen.getByRole('complementary', { name: 'Step settings' }));
    expect(settings.getByLabelText('Name')).toHaveProperty('value', 'Tell the buyer');
  });
});

describe('a workflow another system calls', () => {
  it('is saved before it gets its signing secret, which belongs to what is stored', async () => {
    on('PUT /workflows/w1', (body) => ({ ...DOC, ...body, updatedAt: 'v2' }));
    on('POST /workflows/w1/webhook-secret', () => ({ secret: 'whsec_9' }));
    await open({}, '?step=start');
    fireEvent.change(screen.getByLabelText('Starts'), { target: { value: 'webhook' } });
    await press('Save and make a signing secret…');
    await press('Save and make it');
    expect(server.calls.map(({ name }) => name).filter((name) => !name.startsWith('GET'))).toEqual([
      'PUT /workflows/w1',
      'POST /workflows/w1/webhook-secret',
    ]);
    expect(screen.getByText('whsec_9')).toBeTruthy();
  });
});

describe('a workflow somebody starts for a record', () => {
  it('keeps the kind of record with the workflow while people start it', async () => {
    on('PUT /workflows/w1', (body) => ({ ...DOC, ...body, updatedAt: 'v2' }));
    await open(
      { ...graphOf({ event: 'manual' }), tags: ['vip', 'entity:SalesOrder'] },
      '?step=start',
    );
    expect(screen.getByLabelText('For which kind of record')).toHaveProperty('value', 'SalesOrder');
    fireEvent.change(screen.getByLabelText('Starts'), { target: { value: 'schedule' } });
    await press('Save draft');
    // It is about no kind of record any more; the other tags stay.
    expect(callsOf('PUT /workflows/w1')).toEqual([
      expect.objectContaining({ tags: ['vip'], version: 'v1' }),
    ]);
  });
});
