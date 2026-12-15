/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { FileText, Package, Receipt, Truck, Users } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SmartButtonsBar, type SmartButtonItem } from './SmartButtonsBar';

afterEach(cleanup);

describe('SmartButtonsBar', () => {
  it('renders up to 4 inline smart buttons and places extras in overflow menu', () => {
    const onClick = vi.fn();
    const items: SmartButtonItem[] = [
      { key: '1', icon: FileText, label: 'Invoices', value: 12, to: '/erp/sales/invoices' },
      { key: '2', icon: Receipt, label: 'Payments', value: 4, onClick },
      { key: '3', icon: Package, label: 'Shipments', value: 2, to: '/erp/inventory' },
      { key: '4', icon: Truck, label: 'Deliveries', value: 1, to: '/erp/inventory/deliveries' },
      { key: '5', icon: Users, label: 'Contacts', value: 9, to: '/erp/customers' },
    ];
    render(
      <MemoryRouter>
        <SmartButtonsBar items={items} />
      </MemoryRouter>,
    );
    expect(screen.getByText('Invoices')).toBeTruthy();
    expect(screen.getByText('12')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Payments/i }));
    expect(onClick).toHaveBeenCalledTimes(1);

    // 5th item sits in overflow menu
    expect(screen.queryByText('Contacts')).toBeNull();
    fireEvent.click(screen.getByTitle('More related screens'));
    expect(screen.getByText('Contacts')).toBeTruthy();
  });
});
