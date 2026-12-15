/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PRODUCT_APPS } from '@/lib/products/productCatalog';

const state = vi.hoisted(() => ({
  jobsFlag: true,
  jobsAudience: true,
  erp: true,
  selfServe: false,
  accountId: null as string | null,
  navigateToAppUrl: vi.fn(),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: state.accountId, loading: false }),
}));
vi.mock('@/hooks/useJobsAccess', () => ({
  useJobsAccess: () => state.jobsAudience,
}));
vi.mock('@/platform/config/useSiteConfigFeatures', () => ({
  useFeatureFlag: (key: string) => (key === 'jobs' ? state.jobsFlag : true),
}));
vi.mock('@/platform/config/siteConfigContext', () => ({
  useSiteConfig: () => ({
    config: { featureFlags: { erp: state.erp, erp_self_serve_workspaces: state.selfServe } },
    settled: true,
    configTrusted: true,
  }),
}));
vi.mock('@/lib/navigation/appRoute', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/navigation/appRoute')>()),
  navigateToAppUrl: state.navigateToAppUrl,
}));

import { PublicFeaturesIndexPage, PublicHomePage, PublicPricingPage } from './PublicSitePages';
import { PUBLIC_MODULES } from './data/modules';
import { PUBLIC_SOLUTIONS } from './data/solutions';
import { PublicSiteFrame } from './PublicSiteFrame';

