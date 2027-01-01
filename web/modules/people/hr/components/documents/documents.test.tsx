// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addAttachment } from '@erp-platform/api/attachments';
import { createEntity } from '@erp-platform/api/client';
import StaffDatesPage from '../../pages/StaffDatesPage';
import { MyDocumentsPanel } from '../me/MyDocumentsPanel';
import { AddDocumentSheet } from './AddDocumentSheet';

const state = vi.hoisted(() => ({
  data: undefined as unknown,
  error: null as string | null,
  toast: vi.fn(),
  can: true,
  denied: new Set<string>(),
  saveBlob: vi.fn(),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ ...state, loading: false, errorStatus: null, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: vi.fn(async () => ({ id: 'd-1' })),
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/attachments', () => ({
  ATTACHMENT_ACCEPT: '.pdf',
  saveBlob: state.saveBlob,
  addAttachment: vi.fn(async () => ({ id: 'f-1' })),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => state.can && !state.denied.has(permission),
}));

const created = vi.mocked(createEntity);
const attached = vi.mocked(addAttachment);
const scan = new File(['x'], 'permit.pdf', { type: 'application/pdf' });

beforeEach(() => {
  Object.assign(state, { data: undefined, error: null, can: true });
  state.denied.clear();
  vi.clearAllMocks();
});
afterEach(cleanup);

describe('AddDocumentSheet', () => {
  const open = () => {
    const onClose = vi.fn();
    render(<AddDocumentSheet requestId="r-1" employeeId="e-1" onClose={onClose} />);
    const sheet = within(screen.getByRole('dialog', { name: 'Add a document' }));
    const set = (label: RegExp, value: string) =>
      fireEvent.change(sheet.getByLabelText(label), { target: { value } });
    return {
      sheet,
      set,
      onClose,
      save: () => fireEvent.click(sheet.getByRole('button', { name: 'Add document' })),
    };
  };

  it('asks for what is missing before it saves', () => {
    const { sheet, set, save } = open();
    save();
    expect(sheet.getByText('Choose what kind of document it is.')).toBeTruthy();
    set(/^Document/, 'other');
    save();
    expect(sheet.getByText('Name the document.')).toBeTruthy();
    set(/^Document/, 'passport');
    fireEvent.click(sheet.getByRole('button', { name: /Next: Dates & File/ }));
    set(/^Issued/, '2026-05-01');
    set(/^Expires/, '2026-04-01');
    save();
    expect(sheet.getByText('It expires before it was issued.')).toBeTruthy();
    expect(created).not.toHaveBeenCalled();
  });

  it('saves the document, then keeps its scan with it', async () => {
    const { sheet, set, save, onClose } = open();
    set(/^Document/, 'work_permit');
    set(/^Number/, ' WP-1 ');
    fireEvent.click(sheet.getByRole('button', { name: /Next: Dates & File/ }));
    set(/^Expires/, '2027-01-20');
    fireEvent.change(sheet.getByLabelText(/^Scan/), { target: { files: [scan] } });
    save();
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(created).toHaveBeenCalledWith(
      'EmployeeDocument',
      { employee_id: 'e-1', doc_type: 'work_permit', id_number: 'WP-1', expires_on: '2027-01-20' },
      'r-1',
    );
    expect(attached).toHaveBeenCalledWith('EmployeeDocument', 'd-1', scan, { uploadId: 'r-1' });
    expect(state.toast).toHaveBeenCalledWith('Document added', 'success');
  });

  it('says so when only the scan was not kept', async () => {
    attached.mockRejectedValueOnce(new Error('too large'));
    const { sheet, set, save, onClose } = open();
    set(/^Document/, 'passport');
    fireEvent.click(sheet.getByRole('button', { name: /Next: Dates & File/ }));
    fireEvent.change(sheet.getByLabelText(/^Scan/), { target: { files: [scan] } });
    save();
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(state.toast).toHaveBeenCalledWith(
      expect.stringMatching(/its scan was not kept/),
      'error',
    );
  });
});

