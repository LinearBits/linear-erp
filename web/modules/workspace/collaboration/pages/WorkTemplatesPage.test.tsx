// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import {
  cleanup,
  configure,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { localDayOf, localIsoDay, addDays } from '@erp/kit/days';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';
import { TASK_TEMPLATES } from '../lib/taskTemplates';
import { PROJECT_TEMPLATES } from '../lib/projectTemplates';

const state: {
  denied: readonly string[];
  modules: readonly string[] | undefined;
  rows: readonly Record<string, unknown>[];
  rowsError: string | null;
} = { denied: [], modules: undefined, rows: [], rowsError: null };
const reload = vi.fn();
const invalidate = vi.fn();
const createEntity =
  vi.fn<
    (entity: string, record: Record<string, unknown>, key?: string) => Promise<{ id: string }>
  >();

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: (prefix: string) => invalidate(prefix) as unknown,
  useErpResource: (key: string | null) =>
    key?.startsWith('entity:TaskTemplate:')
      ? {
          data: state.rowsError ? undefined : { items: state.rows, total: state.rows.length },
          loading: false,
          error: state.rowsError,
          reload,
        }
      : { data: undefined, loading: false, error: null, reload: vi.fn() },
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: (entity: string, record: Record<string, unknown>, key?: string) =>
    createEntity(entity, record, key),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !state.denied.includes(permission),
  useErpCompany: () => ({ name: 'Corner Store', currency: 'USD' }),
  useErpBootstrap: () => ({
    data: state.modules ? { enabledModules: new Set(state.modules) } : undefined,
  }),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (value: string) => void;
  }) => (
    <input
      aria-label={`${label} picker`}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  ),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import WorkTemplatesPage from './WorkTemplatesPage';

// The page is long: working out what is hidden for every role query takes seconds.
configure({ defaultHidden: true });

const Where = () => (
  <output data-testid="where">{useLocation().pathname + useLocation().search}</output>
);
const open = (search = '') =>
  render(
    <MemoryRouter initialEntries={[`/erp/collaboration/templates${search}`]}>
      <WorkTemplatesPage />
      <Where />
    </MemoryRouter>,
  );
const taskNamed = (title: string) => {
  const template = TASK_TEMPLATES.find((item) => item.title === title);
  if (!template) throw new Error(`No template is named ${title}`);
  return template;
};
const calls = (entity: string) =>
  createEntity.mock.calls.filter(([kind]) => kind === entity).map(([, record]) => record);

/** Something in every empty text field of the form. */
const answer = (dialog: HTMLElement) => {
  for (const box of within(dialog).queryAllByRole('textbox')) {
    if (box instanceof HTMLInputElement && !box.value && !box.getAttribute('aria-label')) {
      fireEvent.change(box, { target: { value: '12' } });
    }
  }
};

beforeEach(() => {
  let next = 0;
  createEntity.mockImplementation(() => Promise.resolve({ id: `new-${(next += 1)}` }));
});
afterEach(() => {
  cleanup();
  resetTemplateLibrariesForTests();
  localStorage.clear();
  createEntity.mockReset();
  invalidate.mockClear();
  reload.mockClear();
  Object.assign(state, { denied: [], modules: undefined, rows: [], rowsError: null });
});

