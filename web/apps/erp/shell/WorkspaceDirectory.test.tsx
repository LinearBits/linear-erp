/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { WorkspaceDirectory } from './WorkspaceDirectory';

const tenant = {
  tenantId: 'zurich',
  tenantName: 'Zürich Group',
  tenantCode: 'ZRH',
  erpUserId: '1',
  email: 'member@example.com',
  role: 'manager',
  enabledModules: [],
  companies: [
    { id: 'ch', name: 'Zürich', currency: 'CHF' },
    { id: 'de', name: 'Köln', code: 'CGN', currency: 'EUR' },
  ],
};
const tenants = [
  {
    ...tenant,
    tenantId: 'alpha',
    tenantName: 'Alpha',
    tenantCode: 'A',
    companies: [],
    lastLaunchedAt: '2026-03-16',
  },
  {
    ...tenant,
    tenantId: 'beta',
    tenantName: 'Beta',
    tenantCode: 'B',
    companies: [],
    lastLaunchedAt: '2026-04-16',
  },
  tenant,
];
function mount() {
  const onOpen = vi.fn();
  render(
    <WorkspaceDirectory
      workspaces={tenants}
      activeTenantId="zurich"
      activeCompanyId="ch"
      onOpen={onOpen}
    />,
  );
  return onOpen;
}
afterEach(cleanup);
describe('Workspace directory', () => {
  it('orders by active workspace, recent visit or name without mutating the response', () => {
    mount();
    const headings = () => screen.getAllByRole('heading').map((el) => el.textContent);
    expect(headings()).toEqual(['Zürich Group', 'Alpha', 'Beta']);
    fireEvent.click(screen.getByRole('button', { name: /Sort workspaces/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'last opened' }));
    expect(headings()).toEqual(['Beta', 'Alpha', 'Zürich Group']);
    fireEvent.click(screen.getByRole('button', { name: /Sort workspaces/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'name' }));
    expect(headings()).toEqual(['Alpha', 'Beta', 'Zürich Group']);
    fireEvent.click(screen.getByRole('button', { name: /Sort workspaces/i }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Descending' }));
    expect(headings()).toEqual(['Zürich Group', 'Beta', 'Alpha']);
    expect(tenants[0]?.tenantId).toBe('alpha');
  });

  it('does not combine terms from different companies and lets Escape clear a miss', () => {
    mount();
    const search = screen.getByRole('searchbox');
    fireEvent.change(search, { target: { value: 'chf CGN' } });
    expect(screen.getByText('No workspaces or companies match.')).toBeTruthy();
    fireEvent.keyDown(search, { key: 'Escape' });
    expect(screen.getAllByRole('heading')).toHaveLength(3);
    expect(document.activeElement).toBe(search);
  });

  it('keeps a chosen company across layouts and opens it only on confirmation', () => {
    const open = mount();
    const company = screen.getByRole<HTMLSelectElement>('combobox', {
      name: 'Company for Zürich Group',
    });
    const search = screen.getByRole('searchbox');
    fireEvent.change(search, { target: { value: 'zrh koln' } });
    expect(company.value).toBe('de');
    expect(screen.getByRole('status').textContent).toContain('1 of 3');
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(company.value).toBe('ch');
    fireEvent.change(company, { target: { value: 'de' } });
    const radio = screen.getByRole('radio', { name: 'List' });
    fireEvent.click(radio);
    expect(radio.getAttribute('aria-checked')).toBe('true');
    expect(company.value).toBe('de');
    expect(open).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Switch company' }));
    expect(open).toHaveBeenCalledWith({ tenantId: 'zurich', companyId: 'de' });
  });

  it('lists per-company subdomain links inside a shared tenant workspace', () => {
    const onOpen = vi.fn();
    render(
      <WorkspaceDirectory
        workspaces={[
          {
            ...tenant,
            tenantId: 'lb',
            tenantName: 'LinearBits',
            host: 'noor',
            companies: [
              { id: 'noor-co', name: 'Noor Shop', host: 'noor', currency: 'EGP' },
              { id: 'totsy-co', name: 'Totsy Joy', host: 'totsyjoy', currency: 'EGP' },
              { id: 'platform-co', name: 'LinearBits Platform', currency: 'USD' },
            ],
          },
        ]}
        activeTenantId="lb"
        activeCompanyId="noor-co"
        baseDomain="linearbits.com"
        onOpen={onOpen}
      />,
    );
    expect(screen.getByRole('link', { name: 'noor.linearbits.com/erp' }).getAttribute('href')).toBe(
      'https://noor.linearbits.com/erp',
    );
    expect(
      screen.getByRole('link', { name: 'totsyjoy.linearbits.com/erp' }).getAttribute('href'),
    ).toBe('https://totsyjoy.linearbits.com/erp');
    fireEvent.click(screen.getByRole('button', { name: 'Totsy Joy' }));
    expect(onOpen).toHaveBeenCalledWith({ tenantId: 'lb', companyId: 'totsy-co' });
    const select = screen.getByRole<HTMLSelectElement>('combobox', {
      name: 'Company for LinearBits',
    });
    fireEvent.click(screen.getByRole('button', { name: 'Actions for LinearBits' }));
    expect(screen.getByRole('menuitem', { name: 'POS Terminal' })).toBeTruthy();
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' });

    fireEvent.change(select, { target: { value: 'platform-co' } });
    fireEvent.click(screen.getByRole('button', { name: 'Actions for LinearBits' }));
    expect(screen.queryByRole('menuitem', { name: 'POS Terminal' })).toBeNull();
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' });
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'totsyjoy' } });
    expect(select).toHaveProperty('value', 'totsy-co');
  });

  it('filters workspaces by Type and Status via the FilterPopover', () => {
    const onOpen = vi.fn();
    render(
      <WorkspaceDirectory
        workspaces={[
          { ...tenants[0]!, tenantType: 'organization' },
          { ...tenants[1]!, tenantType: 'personal' },
          { ...tenants[2]!, tenantType: 'organization' },
        ]}
        activeTenantId="zurich"
        onOpen={onOpen}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Type' }));
    fireEvent.click(screen.getByLabelText('Personal'));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getAllByRole('heading').map((el) => el.textContent)).toEqual(['Beta']);
    expect(screen.getByRole('status').textContent).toContain('1 of 3');

    fireEvent.click(screen.getByRole('button', { name: /Type: Personal/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(screen.getAllByRole('heading')).toHaveLength(3);
  });
});
