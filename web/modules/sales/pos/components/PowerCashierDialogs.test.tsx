// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { buildGiftReceiptHtml, buildReceiptShareText, whatsappShareUrl } from '../lib/receiptShare';
import { CustomItemDialog } from './CustomItemDialog';
import { PosCommandPalette } from './PosCommandPalette';
import { PosShortcutsDialog } from './PosShortcutsDialog';
import { TaxExemptDialog } from './TaxExemptDialog';

vi.mock('./ManagerApproval', () => ({
  ManagerApproval: ({ onApproved }: { readonly onApproved: (token: string) => void }) => (
    <button tabIndex={0} type="button" onClick={() => onApproved('tok-tax-exempt-1')}>
      Approve PIN
    </button>
  ),
}));

afterEach(cleanup);

describe('receiptShare helpers', () => {
  it('formats plain-text share and WhatsApp link cleanly', () => {
    const text = buildReceiptShareText({
      storeName: 'Noor Shop',
      invoiceNumber: 'INV-1042',
      customer: 'Sara Ali',
      total: 125.5,
      currency: 'USD',
      lines: [
        { name: 'Cotton Shirt', quantity: 2, amount: 100 },
        { name: 'Gift wrap', quantity: 1, amount: 25.5 },
      ],
    });
    expect(text).toContain('Noor Shop');
    expect(text).toContain('Receipt #INV-1042');
    expect(text).toContain('Customer: Sara Ali');
    expect(text).toContain('Cotton Shirt');
    expect(text).toContain('Total:');
    const url = whatsappShareUrl(text, '+1 555 0100');
    expect(url.startsWith('https://wa.me/15550100?text=')).toBe(true);
  });

  it('builds a price-hidden Gift Receipt without monetary figures', () => {
    const html = buildGiftReceiptHtml({
      storeName: 'Noor Shop',
      invoiceNumber: 'INV-1042',
      total: 249.99,
      currency: 'USD',
      lines: [{ name: 'Silk Scarf', quantity: 1, amount: 249.99 }],
    });
    expect(html).toContain('Gift Receipt · Prices Hidden');
    expect(html).toContain('Silk Scarf');
    expect(html).not.toContain('249.99');
  });
});

describe('CustomItemDialog', () => {
  it('renders a right-hand templates rail, focuses price on pick, and adds a custom cart line', () => {
    const onAdd = vi.fn();
    const onClose = vi.fn();
    render(
      <CustomItemDialog open currency="USD" defaultTaxRate={10} onAdd={onAdd} onClose={onClose} />,
    );
    const rail = screen.getByRole('complementary', { name: 'Templates' });
    expect(rail).toBeTruthy();

    const deliveryBtn = screen.getByRole('button', { name: /Delivery fee/ });
    fireEvent.click(deliveryBtn);
    expect(deliveryBtn.getAttribute('aria-pressed')).toBe('true');

    const priceInput = screen.getByPlaceholderText('$0.00');
    expect(document.activeElement).toBe(priceInput);

    fireEvent.change(priceInput, { target: { value: '18.50' } });
    fireEvent.click(screen.getByRole('button', { name: /Add ·/ }));
    expect(onAdd).toHaveBeenCalledTimes(1);
    const added = onAdd.mock.calls[0]?.[0];
    expect(added.name).toBe('Delivery fee');
    expect(added.listPrice).toBe(18.5);
    expect(added.isCustom).toBe(true);
    expect(added.taxable).toBe(true);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('applies tax-free template fields and clears note when switching back to a taxable template', () => {
    const onAdd = vi.fn();
    render(
      <CustomItemDialog open currency="USD" defaultTaxRate={10} onAdd={onAdd} onClose={vi.fn()} />,
    );

    fireEvent.click(screen.getByRole('button', { name: /Customer deposit/ }));
    const taxSwitch = screen.getByRole('switch');
    expect(taxSwitch.getAttribute('aria-checked')).toBe('false');
    expect((screen.getByPlaceholderText('Shown on receipt line…') as HTMLInputElement).value).toBe(
      'Applied to final balance',
    );

    // Editing the description clears the active template highlight.
    const description = screen.getByPlaceholderText('e.g. Same-day courier delivery');
    fireEvent.change(description, { target: { value: 'Custom retainer' } });
    expect(
      screen.getByRole('button', { name: /Customer deposit/ }).getAttribute('aria-pressed'),
    ).toBe('false');

    // Picking a taxable template resets taxability and note cleanly.
    fireEvent.click(screen.getByRole('button', { name: /Gift wrap/ }));
    expect(taxSwitch.getAttribute('aria-checked')).toBe('true');
    expect((screen.getByPlaceholderText('Shown on receipt line…') as HTMLInputElement).value).toBe(
      '',
    );

    // Preserves quantity when switching templates and submits cleanly.
    fireEvent.click(screen.getByRole('button', { name: 'Increase quantity' }));
    fireEvent.click(screen.getByRole('button', { name: /Customer deposit/ }));
    fireEvent.change(screen.getByPlaceholderText('$0.00'), { target: { value: '25' } });
    fireEvent.click(screen.getByRole('button', { name: /Add ·/ }));
    expect(onAdd).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Customer deposit',
        quantity: 2,
        listPrice: 25,
        taxable: false,
        note: 'Applied to final balance',
      }),
    );
  });

  it('filters templates by search query and category pill', () => {
    render(
      <CustomItemDialog
        open
        currency="USD"
        defaultTaxRate={10}
        onAdd={vi.fn()}
        onClose={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Services', exact: true }));
    expect(screen.getByRole('button', { name: /Alteration/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Delivery fee/ })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'All', exact: true }));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'charity' } });
    expect(screen.getByRole('button', { name: /Donation/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Gift wrap/ })).toBeNull();
  });
});

