// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { PackageIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { ErpRegistryContext } from '@erp/components/registryContext';
import type { ErpEntitySurface } from '@erp/kit/entity';
import StartFromTemplatePage from './StartFromTemplatePage';

function surface(id: string, over: Partial<ErpEntitySurface> = {}): ErpEntitySurface {
  return {
    id,
    entity: id,
    title: id,
    noun: id,
    resource: id,
    titleField: 'name',
    allowCreate: true,
    fields: [
      { key: 'name', label: 'Name', type: 'text', required: true },
      { key: 'reorder_point', label: 'Reorder at', type: 'number' },
    ],
    ...over,
  };
}

const catalog: PlatformModule = {
  id: 'catalog',
  title: 'Catalog',
  description: 'What you sell.',
  icon: PackageIcon,
  category: 'Operations',
  entities: [
    surface('products', {
      title: 'Products',
      noun: 'Product',
      presets: [{ id: 'counted', label: 'Shop item, counted', values: { reorder_point: 10 } }],
      loadPresets: async () => [
        { id: 'fresh', label: 'Fresh food', description: 'Sold by batch.', values: {} },
      ],
    }),
    surface('units', {
      title: 'Units',
      noun: 'Unit',
      loadPresets: async () => [{ id: 'box', label: 'Box of 12', values: {} }],
    }),
    surface('broken', {
      title: 'Brands',
      loadPresets: () => Promise.reject(new Error('offline')),
    }),
    surface('plain', { title: 'Attributes' }),
  ],
};

function Where() {
  const { pathname, search } = useLocation();
  return <output aria-label="address">{`${pathname}${search}`}</output>;
}

function show(can: (permission?: string) => boolean = () => true, enabled = ['catalog']) {
  render(
    <MemoryRouter initialEntries={['/erp/templates/start']}>
      <ErpRegistryContext.Provider
        value={{ modules: [catalog], enabledModules: new Set(enabled), can }}
      >
        <StartFromTemplatePage />
        <Where />
      </ErpRegistryContext.Provider>
    </MemoryRouter>,
  );
}

const address = () => screen.getByLabelText('address').textContent;

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  resetErpResourcesForTests();
  resetTemplateLibrariesForTests();
  localStorage.clear();
});

describe('StartFromTemplatePage', () => {
  it('lists each kind with how many it has, and opens the form with the one picked', async () => {
    show();
    const kinds = within(screen.getByRole('navigation', { name: 'Kinds of record' }));
    expect(await kinds.findByRole('button', { name: 'Products 2' })).toBeTruthy();
    expect(kinds.getByRole('button', { name: 'Units 1' })).toBeTruthy();
    expect(kinds.getByRole('button', { name: 'Brands 0' })).toBeTruthy();
    expect(kinds.queryByRole('button', { name: /Attributes/ })).toBeNull();
    fireEvent.click(await screen.findByRole('button', { name: 'Fresh food' }));
    expect(address()).toBe('/erp/catalog/products?new=1&template=fresh');
  });

  it('counts and finds the first one of your own as soon as it is saved', async () => {
    show();
    await screen.findByRole('button', { name: 'Units 1' });
    const mine = templateLibrary('erp', 'entity:products');
    act(() => void mine.save({ title: 'Weekly box', payload: { reorder_point: 4 } }));
    expect(await screen.findByRole('button', { name: 'Products 3' })).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search every template' }), {
      target: { value: 'weekly' },
    });
    expect(screen.getByRole('link', { name: /Weekly box/ })).toBeTruthy();
  });

  it('shows another kind when it is chosen', async () => {
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'Units 1' }));
    expect(await screen.findByRole('button', { name: 'Box of 12' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Empty unit' }).getAttribute('href')).toBe(
      '/erp/catalog/units?new=1',
    );
  });

  it('offers the kinds as one picker where they do not fit beside the templates', async () => {
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (media) => Object.assign(new EventTarget(), { media, matches: false }) as MediaQueryList,
    );
    show();
    await screen.findByRole('option', { name: 'Units (1)' });
    expect(screen.queryByRole('navigation', { name: 'Kinds of record' })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Kind of record' }), {
      target: { value: 'catalog.units' },
    });
    expect(await screen.findByRole('button', { name: 'Box of 12' })).toBeTruthy();
  });

  it('searches every kind at once', async () => {
    show();
    await screen.findByRole('button', { name: 'Units 1' });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search every template' }), {
      target: { value: 'box' },
    });
    expect(screen.getByText('1 template found')).toBeTruthy();
    expect(screen.getByRole('link', { name: /Box of 12/ }).getAttribute('href')).toBe(
      '/erp/catalog/units?new=1&template=box',
    );
  });

  it('offers only what the viewer may add, in apps that are on', () => {
    show((permission) => permission !== 'products:create');
    expect(screen.queryByRole('button', { name: /^Products/ })).toBeNull();
    expect(screen.getByRole('button', { name: /^Units/ })).toBeTruthy();
    cleanup();
    show(() => true, ['sales']);
    expect(screen.getByText('Nothing to start from here')).toBeTruthy();
  });
});