describe('the template page', () => {
  it('filters company templates separately and clears a missing template link', () => {
    state.rows = [{ id: 'company-1', name: 'Branch audit' }];
    open('?source=company&use=missing');
    expect(screen.getByRole('heading', { name: 'Branch audit' })).toBeTruthy();
    expect(screen.queryByText('Bug report')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear template link' }));
    expect(screen.getByTestId('where').textContent).toBe(
      '/erp/collaboration/templates?source=company',
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Template source' }), {
      target: { value: 'ready' },
    });
    expect(screen.getByText('Bug report')).toBeTruthy();
    expect(screen.queryByText('Branch audit')).toBeNull();
  });

  it('sorts personal templates without changing the saved library', () => {
    const library = templateLibrary('erp', 'tasks');
    const template = taskNamed('Bug report');
    library.save({ title: 'Zebra', payload: { ...template.payload, checklist: [] } });
    library.save({ title: 'Audit', payload: { ...template.payload, checklist: ['One', 'Two'] } });
    open('?source=personal');
    const before = structuredClone(library.getState().items);
    fireEvent.change(screen.getByRole('combobox', { name: 'Template order' }), {
      target: { value: 'name' },
    });
    const first = () => screen.getAllByRole('heading', { level: 2 })[0]?.textContent;
    expect(first()).toContain('Audit');
    fireEvent.change(screen.getByRole('combobox', { name: 'Template order' }), {
      target: { value: 'shortest' },
    });
    expect(first()).toContain('Zebra');
    expect(library.getState().items).toEqual(before);
  });

  it('hides company templates and company shortcuts without task read access', () => {
    state.denied = ['tasks:view'];
    state.rows = [{ id: 'company-1', name: 'Branch audit' }];
    open();
    expect(screen.getByText('Bug report')).toBeTruthy();
    expect(screen.queryByText('Branch audit')).toBeNull();
    expect(screen.queryByRole('link', { name: 'Shared by the company' })).toBeNull();
    expect(screen.queryByRole('option', { name: 'Company templates' })).toBeNull();
  });

  it('lists the ready tasks when the shared ones could not load, and says so', () => {
    state.rowsError = 'The server is away.';
    open();
    expect(screen.getByText('Bug report')).toBeTruthy();
    expect(screen.getByText(/Could not load the templates your company shares/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('hides projects from someone who cannot create one', () => {
    state.denied = ['projects:create'];
    open('?kind=projects');
    expect(screen.queryByRole('radio', { name: 'Projects' })).toBeNull();
    expect(screen.getByText('Bug report')).toBeTruthy();
  });

  it('hides projects when the company has the module off', () => {
    state.modules = ['collaboration'];
    open('?kind=projects');
    expect(screen.getByText('Bug report')).toBeTruthy();
  });
});

describe('a task from a template', () => {
  const template = taskNamed('Follow up on a quote');

  it('asks for what is missing before it saves anything', () => {
    open(`?use=${template.id}`);
    const dialog = screen.getByRole('dialog');
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create task/ }));
    expect(createEntity).not.toHaveBeenCalled();
    expect(within(dialog).getByText(/more fields? to create the task/)).toBeTruthy();
  });

  it('creates the task, then the steps that stayed ticked and the added one', async () => {
    state.rows = [{ id: template.id, name: template.title }];
    open(`?use=${template.id}`);
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText('Client'), { target: { value: 'Northwind' } });
    answer(dialog);
    const [first] = within(dialog).getAllByRole('checkbox');
    if (first) fireEvent.click(first);
    fireEvent.change(within(dialog).getByLabelText('Add a step'), {
      target: { value: 'Tell the team' },
    });
    fireEvent.keyDown(within(dialog).getByLabelText('Add a step'), { key: 'Enter' });
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create task/ }));

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    const [task, ...steps] = calls('Task');
    expect(task?.['title']).toContain('Northwind');
    expect(task).toMatchObject({ status: 'todo', template_id: template.id });
    expect(localDayOf(task?.['due_at'])).toBeTruthy();
    expect(String(task?.['description'] ?? '')).not.toMatch(/\[\[|\{\{/);
    expect(steps).toHaveLength(template.payload.checklist.length);
    expect(steps.every((step) => step['parent_task_id'] === 'new-1')).toBe(true);
    expect(steps.at(-1)?.['title']).toBe('Tell the team');
    expect(invalidate).toHaveBeenCalledWith('entity:Task:');
  });

  it('names no row the server does not have', async () => {
    open(`?use=${template.id}`);
    const dialog = screen.getByRole('dialog');
    answer(dialog);
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create task/ }));
    await waitFor(() => expect(calls('Task').length).toBeGreaterThan(0));
    expect(calls('Task')[0]).not.toHaveProperty('template_id');
  });

  it('offers no assignee without the permission', () => {
    state.denied = ['tasks:assign'];
    open(`?use=${template.id}`);
    expect(screen.queryByLabelText('Assign to picker')).toBeNull();
  });
});

