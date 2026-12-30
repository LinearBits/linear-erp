// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const courses = {
  items: [
    {
      id: 'c1',
      course_code: 'ONB-1',
      name: 'Onboarding',
      course_type: 'onboarding',
      duration_hours: 2,
      status: 'active',
    },
    {
      id: 'c2',
      course_code: 'SAF-1',
      name: 'Data safety',
      course_type: 'safety',
      duration_hours: 1,
      status: 'active',
    },
  ],
  total: 2,
  truncated: false,
};
const READ_AT = Date.now() - 5 * 60_000;
const enrollments = {
  items: [{ id: 'n1', course_id: 'c1', employee_id: 'e1', status: 'completed' }],
  total: 1,
  truncated: false,
};
const failing = { enrollments: false, refresh: false };
const read: { courses: typeof courses; enrollments: typeof enrollments } = { courses, enrollments };

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.startsWith('entity:TrainingEnrollment:') && failing.enrollments
      ? {
          data: undefined,
          loading: false,
          error: 'The server is away.',
          reload: vi.fn(),
          updatedAt: null,
        }
      : {
          data: key?.startsWith('entity:TrainingCourse:')
            ? read.courses
            : key?.startsWith('entity:TrainingEnrollment:')
              ? read.enrollments
              : undefined,
          loading: false,
          error:
            failing.refresh && key?.startsWith('entity:TrainingCourse:')
              ? 'The server is away.'
              : null,
          reload: vi.fn(),
          updatedAt: READ_AT,
        },
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('./ImportLearnSheet', () => ({ ImportLearnSheet: () => null }));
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

import TrainingHubPage from './TrainingHubPage';

afterEach(() => {
  cleanup();
  failing.enrollments = false;
  failing.refresh = false;
  read.courses = courses;
  read.enrollments = enrollments;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Location() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderHub(url = '/erp/training') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <TrainingHubPage />
      <Location />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent;
const courseNames = () =>
  within(screen.getByRole('table', { name: 'Courses' }))
    .getAllByRole('link')
    .map((link) => link.textContent);

const headers = () => screen.getAllByRole('columnheader').map((th) => th.textContent ?? '');

describe('TrainingHubPage', () => {
  it('shows expired completions and lets staff filter and export the follow-up list', () => {
    const expired = {
      id: 'expired',
      course_id: 'c2',
      employee_id: 'e2',
      status: 'completed',
      expires_at: '2000-12-31',
      completed_at: '1999-12-31',
    };
    const late = {
      id: 'late',
      course_id: 'c1',
      employee_id: 'e1',
      status: 'assigned',
      due_date: '2000-01-01',
    };
    read.enrollments = { items: [late, expired], total: 2, truncated: false };
    renderHub();
    const list = within(screen.getByRole('list', { name: 'Training follow-up' }));
    expect(list.getByRole('link', { name: /Data safety.*Expired/ })).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Follow-up status' }), {
      target: { value: 'expired' },
    });
    expect(list.queryByText('Onboarding')).toBeNull();
    const download = screen.getByRole('button', { name: /Download list/ });
    expect(download).toHaveProperty('disabled', false);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find training follow-up' }), {
      target: { value: 'ONB-1' },
    });
    expect(screen.getByText('No matching follow-ups')).toBeTruthy();
    expect(download).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('list', { name: 'Training follow-up' })).toBeTruthy();
  });

  it('shows overdue assignments beyond the old eight-row cutoff', () => {
    const items = Array.from({ length: 18 }, (_, index) => ({
      id: `late-${index}`,
      course_id: 'c1',
      employee_id: `e${index}`,
      status: 'assigned',
      due_date: '2000-01-01',
    }));
    read.enrollments = { items, total: items.length, truncated: false };
    renderHub();
    const list = within(screen.getByRole('list', { name: 'Training follow-up' }));
    expect(list.getAllByRole('link')).toHaveLength(12);
    fireEvent.click(screen.getByRole('button', { name: 'Show more (6 remaining)' }));
    expect(list.getAllByRole('link')).toHaveLength(18);
  });

  it('shows each course’s enrollment figures once enrollments are read', () => {
    renderHub();
    expect(screen.getByRole('list', { name: 'Onboarding enrollments by status' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(headers()).toEqual(expect.arrayContaining(['Enrolled', 'Completion', 'Overdue']));
  });

  it('leaves the enrollment figures out instead of showing zeros when enrollments fail', () => {
    failing.enrollments = true;
    renderHub();
    const notice = screen.getByText(/^Could not load enrollments\./);
    expect(notice.closest('[role]')?.getAttribute('role')).toBe('alert');
    expect(
      screen.getByText('Enrollments could not load').closest('[role]')?.getAttribute('role'),
    ).toBe('status');
    expect(screen.queryByRole('list', { name: 'Onboarding enrollments by status' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(headers()).toContain('Course');
    expect(headers()).not.toContain('Enrolled');
    expect(headers()).not.toContain('Completion');
  });

  it('says when the search hides every course, and clears the search', () => {
    renderHub('/erp/training?q=welding');
    expect(screen.getByText('No matches for “welding”')).toBeTruthy();
    expect(screen.getByText('Try another name, code, or type.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show all courses' })).toBeNull();
    expect(screen.queryByRole('list', { name: 'Courses' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('list', { name: 'Courses' })).toBeTruthy();
    expect(location()).toBe('/erp/training');
    expect(document.activeElement).toBe(screen.getByRole('searchbox', { name: 'Search courses' }));
  });

  it('offers the draft and retired courses a search found outside the active view', () => {
    read.courses = {
      ...courses,
      items: [
        ...courses.items,
        {
          id: 'c3',
          course_code: 'WLD-1',
          name: 'Welding basics',
          course_type: 'safety',
          duration_hours: 3,
          status: 'draft',
        },
      ],
      total: 3,
    };
    renderHub('/erp/training?q=welding');
    expect(screen.getByText('1 draft or retired course matches this search.')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Show all courses' }));
    expect(location()).toBe('/erp/training?q=welding&courses=all');
    expect(
      within(screen.getByRole('list', { name: 'Courses' }))
        .getAllByRole('link')
        .map((link) => link.textContent),
    ).toContain('Welding basics');
    expect(document.activeElement).toBe(screen.getByRole('searchbox', { name: 'Search courses' }));
  });

  it('keeps the shown figures and says quietly when a refresh failed', () => {
    failing.refresh = true;
    renderHub();
    const notice = screen.getByText(/^Could not load the latest figures\. The server is away\./);
    expect(notice.closest('[role]')?.getAttribute('role')).toBe('status');
    expect(screen.getByRole('list', { name: 'Courses' })).toBeTruthy();
  });

  it('says when the catalog read stopped short of every course', () => {
    read.courses = { ...courses, total: 640, truncated: true };
    renderHub();
    expect(
      screen.getByText('Showing 2 of 640 courses by name; search covers only these.'),
    ).toBeTruthy();
  });

  it('shows when the figures were read', () => {
    renderHub();
    expect(screen.getByText(/^Updated/).textContent).toMatch(/5 min/);
  });

  it('sorts the table by a column, and opens the row under the cursor', () => {
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(courseNames()).toEqual(['Onboarding', 'Data safety']);

    fireEvent.click(screen.getByRole('button', { name: /^Course/ }));
    expect(courseNames()).toEqual(['Data safety', 'Onboarding']);
    expect(location()).toBe('/erp/training?sort=course');

    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(location()).toBe('/erp/training/courses?record=c2');
  });
});
