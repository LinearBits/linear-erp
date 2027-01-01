/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { FileTextIcon, PackageIcon, ReceiptIcon, TruckIcon, UsersIcon } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SmartButtonsBar, type SmartButtonItem } from './SmartButtonsBar';

afterEach(cleanup);

describe('SmartButtonsBar', () => {
  it('renders up to 4 inline smart buttons and places extras in overflow menu', () => {
    const onClick = vi.fn();
    const items: SmartButtonItem[] = [
      { key: '1', icon: FileTextIcon, label: 'Invoices', value: 12, to: '/erp/sales/invoices' },
      { key: '2', icon: ReceiptIcon, label: 'Payments', value: 4, onClick },
      { key: '3', icon: PackageIcon, label: 'Shipments', value: 2, to: '/erp/inventory' },
      { key: '4', icon: TruckIcon, label: 'Deliveries', value: 1, to: '/erp/inventory/deliveries' },
      { key: '5', icon: UsersIcon, label: 'Contacts', value: 9, to: '/erp/customers' },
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

    // 5th item sits in hover-expandable overflow stack
    expect(screen.queryByText('Contacts')).toBeNull();
    const trigger = screen.getByTitle('More related screens');
    fireEvent.mouseEnter(trigger);
    expect(screen.getByText('Contacts')).toBeTruthy();
    fireEvent.mouseLeave(trigger);
    expect(screen.queryByText('Contacts')).toBeNull();
    fireEvent.click(trigger);
    expect(screen.getByText('Contacts')).toBeTruthy();
  });
});
