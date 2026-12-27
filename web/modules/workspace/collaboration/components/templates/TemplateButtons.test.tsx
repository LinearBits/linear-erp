// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';

const getEntity = vi.fn();
const listEntities = vi.fn();
const push = vi.fn();
vi.mock('@erp-platform/api/client', () => ({
  createEntity: vi.fn(),
  getEntity: (...args: unknown[]) => getEntity(...args) as unknown,
  listEntities: (...args: unknown[]) => listEntities(...args) as unknown,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key ? { items: [], total: 0 } : undefined,
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ name: 'Corner Store', currency: 'USD' }),
  useErpBootstrap: () => ({ data: undefined }),
}));
vi.mock('@erp/components/RefPicker', () => ({ RefPicker: () => null }));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<object>()),
  useToast: () => ({ push }),
}));

import { SaveAsTemplateButton, TaskFromTemplateButton } from './TemplateButtons';

afterEach(() => {
  cleanup();
  resetTemplateLibrariesForTests();
  localStorage.clear();
  getEntity.mockReset();
  listEntities.mockReset();
  push.mockReset();
});

const saved = (surface: string) => templateLibrary('erp', surface).getState().items;

describe('Save as template', () => {
  it('reads a project with its tasks and keeps it as a plan', async () => {
    getEntity.mockResolvedValue({
      id: 'p1',
      name: 'Northwind website',
      client_name: 'Northwind Trading',
      start_date: '2026-03-01',
      end_date: '2026-03-31',
    });
    listEntities.mockImplementation(
      (_entity: string, params: { filter: Record<string, unknown> }) =>
        Promise.resolve(
          params.filter['linked_entity_id']
            ? {
                items: [{ id: 't1', title: 'Collect the text', due_at: '2026-03-04T17:00:00' }],
                total: 1,
              }
            : { items: [{ id: 's1', title: 'Ask for the logo', parent_task_id: 't1' }], total: 1 },
        ),
    );
    render(<SaveAsTemplateButton kind="project" id="p1" />);
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = await screen.findByRole('dialog', {}, { timeout: 20_000 });
    const plan = within(dialog).getByLabelText<HTMLTextAreaElement>(/^Tasks/);
    expect(plan.value).toBe('Day 4: Collect the text\n- Ask for the logo');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save template' }));

    await waitFor(() => expect(saved('projects')).toHaveLength(1));
    expect(saved('projects')[0]?.payload).toMatchObject({
      client: '{{client}}',
      finish: { day: 30 },
      tasks: [{ title: 'Collect the text', day: 3, checklist: ['Ask for the logo'] }],
    });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it('says why the task could not be read, and can be asked again', async () => {
    getEntity.mockRejectedValue(new Error('The server is away.'));
    listEntities.mockResolvedValue({ items: [], total: 0 });
    render(<SaveAsTemplateButton kind="task" id="t1" />);
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    await waitFor(() => expect(push).toHaveBeenCalledWith('The server is away.', 'error'));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(saved('tasks')).toHaveLength(0);
  });
});

describe('Task from template', () => {
  it('opens the templates, and the project fills in the client', async () => {
    render(
      <MemoryRouter>
        <TaskFromTemplateButton
          project={{ id: 'p1', name: 'Website', client_name: 'Northwind Trading' }}
        />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Task from template' }));
    const dialog = await screen.findByRole('dialog', {}, { timeout: 20_000 });
    fireEvent.click(within(dialog).getByRole('button', { name: /^(Use )?Follow up on a quote/ }));
    expect(screen.getByLabelText<HTMLInputElement>('Client').value).toBe('Northwind Trading');
    fireEvent.click(screen.getByRole('button', { name: 'All templates' }));
    expect(screen.getByText('Bug report')).toBeTruthy();
  });
});