describe('TaxExemptDialog', () => {
  it('requires a reason before showing Manager PIN approval and emits the verified override', () => {
    const onApply = vi.fn();
    const onClear = vi.fn();
    const onClose = vi.fn();
    render(
      <TaxExemptDialog
        open
        session={{ id: 'sess-1', register_name: 'Front Till' }}
        currentOverride={null}
        currentTaxAmount={14.2}
        money={(n) => `$${n.toFixed(2)}`}
        onApply={onApply}
        onClear={onClear}
        onClose={onClose}
      />,
    );
    expect(screen.queryByRole('button', { name: 'Approve PIN' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Diplomatic / Embassy exemption' }));
    fireEvent.change(screen.getByPlaceholderText('e.g. EX-2026-9941'), {
      target: { value: 'DIP-44' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Approve PIN' }));
    expect(onApply).toHaveBeenCalledWith({
      reason: 'Diplomatic / Embassy exemption',
      certificate: 'DIP-44',
      approvalToken: 'tok-tax-exempt-1',
    });
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});

describe('PosCommandPalette & PosShortcutsDialog', () => {
  it('filters actions and runs selected action via Enter', () => {
    const runPriceCheck = vi.fn();
    const onClose = vi.fn();
    render(
      <PosCommandPalette
        open
        actions={[
          {
            id: 'pc',
            label: 'Price check & stock',
            group: 'Lookup',
            shortcut: 'F3',
            icon: null,
            run: runPriceCheck,
          },
          {
            id: 'park',
            label: 'Park order',
            group: 'Cart',
            shortcut: 'F4',
            icon: null,
            run: vi.fn(),
          },
        ]}
        carts={[]}
        currency="USD"
        onResumeCart={vi.fn()}
        onAddProduct={vi.fn()}
        onClose={onClose}
      />,
    );
    const input = screen.getByLabelText('Search POS commands, parked carts, or products');
    fireEvent.change(input, { target: { value: 'price' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(runPriceCheck).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('renders keyboard cockpit shortcuts HUD', () => {
    render(<PosShortcutsDialog open onClose={vi.fn()} />);
    expect(screen.getByText('POS keyboard shortcuts')).toBeTruthy();
    expect(screen.getByText('F9')).toBeTruthy();
    expect(screen.getByText('⌘K / Ctrl+K')).toBeTruthy();
  });
});
