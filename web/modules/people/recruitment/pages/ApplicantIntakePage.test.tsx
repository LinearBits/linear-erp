// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { stashApplicantHandoff } from '@/lib/resume/applicantHandoff';
import ApplicantIntakePage from './ApplicantIntakePage';

const create = vi.fn();
const list = vi.fn();

vi.mock('@erp-platform/api/client', () => ({
  createEntity: (...args: unknown[]) => create(...args) as Promise<unknown>,
  listEntities: (...args: unknown[]) => list(...args) as Promise<unknown>,
  fetchEntitiesById: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (original) => ({
  ...(await original<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
}));

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/erp/recruitment/intake']}>
      <Routes>
        <Route path="/erp/recruitment/intake" element={<ApplicantIntakePage />} />
        <Route path="/erp/recruitment/applications" element={<p>Applications list</p>} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  sessionStorage.clear();
  stashApplicantHandoff({
    candidateName: 'Maya Chen',
    candidateEmail: 'maya.chen@example.com',
    notes: 'Senior Product Engineer',
    resumeLinks: ['mayachen.dev'],
    source: 'maya-chen.pdf',
  });
  create.mockReset();
  list.mockReset();
  const openings = {
    items: [{ id: 'post-1', name: 'Product Engineer', department: 'R&D', location: 'Remote' }],
    total: 1,
    page: 1,
    size: 100,
    hasMore: false,
  };
  list.mockImplementation((entity: string) =>
    Promise.resolve(entity === 'JobPosting' ? openings : { ...openings, items: [], total: 0 }),
  );
});
afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('ApplicantIntakePage', () => {
  it('finds a posting beyond the first page and uses a suggested résumé link', async () => {
    list
      .mockResolvedValueOnce({
        items: [{ id: 'p1', name: 'Manager', location: 'Remote' }],
        total: 2,
      })
      .mockResolvedValueOnce({
        items: [{ id: 'p2', name: 'Engineer', location: 'Paris' }],
        total: 2,
      });
    renderPage();
    const search = await screen.findByRole('searchbox', { name: 'Find an opening' });
    fireEvent.change(search, { target: { value: 'Paris' } });
    expect(screen.queryByRole('option', { name: /Manager/ })).toBeNull();
    expect(screen.getByRole('option', { name: /Engineer/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Next: Résumé & Notes/i }));
    fireEvent.click(screen.getByRole('button', { name: 'Use https://mayachen.dev/' }));
    expect(screen.getByLabelText(/Résumé link/)).toHaveProperty('value', 'https://mayachen.dev/');
  });

  it('links to an existing application and avoids filing the same email twice', async () => {
    renderPage();
    const sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    await waitFor(() => expect(sheet.querySelector('select')?.value).toBe('post-1'));
    list.mockResolvedValueOnce({ items: [{ id: 'app-1' }], total: 1 });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create applicant' }));
    expect(await screen.findByRole('link', { name: 'Open the application' })).toBeTruthy();
    expect(list).toHaveBeenCalledWith(
      'JobApplication',
      expect.objectContaining({
        filter: {
          job_posting_id: 'post-1',
          candidate_email: { $ieq: 'maya.chen@example.com' },
          status: { $ne: 'rejected' },
        },
      }),
    );
    expect(create).not.toHaveBeenCalled();
    fireEvent.change(within(sheet).getByLabelText(/^Email/), {
      target: { value: 'other@example.com' },
    });
    expect(screen.queryByRole('link', { name: 'Open the application' })).toBeNull();
  });

  it('blocks intake when the opening list is incomplete', async () => {
    list.mockResolvedValueOnce({ items: [{ id: 'p1', name: 'Manager' }], total: 2 });
    list.mockResolvedValueOnce({ items: [], total: 2 });
    renderPage();
    expect(await screen.findByText(/Only part of the opening list loaded/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Next: Résumé & Notes/i }));
    expect(screen.getByRole('button', { name: 'Create applicant' }).hasAttribute('disabled')).toBe(
      true,
    );
  });

  it('offers ERP application links and never links to Linear Jobs when no intake is waiting', () => {
    sessionStorage.clear();
    renderPage();
    expect(screen.getByText('No applicant is waiting')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Open the résumé parser' })).toBeNull();
    expect(screen.getByRole('link', { name: 'All applications' }).getAttribute('href')).toBe(
      '/erp/recruitment/applications',
    );
    expect(screen.getByRole('link', { name: 'New application' }).getAttribute('href')).toBe(
      '/erp/recruitment/applications?new=1',
    );
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('reads the hand-off once', () => {
    renderPage();
    expect(sessionStorage.length).toBe(0);
  });

  it('files the parsed résumé as an applicant on an open posting', async () => {
    create.mockResolvedValue({ id: 'app-9' });
    renderPage();
    const sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    await waitFor(() => expect(sheet.querySelector('select')?.value).toBe('post-1'));
    expect(list).toHaveBeenCalledWith(
      'JobPosting',
      expect.objectContaining({ filter: { status: 'active' } }),
    );
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create applicant' }));

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    const [entity, body] = create.mock.calls[0] as [string, Record<string, string>];
    expect(entity).toBe('JobApplication');
    expect(body).toMatchObject({
      candidate_name: 'Maya Chen',
      candidate_email: 'maya.chen@example.com',
      job_posting_id: 'post-1',
    });
    expect(
      Object.keys(body).every((key) =>
        [
          'candidate_name',
          'candidate_email',
          'job_posting_id',
          'applied_date',
          'resume_url',
          'description',
        ].includes(key),
      ),
    ).toBe(true);
    expect(await screen.findByText('Applications list')).toBeTruthy();
  });

  it('puts an applicant problem on its field and focuses it', async () => {
    renderPage();
    const sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    const name = within(sheet).getByLabelText(/^Candidate/);
    fireEvent.change(name, { target: { value: ' ' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create applicant' }));

    expect(await within(sheet).findByText('Add the candidate’s name.')).toBeTruthy();
    expect(name.getAttribute('aria-invalid')).toBe('true');
    await waitFor(() => expect(document.activeElement).toBe(name));
    expect(create).not.toHaveBeenCalled();
  });

  it('keeps focus on Create applicant while the application saves', async () => {
    create.mockReturnValue(new Promise(() => undefined));
    renderPage();
    const sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    await waitFor(() => expect(sheet.querySelector('select')?.value).toBe('post-1'));
    const submit = within(sheet).getByRole<HTMLButtonElement>('button', {
      name: 'Create applicant',
    });
    submit.focus();
    fireEvent.click(submit);

    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
    expect(submit.disabled).toBe(false);
    expect(submit.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(submit);
    fireEvent.click(submit);
    expect(create).toHaveBeenCalledTimes(1);
  });

  it('keeps Reload openings in place while it reloads, then hands focus to the opening', async () => {
    resetErpResourcesForTests();
    let finish: (page: unknown) => void = () => undefined;
    list.mockRejectedValueOnce(new Error('Recruitment is offline.'));
    list.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    renderPage();
    const sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    const reload = await within(sheet).findByRole('button', { name: 'Reload openings' });
    reload.focus();
    fireEvent.click(reload);

    await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
    expect(reload.isConnected).toBe(true);
    expect(reload.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(reload);
    expect(within(sheet).getByText('Recruitment is offline.')).toBeTruthy();

    finish({
      items: [{ id: 'post-1', name: 'Product Engineer' }],
      total: 1,
      page: 1,
      size: 100,
      hasMore: false,
    });
    const opening = sheet.querySelector('select');
    await waitFor(() => expect(document.activeElement).toBe(opening));
    expect(opening?.value).toBe('post-1');
    expect(within(sheet).queryByRole('button', { name: 'Reload openings' })).toBeNull();
  });

  it('asks before closing the applicant sheet only once something was typed', async () => {
    renderPage();
    let sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    await waitFor(() => expect(sheet.querySelector('select')?.value).toBe('post-1'));
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.queryByRole('dialog', { name: 'Create applicant' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Review Maya Chen' }));
    sheet = await screen.findByRole('dialog', { name: 'Create applicant' });
    fireEvent.change(within(sheet).getByLabelText(/^Candidate/), {
      target: { value: 'Maya Chen-Li' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    fireEvent.click(
      within(await screen.findByRole('alertdialog', { name: 'Discard changes?' })).getByRole(
        'button',
        { name: 'Discard changes' },
      ),
    );
    expect(screen.queryByRole('dialog', { name: 'Create applicant' })).toBeNull();
    expect(create).not.toHaveBeenCalled();
  });
});
