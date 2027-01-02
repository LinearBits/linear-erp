// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import type { NodeChange } from '@xyflow/react';
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowNode } from '../lib/types';
import type { WorkflowDocument } from '../lib/workflowApi';

const mocks = vi.hoisted(() => ({
  crash: false,
  nodes: [] as readonly WorkflowNode[],
  onNodesChange: undefined as ((changes: NodeChange<WorkflowNode>[]) => void) | undefined,
  announce: vi.fn(),
  toastActions: [] as (() => void)[],
  saveWorkflow: vi.fn(),
  setWorkflowEnabled: vi.fn(),
  startTestRun: vi.fn(),
  reportCrash: vi.fn(),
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
    onNodesChange,
    'aria-label': label,
  }: {
    readonly nodes: readonly WorkflowNode[];
    readonly children?: ReactNode;
    readonly onNodesChange?: (changes: NodeChange<WorkflowNode>[]) => void;
    readonly 'aria-label'?: string;
  }) => {
    if (mocks.crash) throw new Error('The canvas broke');
    mocks.nodes = nodes;
    mocks.onNodesChange = onNodesChange;
    return (
      <div role="application" aria-label={label}>
        <ul aria-label="Steps on the canvas">
          {nodes.map((node) => (
            <li key={node.id}>{node.data.title || node.type}</li>
          ))}
        </ul>
        {children}
      </div>
    );
  },
  Controls: () => null,
  MiniMap: () => null,
  Panel: ({ children }: { readonly children?: ReactNode }) => <div>{children}</div>,
  useReactFlow: () => mocks.flow,
}));
vi.mock('@erp/components/workflowCanvas/canvasDotGrid', () => ({
  CanvasDotBackground: () => null,
}));
vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: mocks.reportCrash }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@linearbits/sdk/ui')>();
  return {
    ...actual,
    announce: mocks.announce,
    // The real toasts, with each toast's action kept for the test to press.
    useToast: () => {
      const toast = actual.useToast();
      const push: typeof toast.push = (...args) => {
        const action = args[2];
        if (action) mocks.toastActions.push(action.onClick);
        return toast.push(...args);
      };
      return { ...toast, push };
    },
  };
});
vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  saveWorkflow: mocks.saveWorkflow,
  setWorkflowEnabled: mocks.setWorkflowEnabled,
}));
vi.mock('../lib/runs', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/runs')>()),
  startTestRun: mocks.startTestRun,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpSession: () => ({ status: 'idle', epoch: 0 }),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({ useErpViewer: () => ({}) }));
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

import { usePageShortcuts } from '@erp/components/pageKeys';
import { ErpApiError } from '@erp-platform/api/http';
import { canvasGraphToBackend, createWorkflowNode } from '../lib/graph';
import { WorkflowDesigner } from './WorkflowDesigner';
import { useTestRun } from './useTestRun';

const DOC: WorkflowDocument = {
  id: 'w1',
  name: 'Invoice reminders',
  tags: [],
  enabled: false,
  updatedAt: '2026-11-30T09:00:00.000000Z',
  draftStatus: 'draft',
  publishedRevisionId: '',
  publishedRevisionNumber: 0,
  hasUnpublishedChanges: true,
  pendingRevisionId: '',
  canChange: true,
  issues: [],
  ...canvasGraphToBackend({ nodes: [createWorkflowNode('trigger', { x: 0, y: 0 })], edges: [] }),
};

function renderDesigner() {
  render(
    <MemoryRouter initialEntries={['/erp/workflow/canvas/w1']}>
      <WorkflowDesigner doc={DOC} onReload={() => undefined} />
    </MemoryRouter>,
  );
}

const palette = () => within(screen.getByRole('complementary', { name: 'Step palette' }));
const nextTask = () => new Promise((resolve) => window.setTimeout(resolve, 0));

afterEach(() => {
  cleanup();
  mocks.crash = false;
  mocks.nodes = [];
  mocks.toastActions = [];
  mocks.onNodesChange = undefined;
  mocks.announce.mockClear();
  mocks.saveWorkflow.mockReset();
  mocks.startTestRun.mockReset();
  mocks.reportCrash.mockClear();
});

