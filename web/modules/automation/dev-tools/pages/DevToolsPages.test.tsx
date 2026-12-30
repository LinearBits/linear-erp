// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const storage = vi.hoisted(() => ({ stopHydration: vi.fn(), sync: vi.fn() }));

vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <h1>{title}</h1>
      <div role="toolbar" aria-label="Page actions">
        {actions}
      </div>
      {children}
    </section>
  ),
}));
vi.mock('@/styles/ensureWorkspaceCss', () => ({
  ensureReactFlowCssLoaded: () => Promise.resolve(),
  ensureReactFlowCssLoadedWithRetry: () => Promise.resolve(),
}));
vi.mock('../shared/storage', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shared/storage')>()),
  subscribeDevToolsCloudHydration: () => storage.stopHydration,
  syncDevToolsToCloud: storage.sync,
}));

import CronPage from './CronPage';
import DevToolsHubPage from './DevToolsHubPage';
import EpochPage from './EpochPage';
import UuidGuidePage from './UuidGuidePage';
import UuidPage from './UuidPage';

function renderAt(page: ReactNode) {
  return render(<MemoryRouter>{page}</MemoryRouter>);
}

describe('developer tool pages', () => {
  afterEach(() => {
    cleanup();
    window.localStorage.clear();
    storage.stopHydration.mockReset();
    storage.sync.mockReset();
  });

  it('opens every tool and the guide from the hub', () => {
    renderAt(<DevToolsHubPage />);
    const tools = screen.getByRole('list', { name: 'Developer tools' });
    const hrefs = within(tools)
      .getAllByRole('link')
      .map((link) => link.getAttribute('href'));
    expect(hrefs).toEqual(['/erp/dev-tools/cron', '/erp/dev-tools/epoch', '/erp/dev-tools/uuid']);
    const guides = screen.getByRole('list', { name: 'Reference guides' });
    expect(
      within(guides)
        .getByRole('link', { name: /UUID guide/ })
        .getAttribute('href'),
    ).toBe('/erp/dev-tools/uuid/guide');
  });

  it('opens a shared guide-only search without showing tool matches', () => {
    render(
      <MemoryRouter initialEntries={['/?kind=guide&q=uuid']}>
        <DevToolsHubPage />
      </MemoryRouter>,
    );
    expect(screen.getAllByRole('link')).toHaveLength(1);
    expect(screen.getByRole('link', { name: /UUID guide/ })).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Resource type'), { target: { value: 'tool' } });
    expect(screen.getByRole('link', { name: /UUID forge/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: /UUID guide/ })).toBeNull();
  });

  it('searches tools and guides and restores the full list when cleared', () => {
    renderAt(<DevToolsHubPage />);
    const search = screen.getByLabelText('Search developer tools');
    fireEvent.change(search, { target: { value: 'guide' } });
    expect(screen.getByRole('link', { name: /UUID guide/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: /Epoch time/ })).toBeNull();
    fireEvent.change(search, { target: { value: 'missing-tool' } });
    expect(screen.getByText('No matching tools or guides')).toBeTruthy();
    fireEvent.change(search, { target: { value: '' } });
    expect(screen.getAllByRole('link')).toHaveLength(4);
  });

  it('shows the cron builder with its controls in the page header and syncs on leave', () => {
    const { unmount } = renderAt(<CronPage />);
    const header = screen.getByRole('toolbar', { name: 'Page actions' });
    expect(within(header).getByRole('combobox', { name: 'Target platform' })).toBeTruthy();
    expect(within(header).getByRole('combobox', { name: 'Schedule timezone' })).toBeTruthy();
    expect(
      (screen.getByRole('textbox', { name: 'Cron expression' }) as HTMLInputElement).value,
    ).toBe('*/15 9-17 * * 1-5');
    expect(screen.getByRole('heading', { name: 'When it fires' })).toBeTruthy();
    unmount();
    expect(storage.stopHydration).toHaveBeenCalledTimes(1);
    expect(storage.sync).toHaveBeenCalled();
  });

  it('holds the epoch board behind a loading frame until its stylesheet is ready', async () => {
    renderAt(<EpochPage />);
    expect(screen.getByLabelText('Loading Epoch time')).toBeTruthy();
    expect(await screen.findByText('Start with a moment.')).toBeTruthy();
    const header = screen.getByRole('toolbar', { name: 'Page actions' });
    expect(
      within(header)
        .getByRole('button', { name: 'Open command palette' })
        .getAttribute('aria-keyshortcuts'),
    ).toBe('K');
  });

  it('opens the UUID board with a link to its guide', async () => {
    renderAt(<UuidPage />);
    expect(await screen.findByText('Mint an identifier.')).toBeTruthy();
    const header = screen.getByRole('toolbar', { name: 'Page actions' });
    expect(
      within(header)
        .getByRole('link', { name: /Guide & FAQ/ })
        .getAttribute('href'),
    ).toBe('/erp/dev-tools/uuid/guide');
    expect(
      within(header).getByRole('button', { name: 'Mint' }).getAttribute('aria-keyshortcuts'),
    ).toBe('N');
  });

  it('shows the UUID guide with a way back to the forge', () => {
    renderAt(<UuidGuidePage />);
    expect(screen.getByRole('heading', { level: 1, name: 'UUID guide' })).toBeTruthy();
    expect(screen.getByRole('link', { name: /Open UUID forge/ }).getAttribute('href')).toBe(
      '/erp/dev-tools/uuid',
    );
    expect(screen.getByRole('navigation', { name: 'Guide sections' })).toBeTruthy();
  });
});
