/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { ErpRegistryProvider } from './ErpRegistry';
import { RoleAccessSheet } from './RoleAccessSheet';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({
    loading: false,
    data: {
      role: 'sales_manager',
      permissions: {
        invoices: { view: true, create: true, update: true, delete: false },
        journals: { view: false, create: false, update: false, delete: false },
      },
      companies: [{ id: 'c1', name: 'Acme Cairo', isDefault: true }],
      enabledModules: new Set(['sales', 'finance']),
    },
  }),
  useErpRole: () => 'sales_manager',
  useErpCompany: () => ({ id: 'c1', name: 'Acme Cairo', isDefault: true }),
  useErpCan: () => () => true,
}));

const MODULES: readonly PlatformModule[] = [
  {
    id: 'sales',
    suite: 'commerce',
    title: 'Sales',
    description: 'Sales module',
    category: 'Sales',
    icon: (() => null) as unknown as PlatformModule['icon'],
    entities: [
      {
        id: 'invoices',
        entity: 'Invoice',
        title: 'Invoices',
        noun: 'Invoice',
        resource: 'invoices',
        fields: [],
      },
    ],
  },
  {
    id: 'finance',
    suite: 'finance',
    title: 'Finance',
    description: 'Finance module',
    category: 'Finance',
    icon: (() => null) as unknown as PlatformModule['icon'],
    entities: [
      {
        id: 'journals',
        entity: 'JournalEntry',
        title: 'Journals',
        noun: 'Journal',
        resource: 'journals',
        fields: [],
      },
    ],
  },
];

afterEach(cleanup);

describe('RoleAccessSheet', () => {
  it('renders role header, summary, and filters areas by search and mode', () => {
    render(
      <ErpRegistryProvider modules={MODULES}>
        <RoleAccessSheet open onClose={() => undefined} />
      </ErpRegistryProvider>,
    );

    expect(screen.getByText('Sales Manager')).toBeTruthy();
    expect(screen.getByText('Acme Cairo')).toBeTruthy();
    expect(screen.getByText('Invoices')).toBeTruthy();
    expect(screen.getByText('Journals')).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Filter permissions'), { target: { value: 'invoice' } });
    expect(screen.getByText('Invoices')).toBeTruthy();
    expect(screen.queryByText('Journals')).toBeNull();
  });
});
