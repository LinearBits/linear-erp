/** @vitest-environment happy-dom */
import { apiUrl } from '@linearbits/shared/api/request';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  push: vi.fn(),
  answers: {} as Record<string, unknown>,
  errors: {} as Record<string, string>,
  denied: new Set<string>(),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.push }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const find = <T,>(from: Record<string, T>) =>
      from[Object.keys(from).find((prefix) => key?.startsWith(prefix)) ?? ''];
    return {
      data: find(mocks.answers),
      error: find(mocks.errors) ?? null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ value, onChange }: { value: string; onChange: (id: string) => void }) => (
    <input aria-label="Person" value={value} onChange={(e) => onChange(e.target.value)} />
  ),
}));

import {
  heldText,
  isOverdue,
  listPrivacyRequests,
  namesRule,
  type PrivacyRequestDetails,
} from '../lib/privacy';
import PrivacyPage from './PrivacyPage';

const LIST = 'access:privacy:list:';
const REQUEST = 'access:privacy:request:';
const erase: PrivacyRequestDetails = {
  id: 'r-1',
  person_kind: 'customer',
  person_id: 'c-1',
  person_name: 'Nadia Mansour',
  kind: 'erase',
  status: 'open',
  received_on: '2020-01-01',
  due_on: '2020-01-31',
  requested_by: 'Mona Adel',
  removed: [],
  held: [
    { label: 'Customer details', records: 1 },
    { label: 'Invoices', records: 3, name_stays: 2 },
  ],
  blockers: [],
  replacement: 'Removed customer',
  keep_names_years: 7,
  can_approve: true,
  needs_reason: false,
};

function show(at = '/erp/access/privacy') {
  render(
    <MemoryRouter initialEntries={[at]}>
      <PrivacyPage />
    </MemoryRouter>,
  );
}
const button = (name: string | RegExp) =>
  screen.getByRole<HTMLButtonElement>('button', { name, hidden: true });