describe('WorkflowDesigner', () => {
  it('starts a test only once when two events arrive before the save resolves', async () => {
    const { result } = renderHook(() => useTestRun('w1'));
    const prepare = vi.fn(async () => true);
    mocks.startTestRun.mockResolvedValue({ id: 'run-1' });
    await act(async () => {
      await Promise.all([result.current.start(prepare), result.current.start(prepare)]);
    });
    expect(prepare).toHaveBeenCalledOnce();
    expect(mocks.startTestRun).toHaveBeenCalledOnce();
  });

  it('adds a step from the palette, announces it, and saves with the version it opened', async () => {
    renderDesigner();
    const save = screen.getByRole('button', { name: 'Save draft' });
    expect(save).toHaveProperty('disabled', true);
    expect(screen.getByText('All changes saved')).toBeTruthy();

    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    expect(mocks.announce).toHaveBeenCalledWith('Output added after Start.');
    expect(screen.getByRole('list', { name: 'Steps on the canvas' }).textContent).toContain(
      'Output',
    );
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
    expect(screen.getByRole('complementary', { name: 'Step settings' })).toBeTruthy();

    let answer: (doc: WorkflowDocument) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((resolve) => {
        answer = resolve;
      }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    expect(screen.getByRole('button', { name: /Saving/ }).getAttribute('aria-busy')).toBe('true');
    expect(mocks.saveWorkflow).toHaveBeenCalledWith(
      'w1',
      expect.objectContaining({ name: 'Invoice reminders', version: DOC.updatedAt }),
    );
    const [start, output] = mocks.nodes;
    expect(mocks.saveWorkflow.mock.calls[0]?.[1]).toMatchObject({
      edges: [{ source: start?.id, target: output?.id }],
    });
    await act(async () => {
      answer({ ...DOC, updatedAt: '2026-11-30T09:05:00.000000Z' });
    });
    expect(screen.getByText('All changes saved')).toBeTruthy();
  });

  it('keeps what was typed while a save was in flight, still unsaved', async () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    let answer: (doc: WorkflowDocument) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((resolve) => {
        answer = resolve;
      }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    const settings = within(screen.getByRole('complementary', { name: 'Step settings' }));
    fireEvent.change(settings.getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Final answer' },
    });
    const sent = mocks.saveWorkflow.mock.calls[0]?.[1] as Pick<WorkflowDocument, 'nodes' | 'edges'>;
    await act(async () => {
      answer({
        ...DOC,
        nodes: sent.nodes,
        edges: sent.edges,
        updatedAt: '2026-11-30T09:05:00.000000Z',
      });
    });
    expect(settings.getByRole('textbox', { name: 'Name' })).toHaveProperty('value', 'Final answer');
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Save draft' })).toHaveProperty('disabled', false);
  });

  it('keeps Test run focused and busy while the run starts', async () => {
    mocks.startTestRun.mockReturnValue(new Promise(() => undefined));
    renderDesigner();
    const test = screen.getByRole('button', { name: 'Test run' });
    test.focus();
    await act(async () => {
      fireEvent.click(test);
    });
    expect(mocks.startTestRun).toHaveBeenCalledWith('w1');
    const starting = screen.getByRole('button', { name: /Starting/ });
    expect(starting.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(starting);
    expect(mocks.saveWorkflow).not.toHaveBeenCalled();
  });

  it('keeps Save and test focused and busy while it saves first', async () => {
    let answer: (doc: WorkflowDocument) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((resolve) => {
        answer = resolve;
      }),
    );
    mocks.startTestRun.mockReturnValue(new Promise(() => undefined));
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const test = screen.getByRole('button', { name: 'Save and test' });
    test.focus();
    await act(async () => {
      fireEvent.click(test);
    });
    expect(mocks.saveWorkflow).toHaveBeenCalledTimes(1);
    const busy = screen.getByRole('button', { name: /Starting/ });
    expect(busy.hasAttribute('disabled')).toBe(false);
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(busy);
    await act(async () => {
      answer({ ...DOC, updatedAt: '2026-11-30T09:05:00.000000Z' });
    });
    expect(mocks.startTestRun).toHaveBeenCalledWith('w1');
    expect(document.activeElement).toBe(screen.getByRole('button', { name: /Starting/ }));
  });

  it('keeps Save focused and busy while it saves, and on Save again when the save fails', async () => {
    let fail: (err: Error) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((_, reject) => {
        fail = reject;
      }),
    );
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const save = screen.getByRole('button', { name: 'Save draft' });
    save.focus();
    await act(async () => {
      fireEvent.click(save);
    });
    const busy = screen.getByRole('button', { name: /Saving/ });
    expect(busy.hasAttribute('disabled')).toBe(false);
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(busy);
    await act(async () => {
      fail(new Error('Offline'));
    });
    const again = screen.getByRole('button', { name: 'Save draft' });
    expect(again.hasAttribute('disabled')).toBe(false);
    expect(document.activeElement).toBe(again);
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
  });

  it('hands focus from the disabled Save to Reload their version when another save overtook it', async () => {
    let fail: (err: Error) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((_, reject) => {
        fail = reject;
      }),
    );
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const save = screen.getByRole('button', { name: 'Save draft' });
    save.focus();
    await act(async () => {
      fireEvent.click(save);
    });
    await act(async () => {
      fail(new ErpApiError('The workflow changed since you opened it.', 409));
    });
    expect(screen.getByRole('button', { name: 'Save draft' }).hasAttribute('disabled')).toBe(true);
    expect(document.activeElement).toBe(
      screen.getByRole('button', { name: 'Reload their version' }),
    );
  });

  it('switches the workflow on after a save in flight, on the version that save made', async () => {
    let finish: (doc: WorkflowDocument) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((resolve) => {
        finish = resolve;
      }),
    );
    mocks.setWorkflowEnabled.mockResolvedValue({ enabled: true, updatedAt: 'v3', issues: [] });
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('switch', { name: 'The workflow runs by itself' }));
    });
    expect(mocks.setWorkflowEnabled).not.toHaveBeenCalled();
    const sent = mocks.saveWorkflow.mock.calls[0]?.[1] as Pick<WorkflowDocument, 'nodes' | 'edges'>;
    await act(async () => {
      finish({ ...DOC, ...sent, updatedAt: 'v2' });
    });
    expect(mocks.setWorkflowEnabled).toHaveBeenCalledWith('w1', true, 'v2');
    expect(screen.queryByRole('button', { name: 'Reload their version' })).toBeNull();
  });

  it('flags the step the server refused and keeps the change unsaved', async () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const output = mocks.nodes.find((n) => n.type === 'output');
    mocks.saveWorkflow.mockRejectedValue(
      new ErpApiError('Result is not a valid object', 422, 'validation_failed', {
        issues: [{ nodeId: output?.id, severity: 'error', code: 'x', message: 'Result is bad' }],
      }),
    );
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    });
    expect(screen.getByText('Result is bad')).toBeTruthy();
    expect(mocks.nodes.find((n) => n.id === output?.id)?.selected).toBe(true);
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
  });

  it('leaves focus the viewer moved elsewhere when the conflict notice appears', async () => {
    let fail: (err: Error) => void = () => undefined;
    mocks.saveWorkflow.mockReturnValue(
      new Promise<WorkflowDocument>((_, reject) => {
        fail = reject;
      }),
    );
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save draft' }));
    });
    const versions = screen.getByRole('button', { name: 'Versions' });
    versions.focus();
    await act(async () => {
      fail(new ErpApiError('The workflow changed since you opened it.', 409));
    });
    expect(screen.getByRole('button', { name: 'Reload their version' })).toBeTruthy();
    expect(document.activeElement).toBe(versions);
  });

  it('opens its own shortcuts on ?, which the ERP sheet deciding after every listener leaves', async () => {
    const erpSheet = vi.fn();
    const erpKey = (event: KeyboardEvent) => {
      if (event.key !== '?') return;
      window.setTimeout(() => {
        if (!event.defaultPrevented) erpSheet();
      });
    };
    window.addEventListener('keydown', erpKey);
    try {
      renderDesigner();
      const listed = renderHook(() => usePageShortcuts());
      expect(listed.result.current).toContainEqual({
        key: '?',
        label: 'Show the designer shortcuts',
      });
      fireEvent.keyDown(document.body, { key: '?' });
      expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeTruthy();
      await act(nextTask);
      expect(erpSheet).not.toHaveBeenCalled();
    } finally {
      window.removeEventListener('keydown', erpKey);
    }
  });

  it('lands on the canvas, marked for a focus ring, once a deleted step leaves', async () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const added = mocks.nodes.at(-1);
    expect(added).toBeDefined();
    act(() => {
      mocks.onNodesChange?.([{ type: 'remove', id: added?.id ?? '' }]);
    });
    await act(nextTask);
    const wrapper = screen
      .getByRole('application', { name: 'Workflow canvas' })
      .closest<HTMLElement>('[tabindex="-1"]');
    expect(wrapper).not.toBeNull();
    expect(document.activeElement).toBe(wrapper);
    expect(wrapper?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('undoes a step deleted from the keyboard, not the change before it', async () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const steps = () => screen.getByRole('list', { name: 'Steps on the canvas' }).textContent;
    const added = mocks.nodes.at(-1);
    act(() => {
      mocks.onNodesChange?.([{ type: 'remove', id: added?.id ?? '' }]);
    });
    await act(nextTask);
    expect(steps()).not.toContain('Output');
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(steps()).toContain('Output');
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(steps()).not.toContain('Output');
  });

  it('keeps Undo and Redo in step with the Undo of a delete toast', async () => {
    renderDesigner();
    const steps = () => screen.getByRole('list', { name: 'Steps on the canvas' }).textContent;
    const remove = async (id: string | undefined) => {
      act(() => {
        mocks.onNodesChange?.([{ type: 'remove', id: id ?? '' }]);
      });
      await act(nextTask);
    };
    const toastUndo = () => act(() => mocks.toastActions.at(-1)?.());
    const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const output = mocks.nodes.at(-1)?.id;
    await remove(output);
    expect(steps()).not.toContain('Output');

    // The toast's Undo is the undo of the delete: Undo next takes the step
    // away as the change before it (adding it), and Redo walks forward again.
    toastUndo();
    expect(steps()).toContain('Output');
    press('Undo');
    expect(steps()).not.toContain('Output');
    press('Redo');
    expect(steps()).toContain('Output');
    press('Redo');
    expect(steps()).not.toContain('Output');
    expect(screen.getByRole('button', { name: 'Redo' })).toHaveProperty('disabled', true);

    // After another change the toast puts the step back as a change of its
    // own: Undo takes it away again and keeps the later change.
    press('Undo');
    await remove(output);
    fireEvent.click(palette().getByRole('button', { name: /^Delay/ }));
    expect(steps()).toContain('Delay');
    toastUndo();
    expect(steps()).toContain('Output');
    press('Undo');
    expect(steps()).not.toContain('Output');
    expect(steps()).toContain('Delay');
  });

  it('undoes a drag back to where the step was picked up', () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const id = mocks.nodes.at(-1)?.id ?? '';
    const start = mocks.nodes.at(-1)?.position;
    const drag = (x: number, dragging: boolean) =>
      act(() => {
        mocks.onNodesChange?.([{ type: 'position', id, position: { x, y: 40 }, dragging }]);
      });
    drag(300, true);
    drag(500, true);
    drag(500, false);
    expect(mocks.nodes.at(-1)?.position).toEqual({ x: 500, y: 40 });
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(mocks.nodes.at(-1)?.position).toEqual(start);
    fireEvent.click(screen.getByRole('button', { name: 'Redo' }));
    expect(mocks.nodes.at(-1)?.position).toEqual({ x: 500, y: 40 });
  });

  it('undoes what was typed in the inspector as one step', () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Output/ }));
    const name = () =>
      within(screen.getByRole('complementary', { name: 'Step settings' })).getByRole('textbox', {
        name: 'Name',
      });
    const before = (name() as HTMLInputElement).value;
    fireEvent.change(name(), { target: { value: 'Final' } });
    fireEvent.change(name(), { target: { value: 'Final answer' } });
    expect(name()).toHaveProperty('value', 'Final answer');
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(name()).toHaveProperty('value', before);
    expect(screen.getByRole('list', { name: 'Steps on the canvas' }).textContent).toContain(
      'Output',
    );
  });

  it('tidies the steps and announces it', async () => {
    renderDesigner();
    fireEvent.click(palette().getByRole('button', { name: /^Delay/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Tidy up' }));
    await waitFor(() => expect(mocks.announce).toHaveBeenCalledWith('Steps tidied up.'));
  });

  it('keeps a canvas crash inside its panel, with the header still working', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    mocks.crash = true;
    renderDesigner();
    expect(screen.getByText('Could not show the workflow canvas.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Versions' })).toBeTruthy();
    expect(mocks.reportCrash).toHaveBeenCalled();
    vi.mocked(console.error).mockRestore();
  });
});
