// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { FileIcon } from 'lucide-react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it } from 'vitest';
import type { EntitySurface, PlatformModule } from '@linearbits/sdk';
import { ErpRegistryContext } from '@erp/components/registryContext';
import { PIVOT_ENTITIES } from '../lib/pivotCatalog';
import { PivotRelationships } from './PivotRelationships';

const available = PIVOT_ENTITIES.filter((source) =>
  ['customers', 'sales-orders', 'invoices'].includes(source.id),
);
const ref = (key: string, label: string, refEntity: string) => ({
  type: 'ref' as const,
  key,
  label,
  refEntity,
});
const surfaces: EntitySurface[] = [
  {
    id: 'directory',
    entity: 'Customer',
    title: 'Customers',
    noun: 'Customer',
    resource: 'customers',
    fields: [],
  },
  {
    id: 'orders',
    entity: 'SalesOrder',
    title: 'Sales orders',
    noun: 'Sales order',
    resource: 'sales_orders',
    fields: [ref('customer_id', 'Customer', 'Customer')],
  },
  {
    id: 'invoices',
    entity: 'Invoice',
    title: 'Invoices',
    noun: 'Invoice',
    resource: 'invoices',
    fields: [ref('sales_order_id', 'Sales order', 'SalesOrder')],
  },
];
const modules: PlatformModule[] = ['customers', 'sales'].map((id) => ({
  id,
  title: id,
  description: id,
  icon: FileIcon,
  category: 'Sales',
  backendModules: [id],
  entities: surfaces.filter((s) => (id === 'customers') === (s.entity === 'Customer')),
}));

afterEach(cleanup);

function show(denied?: string) {
  const reportEntity = available.find((source) => source.id === 'customers')!;
  render(
    <MemoryRouter>
      <ErpRegistryContext.Provider
        value={{
          modules,
          enabledModules: new Set(['sales', 'customers']),
          can: (permission) => permission !== denied,
        }}
      >
        <PivotRelationships available={available} reportEntity={reportEntity} />
      </ErpRegistryContext.Provider>
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByText('Record relationships'));
}

it('traces customer to order to invoice, with field labels, focus, and a record-list destination', () => {
  show();
  fireEvent.click(screen.getByRole('button', { name: 'Sales orders Customer' }));
  expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'Sales orders' }));
  fireEvent.click(screen.getByRole('button', { name: 'Invoices Sales order' }));
  expect(screen.getByRole('link', { name: 'Open records' }).getAttribute('href')).toBe(
    '/erp/sales/invoices',
  );
  fireEvent.change(screen.getByLabelText('Find a related record type'), {
    target: { value: 'customer' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Customers', exact: true }));
  expect(screen.getByRole('heading', { name: 'Customers' })).toBeTruthy();
});
it('excludes sources the viewer cannot open from search and both sides of an edge', () => {
  show('invoices:view');
  fireEvent.click(screen.getByRole('button', { name: 'Sales orders Customer' }));
  expect(screen.queryByRole('button', { name: /Invoices/ })).toBeNull();
  fireEvent.change(screen.getByLabelText('Find a related record type'), {
    target: { value: 'invoices' },
  });
  expect(screen.getByRole('status').textContent).toBe('No matching record types.');
});