beforeEach(() => {
  mocks.answers = { [LIST]: { requests: [erase], total: 1, open: 1, overdue: 1 } };
  mocks.errors = {};
  mocks.denied.clear();
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

describe('what the screens say', () => {
  it('counts what is kept and names the rule', () => {
    expect(heldText({ label: 'Invoices', records: 3, name_stays: 2 })).toBe(
      '3 records, the name stays on 2',
    );
    expect(heldText({ label: 'Notes', records: 1 })).toBe('1 record');
    expect(namesRule(0, 'Gone')).toBe('The name becomes “Gone” everywhere, on old documents too.');
    expect(namesRule(1, 'Gone')).toContain('keep the name for 1 year from their date');
  });

  it('is overdue only while open and after the day itself', () => {
    expect(isOverdue(erase, '2020-01-31')).toBe(false);
    expect(isOverdue(erase, '2020-02-01')).toBe(true);
    expect(isOverdue({ ...erase, status: 'completed' }, '2020-02-01')).toBe(false);
  });
});

describe('Privacy requests', () => {
  it('filters by person, kind and overdue status without storing a name in the address', () => {
    mocks.answers[LIST] = {
      requests: [
        erase,
        { ...erase, id: 'r-2', kind: 'export', person_name: 'Mona' },
        { ...erase, id: 'r-3', due_on: '2099-12-31', person_name: 'Nasir' },
      ],
      total: 3,
      open: 3,
      overdue: 2,
    };
    show();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search privacy requests' }), {
      target: { value: 'na' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Request type' }), {
      target: { value: 'erase' },
    });
    expect(screen.queryByText('Mona')).toBeNull();
    expect(screen.getByText('Nasir')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Overdue only' }));
    expect(screen.queryByText('Nasir')).toBeNull();
    expect(screen.getByText('Nadia Mansour')).toBeTruthy();
  });

  it('reads additional pages for filtering and flags a changing list as partial', async () => {
    mocks.call.mockResolvedValueOnce({ requests: [erase], total: 51, open: 51, overdue: 1 });
    mocks.call.mockResolvedValueOnce({ requests: [], total: 50, open: 50, overdue: 1 });
    const result = await listPrivacyRequests('open', 1, new AbortController().signal, true);
    expect(mocks.call).toHaveBeenLastCalledWith(
      'listPrivacyRequests',
      { status: 'open', offset: 50 },
      expect.anything(),
    );
    expect(result.partial).toBe(true);
    expect(result.requests).toEqual([erase]);
  });

  it('withdraws the confirmation on stale reads and never approves a mismatched record', () => {
    mocks.answers[REQUEST] = erase;
    const page = () => (
      <MemoryRouter initialEntries={['/erp/access/privacy?request=r-1']}>
        <PrivacyPage />
      </MemoryRouter>
    );
    const view = render(page());
    fireEvent.click(button('Erase for good'));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    mocks.errors[REQUEST] = 'Unavailable';
    view.rerender(page());
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(button('Erase for good')).toHaveProperty('disabled', true);
    mocks.errors = {};
    mocks.answers[REQUEST] = { ...erase, id: 'r-2' };
    view.rerender(page());
    expect(screen.getByText('This request could not load')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Erase for good' })).toBeNull();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('lists them and says which are late', () => {
    show();
    expect(screen.getByText('Overdue')).toBeTruthy();
    expect(screen.getByText(/1 overdue/)).toBeTruthy();
  });

  it('says when nothing is waiting, and when the list could not load', () => {
    mocks.answers = { [LIST]: { requests: [], total: 0, open: 0, overdue: 0 } };
    show();
    expect(screen.getByText('Nothing to answer')).toBeTruthy();
    cleanup();
    mocks.answers = {};
    mocks.errors = { [LIST]: 'Server is busy' };
    show();
    expect(screen.getByText('Privacy requests could not load')).toBeTruthy();
  });

  it('starts one for the person a profile page sent', async () => {
    mocks.call.mockResolvedValue({ ...erase, id: 'r-2' });
    show('/erp/access/privacy?for=employee%3Ae-9');
    expect(screen.getByLabelText<HTMLInputElement>('Person').value).toBe('e-9');
    fireEvent.click(button('To be erased'));
    fireEvent.click(button('Record request'));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith(
      'createPrivacyRequest',
      expect.objectContaining({ person_kind: 'employee', person_id: 'e-9', kind: 'erase' }),
    );
  });

  it.each([
    ['empty', ''],
    ['whitespace', '  '],
    ['invisible', '\u200b'],
  ])('never erases a person whose name is %s without typing', (_case, person_name) => {
    mocks.answers[REQUEST] = { ...erase, person_name };
    show('/erp/access/privacy?request=r-1');
    fireEvent.click(button('Erase for good'));
    const dialog = within(screen.getByRole('alertdialog'));
    const box = dialog.getByRole<HTMLInputElement>('textbox');
    for (const blank of ['', '  ', person_name]) {
      fireEvent.change(box, { target: { value: blank } });
      fireEvent.submit(box.form!);
      fireEvent.click(dialog.getByRole('button', { name: 'Erase for good' }));
    }
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('erases only after the name of the person is typed', async () => {
    mocks.answers[REQUEST] = erase;
    mocks.call.mockResolvedValue({ ...erase, status: 'completed' });
    show('/erp/access/privacy?request=r-1');
    expect(screen.getByText('3 records, the name stays on 2')).toBeTruthy();
    fireEvent.click(button('Erase for good'));
    expect(mocks.call).not.toHaveBeenCalled();
    const dialog = within(await screen.findByRole('alertdialog'));
    const confirm = dialog.getByRole<HTMLButtonElement>('button', { name: 'Erase for good' });
    expect(confirm.disabled).toBe(true);
    fireEvent.change(dialog.getByRole('textbox'), { target: { value: 'Somebody else' } });
    expect(confirm.disabled).toBe(true);
    fireEvent.change(dialog.getByRole('textbox'), { target: { value: erase.person_name } });
    fireEvent.click(confirm);
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('decidePrivacyRequest', {
      id: 'r-1',
      decision: 'erase',
      reason: '',
    });
  });

  it('closes only the question on Escape, and asks before a written reason is dropped', async () => {
    mocks.answers[REQUEST] = erase;
    show('/erp/access/privacy?request=r-1');
    fireEvent.click(button('Erase for good'));
    await screen.findByRole('alertdialog');
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByRole('dialog')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Reason/), { target: { value: 'They still owe us' } });
    fireEvent.click(button('Close panel'));
    fireEvent.click(button('Keep editing'));
    expect(screen.getByLabelText<HTMLTextAreaElement>(/Reason/).value).toBe('They still owe us');
  });

  it('holds back while something is open, and asks the only approver for a reason', () => {
    mocks.answers[REQUEST] = { ...erase, blockers: ['The customer still has store credit.'] };
    show('/erp/access/privacy?request=r-1');
    expect(screen.getByText('The customer still has store credit.')).toBeTruthy();
    expect(button('Erase for good').disabled).toBe(true);
    cleanup();
    mocks.answers[REQUEST] = { ...erase, needs_reason: true };
    show('/erp/access/privacy?request=r-1');
    expect(button('Erase for good').disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(/Reason/), { target: { value: 'I run it alone' } });
    expect(button('Erase for good').disabled).toBe(false);
  });

  it('leaves the erasure to somebody else when the caller recorded the request', () => {
    mocks.answers[REQUEST] = { ...erase, can_approve: false };
    show('/erp/access/privacy?request=r-1');
    expect(screen.queryByRole('button', { name: 'Erase for good', hidden: true })).toBeNull();
    expect(screen.getByText(/somebody else has to approve/)).toBeTruthy();
  });

  it('downloads the copy through a fresh link', async () => {
    const assign = vi.fn();
    vi.stubGlobal('location', {
      hostname: 'localhost',
      protocol: 'http:',
      origin: 'http://localhost',
      assign,
    });
    mocks.answers[REQUEST] = { ...erase, kind: 'export' };
    mocks.call.mockResolvedValue({ url: '/copy?sig=x' });
    show('/erp/access/privacy?request=r-1');
    fireEvent.click(button('Download the copy'));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('getPrivacyCopyLink', { id: 'r-1' });
    expect(assign).toHaveBeenCalledWith(apiUrl('/copy?sig=x'));
  });

  it('saves the company rules', async () => {
    mocks.answers['access:privacy:settings'] = {
      customer_name: 'Removed customer',
      employee_name: 'Former employee',
      keep_names_years: 7,
      answer_days: 30,
    };
    mocks.call.mockResolvedValue({});
    show();
    fireEvent.click(button('Rules'));
    fireEvent.change(screen.getByLabelText(/Years invoices and payslips/), {
      target: { value: '0' },
    });
    expect(screen.getByText(/everywhere, on old documents too/)).toBeTruthy();
    fireEvent.click(button('Save rules'));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith(
      'savePrivacySettings',
      expect.objectContaining({ keep_names_years: 0, answer_days: 30 }),
    );
  });

  it('disables the privacy rules fieldset and ignores duplicate submits while saving', async () => {
    mocks.answers['access:privacy:settings'] = {
      customer_name: 'Removed customer',
      employee_name: 'Former employee',
      keep_names_years: 7,
      answer_days: 30,
    };
    let resolveSave!: (value: unknown) => void;
    mocks.call.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveSave = resolve;
        }),
    );
    show();
    fireEvent.click(button('Rules'));
    const saveBtn = button('Save rules');
    await act(async () => {
      fireEvent.submit(document.querySelector('form')!);
    });
    expect(saveBtn.disabled).toBe(true);
    expect(
      (
        screen
          .getByLabelText(/An erased customer is called/)
          .closest('fieldset') as HTMLFieldSetElement
      ).disabled,
    ).toBe(true);
    await act(async () => {
      fireEvent.submit(document.querySelector('form')!);
    });
    expect(mocks.call).toHaveBeenCalledTimes(1);

    await act(async () => {
      resolveSave({});
    });
  });
});