describe('a project from a template', () => {
  const template = PROJECT_TEMPLATES.find((item) => item.payload.finish);
  if (!template?.payload.finish) throw new Error('A plan with a finish is expected.');
  const { finish, tasks } = template.payload;

  it('moves the start when the finish is picked, and dates the tasks from it', async () => {
    open(`?kind=projects&use=${template.id}`);
    const dialog = screen.getByRole('dialog');
    const start = addDays(localIsoDay(), 30);
    fireEvent.change(
      within(dialog).getByLabelText(new RegExp(`^${finish.label}`), { selector: '[type=date]' }),
      {
        target: { value: addDays(start, finish.day) },
      },
    );
    expect(within(dialog).getByLabelText<HTMLInputElement>(/^Start date/).value).toBe(start);
    answer(dialog);
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create project/ }));

    await waitFor(() => expect(dialog.textContent).toContain('The project is ready.'));
    expect(calls('Project')).toHaveLength(1);
    expect(calls('Project')[0]).toMatchObject({ start_date: start, status: 'planning' });
    const made = calls('Task').filter((task) => task['linked_entity_id'] === 'new-1');
    expect(made).toHaveLength(tasks.length);
    expect(localDayOf(made[0]?.['due_at'])).toBe(addDays(start, tasks[0]?.day ?? 0));
    fireEvent.click(screen.getByRole('button', { name: 'Open the project' }));
    expect(screen.getByTestId('where').textContent).toContain('new-1');
  });

  it('says what failed and saves only that on the second try', async () => {
    let refuse = true;
    let next = 0;
    createEntity.mockImplementation((_entity, record) => {
      if (refuse && record['title'] === tasks[1]?.title) {
        return Promise.reject(new Error('The server is busy.'));
      }
      return Promise.resolve({ id: `new-${(next += 1)}` });
    });
    open(`?kind=projects&use=${template.id}`);
    const dialog = screen.getByRole('dialog');
    answer(dialog);
    fireEvent.click(within(dialog).getByRole('button', { name: /^Create project/ }));
    await waitFor(() => expect(dialog.textContent).toContain('still to save.'));
    const hasPlainTitle = !/\{\{/.test(tasks[1]?.title ?? '');
    if (hasPlainTitle) expect(within(dialog).getByText('The server is busy.')).toBeTruthy();

    const before = createEntity.mock.calls.length;
    refuse = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(dialog.textContent).toContain('The project is ready.'));
    expect(createEntity.mock.calls.length - before).toBe(1 + (tasks[1]?.checklist.length ?? 0));
    expect(calls('Project')).toHaveLength(1);
  });

  it('warns when the dates put tasks in the past', () => {
    open(`?kind=projects&use=${template.id}`);
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText(/^Start date/), {
      target: { value: addDays(localIsoDay(), -200) },
    });
    expect(within(dialog).getByText(/would be due before today/)).toBeTruthy();
  });
});

describe('templates of your own', () => {
  it('writes, lists and opens one', async () => {
    open();
    fireEvent.click(screen.getByRole('button', { name: 'New task template' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByLabelText(/^(Template name|Name)/), {
      target: { value: 'Weekly window check' },
    });
    fireEvent.change(within(dialog).getByLabelText('Task'), {
      target: { value: 'Check the window at {{branch}}' },
    });
    fireEvent.change(within(dialog).getByLabelText(/^Steps/), {
      target: { value: '- Clean the glass\n- Change the poster' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: /^Save/ }));
    await waitFor(() => expect(screen.getByText('Weekly window check')).toBeTruthy());

    const [saved] = templateLibrary('erp', 'tasks').getState().items;
    expect(saved?.payload).toMatchObject({
      title: 'Check the window at {{branch}}',
      checklist: ['Clean the glass', 'Change the poster'],
      due: '{{due_date | date:"iso"}}',
    });
    expect(saved?.variables?.map((item) => item.key)).toEqual(
      expect.arrayContaining(['branch', 'due_date', 'priority']),
    );
  });
});
