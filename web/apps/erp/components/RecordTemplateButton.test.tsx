/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { PackageIcon } from 'lucide-react';
import { afterEach, describe, expect, it } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { templateLibrary } from '@/lib/templates';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { recordTemplateSurface } from '@erp/kit/templateLinks';
import { RecordTemplateButton } from './RecordTemplateButton';
import { ErpRegistryContext } from './registryContext';

const surface: ErpEntitySurface = {
  id: 'products',
  entity: 'Product',
  title: 'Products',
  noun: 'Product',
  resource: 'product',
  titleField: 'name',
  allowCreate: true,
  fields: [
    { key: 'name', label: 'Name', type: 'text', required: true },
    { key: 'price', label: 'Price', type: 'money' },
    { key: 'reorder_point', label: 'Reorder at', type: 'number' },
  ],
};
const catalog: PlatformModule = {
  id: 'catalog',
  title: 'Catalog',
  description: 'What you sell.',
  icon: PackageIcon,
  category: 'Operations',
  entities: [surface],
};

function show(can: (permission?: string) => boolean = () => true) {
  render(
    <MemoryRouter>
      <ErpRegistryContext.Provider
        value={{ modules: [catalog], enabledModules: new Set(['catalog']), can }}
      >
        <RecordTemplateButton
          entity="Product"
          record={{ id: 'p1', name: 'Weekly vegetable box', price: 0, reorder_point: 10 }}
        />
      </ErpRegistryContext.Provider>
    </MemoryRouter>,
  );
}

afterEach(cleanup);

describe('RecordTemplateButton', () => {
  it('saves what repeats from the record, where its form will offer it', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Save template' }));
    const { items } = templateLibrary('erp', recordTemplateSurface(surface)).getState();
    expect(items.map((item) => item.payload)).toEqual([{ reorder_point: 10 }]);
  });

  it('is not there for someone who cannot add such a record', () => {
    show((permission) => permission !== 'product:create');
    expect(screen.queryByRole('button')).toBeNull();
  });
});