describe('Public feature catalog', () => {
  afterEach(cleanup);

  it('announces an empty search and resets the category and query together', () => {
    render(
      <MemoryRouter initialEntries={['/erp/features']}>
        <PublicFeaturesIndexPage />
      </MemoryRouter>,
    );
    const search = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search features' });
    const finance = screen.getByRole('button', { name: 'Finance' });
    fireEvent.click(finance);
    fireEvent.change(search, { target: { value: 'missing-capability' } });
    expect(screen.getByText('No matching features')).toBeTruthy();
    expect(screen.queryByText('Payroll runs')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search.value).toBe('');
    expect(document.activeElement).toBe(search);
    expect(finance.getAttribute('aria-pressed')).toBe('false');
    expect(screen.getByText('Payroll runs')).toBeTruthy();
    expect(screen.getAllByText('Available').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Beta').length).toBeGreaterThan(0);
    expect(screen.queryByText('No matching features')).toBeNull();
  });
});

describe('Public site navigation', () => {
  afterEach(cleanup);

  it('reveals industry routes, marks the current solution, and restores focus on Escape', () => {
    render(
      <MemoryRouter initialEntries={['/erp/solutions/wholesale']}>
        <PublicSiteFrame>Wholesale</PublicSiteFrame>
      </MemoryRouter>,
    );
    const nav = within(screen.getByRole('navigation', { name: 'Public site navigation' }));
    const solutions = nav.getByRole('button', { name: 'Solutions' });
    for (const item of [...nav.getAllByRole('link'), solutions]) {
      expect(item.querySelector('svg[aria-hidden="true"]')).toBeTruthy();
    }
    expect(nav.queryByRole('link', { name: 'Retail stores' })).toBeNull();
    fireEvent.click(solutions);
    const wholesale = nav.getByRole('link', { name: 'Wholesale & distribution' });
    expect(wholesale.getAttribute('aria-current')).toBe('page');
    expect(nav.getByRole('link', { name: 'Overview' }).hasAttribute('aria-current')).toBe(false);
    fireEvent.keyDown(wholesale, { key: 'Escape' });
    expect(nav.queryByRole('link', { name: 'Retail stores' })).toBeNull();
    expect(document.activeElement).toBe(solutions);
  });
});

function renderHome() {
  return render(
    <MemoryRouter initialEntries={['/site']}>
      <main aria-label="Home">
        <PublicHomePage embedded />
      </main>
    </MemoryRouter>,
  );
}

describe('Public home calls to action', () => {
  beforeEach(() => {
    state.jobsFlag = true;
    state.jobsAudience = true;
    state.erp = true;
    state.selfServe = false;
    state.accountId = null;
    state.navigateToAppUrl.mockReset();
  });
  afterEach(cleanup);

  it('keeps every module and industry reachable from the overview', () => {
    renderHome();
    const destinations = (name: string) =>
      within(screen.getByRole('region', { name }))
        .getAllByRole('link')
        .map((link) => link.getAttribute('href'))
        .sort();

    expect(destinations('All modules')).toEqual(
      PUBLIC_MODULES.map((mod) => `/erp/product/${mod.slug}`).sort(),
    );
    expect(destinations('Industry solutions')).toEqual(
      PUBLIC_SOLUTIONS.map((solution) => `/erp/solutions/${solution.slug}`).sort(),
    );
  });

  it('uses the same module names and links as the shared ERP tiles', () => {
    renderHome();
    const directory = within(screen.getByRole('region', { name: 'All modules' }));
    for (const app of PRODUCT_APPS.filter((app) => app.layer === 'erp')) {
      expect(directory.getByRole('link', { name: app.name }).getAttribute('href')).toBe(
        `/erp${app.appPath}`,
      );
    }
  });

  it('explains a blank demo name and clears the error after correction', () => {
    renderHome();
    const name = screen.getByLabelText('Full name');
    fireEvent.change(name, { target: { value: '   ' } });
    fireEvent.change(screen.getByLabelText('Work email'), {
      target: { value: 'demo@example.invalid' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Request a demo' }));
    expect(screen.getByRole('alert').textContent).toBe('Enter your full name.');
    expect(name.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(name);
    fireEvent.change(name, { target: { value: 'Ada Lovelace' } });
    expect(screen.queryByRole('alert')).toBeNull();
    expect(name.getAttribute('aria-invalid')).not.toBe('true');
  });

  it('links to a real demo section when workspace creation is closed', () => {
    renderHome();
    expect(screen.getByRole('button', { name: 'Sign in to Linear ERP' })).toBeTruthy();
    const demo = screen.getByRole('link', { name: 'Request a demo' });
    expect(demo.getAttribute('href')).toBe('/erp#demo');
    expect(document.querySelector('#demo form')).toBeTruthy();
    expect(document.querySelector('a[href="/erp/onboarding"]')).toBeNull();
  });

  it('opens the existing workspace for members and offers setup when enabled', () => {
    state.accountId = 'member';
    state.selfServe = true;
    renderHome();
    expect(screen.queryByText('Create a LinearBits account')).toBeNull();
    expect(screen.queryByText('Sign in to Linear ERP')).toBeNull();
    expect(screen.getByRole('link', { name: 'Create workspace' }).getAttribute('href')).toBe(
      '/erp/onboarding',
    );
    expect(
      screen
        .getAllByRole('link', { name: 'Open workspace' })
        .every((link) => link.getAttribute('href') === '/erp/workspace'),
    ).toBe(true);
  });

  it('sends the starter plan to the pricing demo when provisioning is disabled', () => {
    render(
      <MemoryRouter initialEntries={['/erp/pricing']}>
        <PublicPricingPage />
      </MemoryRouter>,
    );
    expect(document.querySelector('a[href="/erp/onboarding"]')).toBeNull();
    expect(document.querySelectorAll('#demo')).toHaveLength(1);
    expect(
      screen
        .getAllByRole('link', { name: 'Request a demo' })
        .some((link) => link.getAttribute('href') === '/erp/pricing#demo'),
    ).toBe(true);
  });

  it('uses the application shell as its only main landmark', () => {
    renderHome();
    const main = screen.getByRole('main', { name: 'Home' });
    expect(screen.getAllByRole('main')).toEqual([main]);
  });

  it("opens Learn's landing at /home, the same URL its layer advertises", () => {
    renderHome();
    const learn = screen.getByRole('link', { name: 'LinearBits Learn' });
    expect(learn.getAttribute('href')).toBe('/home');
    fireEvent.click(learn);
    expect(state.navigateToAppUrl).toHaveBeenCalledExactlyOnceWith('/home');
  });

  it('links the Jobs layer only for viewers its route would admit', () => {
    renderHome();
    const jobs = screen.getByRole('link', { name: 'Linear Jobs' });
    expect(jobs.getAttribute('href')).toBe('/jobs');
    fireEvent.click(jobs);
    expect(state.navigateToAppUrl).toHaveBeenCalledWith('/jobs');
    cleanup();

    state.jobsAudience = false;
    renderHome();
    expect(screen.queryByRole('link', { name: 'Linear Jobs' })).toBeNull();
    cleanup();

    state.jobsAudience = true;
    state.jobsFlag = false;
    renderHome();
    expect(screen.queryByRole('link', { name: 'Linear Jobs' })).toBeNull();
  });

  it('only offers a demo request when ERP is available', () => {
    state.erp = false;
    renderHome();
    expect(screen.queryByRole('button', { name: 'Request a demo' })).toBeNull();
    expect(
      screen.getByText(
        'Demos are currently unavailable. You can still explore the modules and features.',
      ),
    ).toBeTruthy();
    cleanup();

    state.erp = true;
    renderHome();
    expect(screen.getByRole('button', { name: 'Request a demo' })).toBeTruthy();
  });
});
