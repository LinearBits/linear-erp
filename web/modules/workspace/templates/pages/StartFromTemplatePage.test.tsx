// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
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
  const navigate = useNavigate();
  return (
    <>
      <output aria-label="address">{`${pathname}${search}`}</output>
      <button type="button" tabIndex={0} onClick={() => void navigate(-1)}>
        Back
      </button>
    </>
  );
}

function show(
  can: (permission?: string) => boolean = () => true,
  enabled = ['catalog'],
  search = '',
  modules = [catalog],
) {
  render(
    <MemoryRouter initialEntries={[`/erp/templates/start${search}`]}>
      <ErpRegistryContext.Provider value={{ modules, enabledModules: new Set(enabled), can }}>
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
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Template source' }), {
      target: { value: 'mine' },
    });
    expect(screen.getByRole('link', { name: /Weekly box/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: /Fresh food/ })).toBeNull();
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
    fireEvent.click(screen.getByRole('link', { name: /Box of 12/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(address()).toBe('/erp/templates/start?q=box');
    expect(screen.getByRole('link', { name: /Box of 12/ })).toBeTruthy();
  });

  it('offers only what the viewer may add, in apps that are on', () => {
    show((permission) => permission !== 'products:create');
    expect(screen.queryByRole('button', { name: /^Products/ })).toBeNull();
    expect(screen.getByRole('button', { name: /^Units/ })).toBeTruthy();
    cleanup();
    show(() => true, ['sales']);
    expect(screen.getByText('Nothing to start from here')).toBeTruthy();
  });

  it('combines app and source filters and clears them together', async () => {
    const sales = {
      ...catalog,
      id: 'sales',
      title: 'Sales',
      entities: [surface('orders', { presets: [{ id: 'new', label: 'New order', values: {} }] })],
    };
    show(() => true, ['catalog', 'sales'], '?app=sales&source=built-in', [catalog, sales]);
    expect(await screen.findByRole('link', { name: /New order/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: /Fresh food/ })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Template source' }), {
      target: { value: 'mine' },
    });
    expect(screen.queryByRole('link', { name: /New order/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(address()).toBe('/erp/templates/start');
    expect(await screen.findByRole('button', { name: 'Fresh food' })).toBeTruthy();
  });

  it('pages through all matches and restores the search after returning from a form', async () => {
    const many = {
      ...catalog,
      entities: [
        surface('products', {
          presets: Array.from({ length: 61 }, (_, i) => ({
            id: `item ${i + 1}`,
            label: `Stock ${i + 1}`,
            values: {},
          })),
        }),
      ],
    };
    show(() => true, ['catalog'], '?q=stock&source=built-in', [many]);
    expect(await screen.findByText('1–60 of 61 templates')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(address()).toBe('/erp/templates/start?q=stock&source=built-in&page=2');
    expect(screen.getByText('61–61 of 61 templates')).toBeTruthy();
    fireEvent.click(screen.getByRole('link', { name: /Stock 61/ }));
    expect(address()).toBe('/erp/catalog/products?new=1&template=item+61');
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(screen.getByRole('link', { name: /Stock 61/ })).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'App' }), {
      target: { value: 'catalog' },
    });
    expect(address()).not.toContain('page=');
    expect(screen.getByText('1–60 of 61 templates')).toBeTruthy();
  });

  it('keeps an unavailable kind from opening a different creation form', () => {
    show((permission) => permission !== 'products:create', ['catalog'], '?kind=catalog.products');
    expect(screen.getByText('This record type is unavailable')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Empty unit' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show available types' }));
    expect(screen.getByRole('link', { name: 'Empty unit' })).toBeTruthy();
  });
});
