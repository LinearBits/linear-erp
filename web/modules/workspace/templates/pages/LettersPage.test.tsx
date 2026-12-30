/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests } from '@/lib/templates';

const mocks = vi.hoisted(() => ({
  print: vi.fn((_element: HTMLElement, _title: string) => true),
  save: vi.fn(),
  denied: new Set<string>(),
  records: {} as Record<string, Record<string, unknown>>,
}));
vi.mock('@erp/components/printFrame', () => ({ printElement: mocks.print }));
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: mocks.save }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (code: string) => !mocks.denied.has(code),
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'EGP' }),
}));
vi.mock('@erp-platform/api/client', () => ({ getEntity: vi.fn(), fetchEntitiesById: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: key ? mocks.records[key] : undefined,
    error: null,
    loading: false,
  }),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ label, onChange }: { label: string; onChange: (id: string) => void }) => (
    <button tabIndex={0} type="button" onClick={() => onChange('e2')}>{`Pick ${label}`}</button>
  ),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { title: string; children: React.ReactNode }) => (
    <main>
      <h1>{title}</h1>
      {children}
    </main>
  ),
}));
import LettersPage from './LettersPage';

function Where() {
  const navigate = useNavigate();
  return (
    <>
      <output aria-label="address">{useLocation().search}</output>
      <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
        Browser back
      </button>
    </>
  );
}
const show = (search = '') =>
  render(
    <MemoryRouter initialEntries={[`/${search}`]}>
      <LettersPage />
      <Where />
    </MemoryRouter>,
  );
const paper = () => screen.getByRole('region', { name: 'The letter' }).textContent ?? '';
const fill = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

beforeEach(() => {
  localStorage.clear();
  resetTemplateLibrariesForTests();
  mocks.print.mockClear();
  mocks.save.mockClear();
  mocks.denied.clear();
  mocks.records = {
    'entity:Company:letterhead:co-1': {
      name: 'Nile Home Store',
      address: '15 Road 9',
      email: 'hr@nile.example',
    },
    'entity:Employee:letter:e1': {
      record: {
        full_name: 'Sara Kim',
        job_title: 'Shift supervisor',
        hire_date: '2021-03-01',
        salary: 12000,
      },
      department: 'Sales',
    },
    'entity:Employee:letter:e2': {
      record: { full_name: 'Omar Fathy', job_title: 'Driver', hire_date: '2023-05-02' },
    },
  };
});
afterEach(cleanup);