describe('MyDocumentsPanel', () => {
  const show = () =>
    render(
      <MemoryRouter>
        <MyDocumentsPanel employeeId="e-1" />
      </MemoryRouter>,
    );

  it('lists what was sent back and why', () => {
    state.data = [
      {
        id: 'd-1',
        type: 'passport',
        label: 'Passport',
        number: 'A1',
        expires: '2099-01-01',
        status: 'rejected',
        reason: 'Too dark',
      },
    ];
    show();
    expect(screen.getByRole('link', { name: 'Passport' }).getAttribute('href')).toContain(
      'record=d-1',
    );
    expect(screen.getByText('Sent back')).toBeTruthy();
    expect(screen.getByText(/A1 · Expires .* · Too dark/)).toBeTruthy();
  });

  it('offers no adding without the right to, and says when there is nothing', () => {
    state.data = [];
    state.can = false;
    show();
    expect(screen.getByText('No documents yet')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Add document' })).toBeNull();
  });
});

describe('StaffDatesPage', () => {
  const show = () =>
    render(
      <MemoryRouter>
        <StaffDatesPage />
      </MemoryRouter>,
    );
  const date = (over: Record<string, unknown>) => ({
    kind: 'document',
    recordId: 'd-1',
    employeeId: 'e-1',
    employeeName: 'Sami Staff',
    what: 'Work permit',
    due: '2027-01-20',
    daysLeft: 12,
    ...over,
  });

  it('combines search, type and urgency and exports only the matching date', async () => {
    state.data = [
      date({ recordId: 'd-2', employeeName: 'Bea Worker', daysLeft: 7 }),
      date({ recordId: 'd-3', daysLeft: 7 }),
      date({ recordId: 'd-4', daysLeft: 8 }),
      date({ kind: 'contract', recordId: 'c-1', what: 'Fixed term contract', daysLeft: 1 }),
    ];
    show();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a staff date' }), {
      target: { value: 'Sami permit' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Date type' }), {
      target: { value: 'document' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'When due' }), {
      target: { value: 'week' },
    });
    expect(screen.getByText('7 days left')).toBeTruthy();
    expect(screen.queryByText('8 days left')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Download visible staff dates as CSV' }));
    const csv = await (state.saveBlob.mock.calls[0]?.[0] as Blob).text();
    expect(csv).toContain('Sami Staff');
    expect(csv).not.toContain('Bea Worker');
    expect(csv).not.toContain('Fixed term contract');
    fireEvent.change(screen.getByRole('combobox', { name: 'When due' }), {
      target: { value: 'today' },
    });
    expect(screen.getByText('No matching staff dates')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Download visible staff dates as CSV' }),
    ).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('8 days left')).toBeTruthy();
  });

  it('keeps the date visible without a record link when its destination is restricted', () => {
    state.data = [date({}), date({ kind: 'training', what: 'First aid' })];
    state.denied.add('employeedocument:view');
    state.denied.add('training_enrollments:view');
    show();
    const next = within(screen.getByRole('region', { name: /Runs out next/ }));
    expect(next.getByText(/^First aid/)).toBeTruthy();
    expect(next.queryAllByRole('link')).toHaveLength(0);
    expect(screen.queryByRole('link', { name: 'Staff documents' })).toBeNull();
  });

  it('blocks export of stale or unauthorized data', () => {
    state.data = [date({})];
    state.error = 'Offline';
    const { unmount } = show();
    expect(
      screen.getByRole('button', { name: 'Download visible staff dates as CSV' }),
    ).toHaveProperty('disabled', true);
    unmount();
    state.denied.add('employeedocument:approve');
    show();
    expect(screen.queryByText('Sami Staff')).toBeNull();
    expect(
      screen.getByRole('button', { name: 'Download visible staff dates as CSV' }),
    ).toHaveProperty('disabled', true);
  });

  it('puts what already ran out first, each linked to where it is dealt with', () => {
    state.data = [
      date({ recordId: 'd-2', what: 'Passport', daysLeft: -4 }),
      date({}),
      date({ kind: 'contract', recordId: 'c-1', what: 'Fixed term contract', daysLeft: 20 }),
    ];
    show();
    const past = within(screen.getByRole('region', { name: /Already ran out/ }));
    expect(past.getByText(/^Passport/)).toBeTruthy();
    const next = within(screen.getByRole('region', { name: /Runs out next/ }));
    expect(next.getByText('12 days left')).toBeTruthy();
    expect(next.getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual([
      expect.stringMatching(/documents\?record=d-1/),
      expect.stringMatching(/contracts\?record=c-1/),
    ]);
  });

  it('says when nothing runs out, and offers another try when it could not be read', () => {
    state.data = [];
    const { unmount } = show();
    expect(screen.getByText('Nothing runs out')).toBeTruthy();
    unmount();
    state.data = undefined;
    state.error = 'offline';
    show();
    expect(screen.getByText(/Could not load the dates that come up/)).toBeTruthy();
  });
});
