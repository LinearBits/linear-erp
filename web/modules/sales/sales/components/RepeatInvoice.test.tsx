/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import { RepeatInvoiceButton, RepeatInvoiceState } from './RepeatInvoice';

const { invoke, push, read, reload, invalidate } = vi.hoisted(() => ({
  invoke: vi.fn(),
  push: vi.fn(),
  reload: vi.fn(),
  invalidate: vi.fn(),
  read: { data: undefined as unknown, error: null as string | null },
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: invoke, listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: invalidate,
  useErpResource: () => ({ ...read, loading: false, reload }),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  read.data = undefined;
  read.error = null;
});

const invoice = { id: 'i-1', customer_name: 'Ada', invoice_date: localIsoDay() };

function open() {
  read.data = null;
  render(<RepeatInvoiceButton record={invoice} />);
  fireEvent.click(screen.getByRole('button', { name: 'Make recurring' }));
}
const submit = () => {
  const buttons = screen.getAllByRole('button', { name: 'Make recurring' });
  fireEvent.click(buttons.at(-1)!);
};

describe('RepeatInvoiceButton', () => {
  it('waits to know, and hides for an invoice that repeats already', () => {
    const view = render(<RepeatInvoiceButton record={invoice} />);
    expect(view.container.innerHTML).toBe('');
    read.data = { id: 's-1', status: 'active' };
    view.rerender(<RepeatInvoiceButton record={invoice} />);
    expect(view.container.innerHTML).toBe('');
  });

  it('makes the schedule with what was chosen', async () => {
    invoke.mockResolvedValue({ id: 's-1' });
    open();
    const day = addDays(localIsoDay(), 10);
    fireEvent.change(screen.getByLabelText(/First new invoice/), { target: { value: day } });
    fireEvent.change(screen.getByLabelText('Repeats'), { target: { value: 'quarterly' } });
    fireEvent.click(screen.getByRole('button', { name: /Next: Delivery/ }));
    fireEvent.click(screen.getByLabelText(/Email each one/));
    submit();
    await waitFor(() => expect(push).toHaveBeenCalledWith('The invoice now repeats', 'success'));
    expect(invoke).toHaveBeenCalledWith('makeInvoiceRecurring', {
      invoice_id: 'i-1',
      name: 'Ada',
      frequency: 'quarterly',
      next_date: day,
      auto_issue: true,
      auto_email: true,
    });
    expect(invalidate).toHaveBeenCalledWith('entity:RecurringInvoice:');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('does not email drafts', async () => {
    invoke.mockResolvedValue({ id: 's-1' });
    open();
    fireEvent.click(screen.getByRole('button', { name: /Next: Delivery/ }));
    fireEvent.click(screen.getByLabelText(/Email each one/));
    fireEvent.click(screen.getByLabelText(/Issue each invoice/));
    expect((screen.getByLabelText(/Email each one/) as HTMLInputElement).disabled).toBe(true);
    submit();
    await waitFor(() => expect(invoke).toHaveBeenCalled());
    expect(invoke.mock.calls[0]?.[1]).toMatchObject({ auto_issue: false, auto_email: false });
  });

  it('says what is wrong with the dates, and why the server refused', async () => {
    open();
    fireEvent.change(screen.getByLabelText(/First new invoice/), {
      target: { value: addDays(localIsoDay(), -1) },
    });
    submit();
    expect(screen.getByText('Choose today or a later day.')).toBeTruthy();
    expect(invoke).not.toHaveBeenCalled();
    const day = addDays(localIsoDay(), 10);
    fireEvent.change(screen.getByLabelText(/First new invoice/), { target: { value: day } });
    fireEvent.change(screen.getByLabelText(/Last date/), {
      target: { value: addDays(day, -1) },
    });
    submit();
    expect(screen.getByText('This is before the first one.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Last date/), { target: { value: '' } });
    invoke.mockRejectedValue(new Error('Ada has no email address'));
    submit();
    await waitFor(() => expect(screen.getByText(/no email address/)).toBeTruthy());
    expect(screen.getByRole('dialog')).toBeTruthy();
  });
});

describe('RepeatInvoiceState', () => {
  const show = () =>
    render(
      <MemoryRouter>
        <RepeatInvoiceState id="i-1" />
      </MemoryRouter>,
    );

  it('shows nothing for an invoice that does not repeat', () => {
    read.data = null;
    expect(show().container.innerHTML).toBe('');
  });

  it('says when the next one is due, what went wrong, and leads to the schedule', () => {
    read.data = {
      id: 's 1',
      status: 'active',
      frequency: 'weekly',
      next_date: '2027-02-05',
      problem: 'This customer is blocked.',
    };
    show();
    expect(screen.getByText(/Repeats every week, next on/)).toBeTruthy();
    expect(screen.getByText(/was not made. This customer is blocked/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open the schedule' }).getAttribute('href')).toBe(
      '/erp/sales/recurring?record=s%201',
    );
  });

  it('offers to look again when it cannot tell', () => {
    read.error = 'Offline';
    show();
    fireEvent.click(screen.getByRole('button', { name: /retry|try again/i }));
    expect(reload).toHaveBeenCalled();
  });
});
