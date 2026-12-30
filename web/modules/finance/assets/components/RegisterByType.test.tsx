/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactElement } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { registerSummary } from '../lib/depreciation';
import { RegisterByType } from './RegisterByType';

const saveBlob = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob }));
const renderRegister = (panel: ReactElement) => render(<MemoryRouter>{panel}</MemoryRouter>);

function resetPrefs() {
  act(() => updateErpPrefs(() => DEFAULT_ERP_PREFS));
}

beforeEach(() => {
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetPrefs();
});

afterEach(() => {
  cleanup();
  resetPrefs();
  resetAccountCloudStorageForTests();
  resetAccountSessionForTests();
});

const money = (value: number) => value.toFixed(2);

describe('RegisterByType', () => {
  it('sorts, drills into an asset type and exports the visible categories', async () => {
    const summary = registerSummary([
      { category: 'vehicles', status: 'active', purchase_cost: 1000, current_value: 200 },
      { category: 'computers', status: 'active', purchase_cost: 500, current_value: 500 },
      { category: 'furniture', status: 'disposed', purchase_cost: 300 },
    ]);
    renderRegister(
      <RegisterByType summary={summary} currency="KWD" countedFrom={null} money={money} />,
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Sort asset types' }), {
      target: { value: 'cost' },
    });
    expect(screen.getAllByRole('rowheader')[0]?.textContent).toBe('Vehicles');
    expect(screen.getByRole('link', { name: 'Vehicles' }).getAttribute('href')).toBe(
      '/erp/assets/register?f.category=vehicles&status=all',
    );
    fireEvent.click(screen.getByRole('switch', { name: 'Types not in use' }));
    fireEvent.click(screen.getByRole('button', { name: 'Download Register by type as CSV' }));
    const csv = await saveBlob.mock.calls[0]?.[0].text();
    expect(csv).toContain('Vehicles,1,1,KWD,1000.000,200.000,20.00');
    expect(csv).not.toContain('Furniture');
  });

  it('hides types with nothing in use when the viewer turns them off', () => {
    const summary = registerSummary([
      { category: 'vehicles', status: 'active', purchase_cost: 1000, current_value: 600 },
      { category: 'furniture', status: 'disposed', purchase_cost: 300 },
    ]);
    renderRegister(<RegisterByType summary={summary} countedFrom={null} money={money} />);
    expect(screen.getByRole('rowheader', { name: 'Furniture' })).toBeTruthy();

    fireEvent.click(screen.getByRole('switch', { name: 'Types not in use' }));

    expect(screen.queryByRole('rowheader', { name: 'Furniture' })).toBeNull();
    expect(screen.getByRole('rowheader', { name: 'Vehicles' })).toBeTruthy();
    expect(screen.getByRole('progressbar', { name: 'Vehicles: 60% of cost left' })).toBeTruthy();
  });

  it('notes a register cut short', () => {
    render(<RegisterByType summary={registerSummary([])} countedFrom={1000} money={money} />);
    expect(screen.getByText('No assets yet')).toBeTruthy();
    expect(screen.getByText(/Counted from the latest 1,000 assets/)).toBeTruthy();
  });

  it('shows loading rows, not the empty state, while the register is read', () => {
    render(
      <RegisterByType summary={registerSummary([])} countedFrom={null} loading money={money} />,
    );
    expect(screen.getByRole('status', { name: 'Loading the register' })).toBeTruthy();
    expect(screen.queryByText('No assets yet')).toBeNull();
  });

  it('offers a new asset from the empty register when the viewer may add one', () => {
    render(
      <MemoryRouter>
        <RegisterByType
          summary={registerSummary([])}
          countedFrom={null}
          createTo="/erp/assets/register?new=1"
          money={money}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('link', { name: 'New asset' }).getAttribute('href')).toBe(
      '/erp/assets/register?new=1',
    );
  });

  it('totals every type in a footer row', () => {
    const summary = registerSummary([
      { category: 'vehicles', status: 'active', purchase_cost: 1000, current_value: 600 },
      { category: 'computers', status: 'active', purchase_cost: 500, current_value: 500 },
      { category: 'furniture', status: 'disposed', purchase_cost: 300 },
    ]);
    renderRegister(<RegisterByType summary={summary} countedFrom={null} money={money} />);
    const total = screen.getByRole('rowheader', { name: 'All types' }).closest('tr');
    expect(total?.textContent).toContain('2 / 3');
    expect(total?.textContent).toContain('1500.00');
    expect(total?.textContent).toContain('1100.00');
    expect(screen.getByRole('progressbar', { name: 'All types: 73% of cost left' })).toBeTruthy();
  });

  it('offers the hidden types back when hiding them leaves nothing', () => {
    const summary = registerSummary([
      { category: 'furniture', status: 'draft', purchase_cost: 300 },
    ]);
    renderRegister(<RegisterByType summary={summary} countedFrom={null} money={money} />);
    fireEvent.click(screen.getByRole('switch', { name: 'Types not in use' }));
    expect(screen.getByText('No type has an asset in use')).toBeTruthy();
    expect(screen.queryByText('No assets yet')).toBeNull();

    const showTypes = screen.getByRole('button', { name: 'Show types not in use' });
    showTypes.focus();
    fireEvent.click(showTypes);

    expect(screen.getByRole('rowheader', { name: 'Furniture' })).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('switch', { name: 'Types not in use' }));
  });
});
