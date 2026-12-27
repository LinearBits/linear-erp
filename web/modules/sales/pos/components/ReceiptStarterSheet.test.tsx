/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests } from '@/lib/templates';

const mocks = vi.hoisted(() => ({ create: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: mocks.create,
  getEntity: vi.fn(async () => ({ id: 'co-1', name: 'Nile', address: '4 River Road' })),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: { address: '4 River Road' }, error: null }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ id: 'co-1', name: 'Nile Home Store', currency: 'EGP' }),
}));
import { ReceiptStarterSheet } from './ReceiptStarterSheet';

const added = vi.fn();
const show = (taken: readonly string[] = [], hasDefault = true) =>
  render(
    <MemoryRouter>
      <ReceiptStarterSheet
        taken={taken}
        hasDefault={hasDefault}
        onAdded={added}
        onClose={vi.fn()}
      />
    </MemoryRouter>,
  );
const page = () =>
  screen.getByTitle<HTMLIFrameElement>('Receipt as you change it').getAttribute('srcdoc') ?? '';

beforeEach(() => {
  resetTemplateLibrariesForTests();
  added.mockReset();
  mocks.create.mockReset();
  mocks.create.mockResolvedValue({ id: 'r-9' });
});
afterEach(cleanup);

describe('ReceiptStarterSheet', () => {
  it('draws every change and saves what it shows, without taking over checkout', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: /^Salon and Spa/ }));
    expect(page()).toContain('4 River Road');
    expect(page()).toContain('Book your next visit');
    fireEvent.change(screen.getByRole('textbox', { name: /^Last lines/ }), {
      target: { value: 'See you in May' },
    });
    expect(page()).toContain('See you in May');
    fireEvent.click(screen.getByRole('button', { name: 'Add this receipt' }));
    await waitFor(() => expect(added).toHaveBeenCalledWith('r-9'));
    expect(mocks.create).toHaveBeenCalledWith(
      'ReceiptTemplate',
      expect.objectContaining({
        name: 'Salon and Spa',
        footer_text: 'See you in May',
        is_default: false,
      }),
    );
  });

  it('changes only the line a text is for, and adds to a promotion that is there', () => {
    show();
    const box = (name: RegExp) => screen.getByRole<HTMLInputElement>('textbox', { name });
    fireEvent.change(box(/^Promotion line/), { target: { value: 'Two for one on Fridays' } });
    const add = (title: string, fill: () => void, how: string) => {
      fireEvent.click(screen.getByRole('button', { name: 'Lines to add' }));
      fireEvent.click(screen.getByRole('button', { name: title }));
      fill();
      const sheet = within(screen.getByRole('dialog', { name: title }));
      fireEvent.click(sheet.getByRole('button', { name: how }));
    };
    const hours = () =>
      fireEvent.change(screen.getByLabelText('Hours'), { target: { value: 'every day' } });
    add('Opening hours', hours, 'Replace what is there');
    expect(box(/^Last lines/).value).toBe('Open every day');
    expect(box(/^Promotion line/).value).toBe('Two for one on Fridays');
    add('Ask for a review', () => fireEvent.click(screen.getByText('Google Maps')), 'Add below');
    expect(box(/^Promotion line/).value).toBe(
      'Two for one on Fridays | Happy with us? Tell others on Google Maps.',
    );
    expect(box(/^Last lines/).value).toBe('Open every day');
  });

  it('adds a line with the shop’s own days, and refuses a name that is taken', () => {
    show(['Standard 80mm retail thermal']);
    fireEvent.click(screen.getByRole('button', { name: 'Lines to add' }));
    fireEvent.click(screen.getByRole('button', { name: 'Exchange and refund days' }));
    const sheet = within(screen.getByRole('dialog', { name: 'Exchange and refund days' }));
    fireEvent.click(sheet.getByRole('button', { name: '30' }));
    fireEvent.click(sheet.getByRole('button', { name: 'Exchange only' }));
    fireEvent.click(sheet.getByRole('button', { name: 'Add below' }));
    expect(page()).toContain('Exchanges within 30 days with this receipt. We exchange items');
    expect(page()).toContain('Thank you for shopping with us.');
    fireEvent.click(screen.getByRole('button', { name: 'Add this receipt' }));
    expect(screen.getByRole('alert').textContent).toContain('already have a receipt');
    expect(mocks.create).not.toHaveBeenCalled();
  });
});