describe('LettersPage', () => {
  it('focuses the first missing field and downloads the completed letter as UTF-8 text', async () => {
    show('?letter=letter-employment-confirmation&employee=e1');
    fireEvent.click(screen.getByRole('button', { name: 'Review missing fields' }));
    expect(document.activeElement).toBe(screen.getByLabelText(/^Kind of employment/));
    fill(/^Kind of employment/, 'Full time');
    fill(/^Who signs/, 'Mona Adel');
    fill(/^Reference/, 'HR-123');
    fireEvent.click(screen.getByRole('button', { name: 'Download text' }));
    const [file, filename] = mocks.save.mock.calls[0] as [Blob, string];
    expect(filename).toBe('Employment confirmation.txt');
    expect(file.type).toBe('text/plain;charset=utf-8');
    expect(await file.text()).toContain('Ref: HR-123');
    expect(await file.text()).toContain('Sara Kim');
  });

  it('guards reference changes and resets the letter without losing the selected reader', async () => {
    show('?letter=letter-warning&employee=e1');
    fill(/^Reference/, 'HR-321');
    fireEvent.click(screen.getByRole('button', { name: 'Reset letter' }));
    const dialog = await screen.findByRole('alertdialog', { name: 'Leave this letter?' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Leave it' }));
    expect(paper()).toContain('Sara Kim');
    expect(paper()).not.toContain('HR-321');
  });

  it('fills a letter from the employee, and prints it once the blanks are known', () => {
    show('?employee=e1');
    fireEvent.click(screen.getByRole('button', { name: 'Employment confirmation' }));
    expect(screen.getByLabelText('address').textContent).toBe(
      '?letter=letter-employment-confirmation&employee=e1',
    );
    expect(paper()).toContain('Confirmation of employment: Sara Kim');
    expect(paper()).toContain('15 Road 9');
    expect(paper()).toContain('Monday, March 1, 2021');
    expect(paper()).toContain('please contact hr@nile.example');

    fireEvent.click(screen.getByRole('button', { name: 'Print or save as PDF' }));
    expect(mocks.print).not.toHaveBeenCalled();
    expect(screen.getByText(/2 blanks left: .*Who signs/)).toBeTruthy();
    fill(/^Kind of employment/, 'Full time');
    fill(/^Who signs/, 'Mona Adel');
    fireEvent.click(screen.getByRole('button', { name: 'Print or save as PDF' }));
    expect(mocks.print).toHaveBeenCalledWith(
      expect.any(HTMLElement),
      'Employment confirmation - Sara Kim',
    );
    expect(mocks.print.mock.calls[0]?.[0].textContent).not.toContain('[[');
  });

  it('never carries one person’s answers to another', async () => {
    show('?letter=letter-warning&employee=e1');
    fill(/^The facts/, 'You came late');
    fill(/^Reference/, 'HR-123');
    expect(paper()).toContain('You came late');
    fireEvent.click(screen.getByText('Pick Employee'));
    fireEvent.click(await screen.findByRole('button', { name: 'Leave it' }));
    await waitFor(() => expect(paper()).toContain('Omar Fathy'));
    expect(paper()).not.toContain('You came late');
    expect(paper()).not.toContain('Sara');
    expect(paper()).not.toContain('HR-123');
  });

  it('goes back to the letters, not to the person before with this one’s answers', async () => {
    show('?employee=e1');
    fireEvent.click(screen.getByRole('button', { name: 'Written warning' }));
    fireEvent.click(screen.getByText('Pick Employee'));
    await waitFor(() => expect(paper()).toContain('Omar Fathy'));
    fill(/^The facts/, 'You came late');
    fireEvent.click(screen.getByText('Browser back'));
    await waitFor(() => expect(screen.getByLabelText('address').textContent).toBe('?employee=e1'));
    expect(screen.queryByRole('region', { name: 'The letter' })).toBeNull();
  });

  it('prints no date when the date is cleared', () => {
    show('?letter=letter-warning&employee=e1');
    expect(paper()).toMatch(/20\d\d/);
    fill(/^Date$/, '');
    expect(paper()).not.toContain('[[');
    expect(paper()).not.toMatch(/Day/);
  });

  it('takes the name from the record, and keeps what else was typed first', () => {
    show('?letter=letter-warning');
    fill(/^Employee name/, 'Somebody');
    fill(/^The facts/, 'You came late');
    fireEvent.click(screen.getByText('Pick Employee'));
    expect(paper()).toContain('Omar Fathy');
    expect(paper()).not.toContain('Somebody');
    expect(paper()).toContain('You came late');
  });

  it('keeps pay away from people who may not see it', () => {
    mocks.denied.add('employeecompensation:view');
    show();
    expect(screen.queryByRole('button', { name: 'Salary certificate' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Salary change' })).toBeNull();
    cleanup();
    show('?letter=letter-bank-or-visa&employee=e1');
    fireEvent.click(screen.getByRole('button', { name: 'Loan' }));
    expect(screen.queryByLabelText(/^Salary/)).toBeNull();
    expect(paper()).not.toContain('salary');
    cleanup();
    show('?letter=letter-salary-certificate&employee=e1');
    expect(screen.queryByRole('region', { name: 'The letter' })).toBeNull();
  });

  it('shows the note on a termination, and lets the words be edited and kept', async () => {
    show('?letter=letter-termination&employee=e1');
    expect(screen.getByRole('note').textContent).toContain('not legal advice');
    fireEvent.click(screen.getByRole('button', { name: 'Edit the words' }));
    fill(/^Subject/, 'Your last day');
    expect(paper()).toContain('Your last day');
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Save as template' }));
    fireEvent.click(dialog.getByRole('button', { name: /^Save/ }));
    fireEvent.click(screen.getByRole('button', { name: 'All letters' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Leave it' }));
    expect(
      await screen.findByRole('button', { name: 'End of employment (my wording)' }),
    ).toBeTruthy();
  });

  it('offers only the lists the viewer may open', () => {
    mocks.denied.add('customers:view');
    show('?letter=letter-payment-demand');
    expect(screen.queryByText('Pick Customer')).toBeNull();
    fill(/^Customer name/, 'Lina Haddad');
    expect(paper()).toContain('Dear Lina Haddad,');
  });
});
