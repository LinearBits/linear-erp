/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PRODUCT_APPS } from '@/lib/products/productCatalog';

const state = vi.hoisted(() => ({
  jobsFlag: true,
  erp: true,
  selfServe: false,
  accountId: null as string | null,
  navigateToAppUrl: vi.fn(),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: state.accountId, loading: false }),
}));
vi.mock('@/platform/session/authContext', () => {
  const getAuth = () => ({
    userId: state.accountId,
    profile: state.accountId ? { email: 'member@linearbits.com', displayName: 'Member' } : null,
    isAnonymous: !state.accountId,
    loading: false,
    signOut: vi.fn(),
    authCallbackError: null,
    clearAuthCallbackError: vi.fn(),
  });
  return {
    useAuth: getAuth,
    useAuthOptional: getAuth,
  };
});
vi.mock('@/shell/auth/AuthButton', () => ({
  AuthButton: () => (
    <button tabIndex={0} type="button">
      Account menu
    </button>
  ),
}));
vi.mock('@/platform/config/useSiteConfigFeatures', () => ({
  useFeatureFlag: (key: string) => (key === 'jobs' ? state.jobsFlag : true),
  useFeatureFlagReader: () => (key: string) => (key === 'jobs' ? state.jobsFlag : true),
  useFeatureGate: () => true,
  useSiteContactEmail: () => 'hello@example.com',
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

import { AppHeaderProvider, useAppHeaderState } from '@/shell/AppHeaderContext';
import {
  PublicHomePage,
  PublicModulePage,
  PublicPricingPage,
  PublicProductOverviewPage,
  PublicSolutionPage,
} from './PublicSitePages';
import { PUBLIC_MODULES } from './data/modules';
import { PUBLIC_SOLUTIONS } from './data/solutions';
import { PublicSiteFrame } from './PublicSiteFrame';

function resetState() {
  state.jobsFlag = true;
  state.erp = true;
  state.selfServe = false;
  state.accountId = null;
  state.navigateToAppUrl.mockReset();
}

describe('Unified ERP LandingShell navigation', () => {
  beforeEach(resetState);
  afterEach(cleanup);

  it('renders unified platform pillar nav, Level 2/3 breadcrumbs, and ERP sub-nav', () => {
    window.history.replaceState(null, '', '/erp/solutions/wholesale');
    render(
      <MemoryRouter initialEntries={['/erp/solutions/wholesale']}>
        <PublicSiteFrame
          level={3}
          crumbs={[
            { label: 'LinearBits', href: '/company' },
            { label: 'Linear ERP', href: '/erp/site' },
            { label: 'Solutions', href: '/erp/solutions/retail' },
            { label: 'Wholesale & distribution' },
          ]}
        >
          Wholesale body
        </PublicSiteFrame>
      </MemoryRouter>,
    );

    const breadcrumb = within(screen.getByRole('navigation', { name: 'Breadcrumb' }));
    expect(breadcrumb.getByRole('link', { name: 'LinearBits' }).getAttribute('href')).toBe(
      '/company',
    );
    expect(breadcrumb.getByRole('link', { name: 'Linear ERP' }).getAttribute('href')).toBe(
      '/erp/site',
    );
    expect(breadcrumb.getByText('Wholesale & distribution')).toBeTruthy();

    const primaryNav = within(screen.getByRole('navigation', { name: 'Primary navigation' }));
    expect(primaryNav.getByRole('link', { name: 'Solutions' }).getAttribute('aria-current')).toBe(
      'page',
    );
    expect(screen.queryByRole('navigation', { name: 'Product sections' })).toBeNull();
  });

  it('suppresses the host AppHeader when showHeader is false', () => {
    function HeaderProbe() {
      const { variant } = useAppHeaderState();
      return <output data-testid="header-variant">{variant}</output>;
    }
    render(
      <AppHeaderProvider>
        <HeaderProbe />
        <MemoryRouter initialEntries={['/erp/interview/tok-1']}>
          <PublicSiteFrame showHeader={false}>Interview room</PublicSiteFrame>
        </MemoryRouter>
      </AppHeaderProvider>,
    );
    expect(screen.getByTestId('header-variant').textContent).toBe('none');
    expect(screen.getByRole('main').id).toBe('main-content');
  });

  it('switches from ERP to Learn through navigateToAppUrl', async () => {
    window.history.replaceState(null, '', '/erp/site');
    render(
      <MemoryRouter initialEntries={['/erp/site']}>
        <PublicSiteFrame>Body</PublicSiteFrame>
      </MemoryRouter>,
    );
    const header = within(screen.getByRole('banner'));
    fireEvent.click(header.getByRole('button', { name: /switch mode.*LinearBits ERP/i }));
    const learn = await screen.findByRole('menuitem', { name: 'LinearBits Learn' });
    expect(learn.getAttribute('href')).toBe('/');
    fireEvent.click(learn);
    expect(state.navigateToAppUrl).toHaveBeenCalledExactlyOnceWith('/');
  });
});

function renderHome() {
  return render(
    <MemoryRouter initialEntries={['/erp/site']}>
      <div>
        <PublicHomePage embedded />
      </div>
    </MemoryRouter>,
  );
}

describe('Level 2 ERP Overview (/erp & /erp/site)', () => {
  beforeEach(resetState);
  afterEach(cleanup);

  it('renders the leaning guide over the interactive Decision Engine React Flow canvas', async () => {
    renderHome();
    const character = screen.getByRole('img', { name: /Illustrated guide leaning over/i });
    expect(character).toBeTruthy();
    expect(screen.queryByText('Prof. Quest · Big O City')).toBeNull();

    const canvas = await screen.findByTestId('erp-decision-flow-canvas');
    expect(canvas.getAttribute('data-active-track')).toBe('ledger');

    fireEvent.click(screen.getByRole('button', { name: /Approval gate/i }));
    expect(canvas.getAttribute('data-active-track')).toBe('approval');

    fireEvent.click(screen.getByRole('button', { name: /Refuse & roll back/i }));
    expect(canvas.getAttribute('data-active-track')).toBe('block');
  });

  it('shows interactive live workflow sync preview with immediate transaction feedback', () => {
    renderHome();
    const demo = within(screen.getByTestId('erp-live-workflow-demo'));
    expect(demo.getByText('$12,400')).toBeTruthy();
    fireEvent.click(demo.getByRole('button', { name: /POS Sale/i }));
    expect(demo.getByText('$12,760')).toBeTruthy();
    expect(demo.getByText(/Double-entry revenue balanced/i)).toBeTruthy();
    fireEvent.click(demo.getByRole('button', { name: /Transfer Stock/i }));
    expect(demo.getByText(/Stock Transfer #T-904/i)).toBeTruthy();
  });

  it('evaluates dynamic rule threshold changes and hooks in the Decision Engine showcase', () => {
    renderHome();
    const rules = within(screen.getByTestId('erp-decision-rules-demo'));
    expect(rules.getByText('record.purchase_order.create')).toBeTruthy();
    // Default $7,800 is under the standard $10,000 limit
    expect(rules.getByText(/Auto-approved · Fields populated/i)).toBeTruthy();

    // Toggle the dynamic rule change ($10k -> $5k) and watch $7,800 route to Finance Director live
    fireEvent.click(rules.getByRole('button', { name: /Director limit \(\$10k → \$5k\)/i }));
    expect(rules.getByText(/Routed for Finance Director approval/i)).toBeTruthy();
    expect(rules.getByText(/Draft queued in Changes to approve/i)).toBeTruthy();

    // Switch hook to POS discount and verify atomic refusal above margin floor
    fireEvent.click(rules.getByRole('tab', { name: 'POS discount' }));
    expect(rules.getByText('action.pos.apply_discount')).toBeTruthy();
    fireEvent.click(rules.getByRole('button', { name: '32% off' }));
    expect(rules.getByText(/Refused \(422\) · Margin floor protected/i)).toBeTruthy();
  });

  it('keeps all modules and 4 industry solutions reachable and aligned with productCatalog', () => {
    renderHome();
    const modulesSection = within(
      screen.getByRole('region', {
        name: `All ${PUBLIC_MODULES.length} Linear ERP module groups`,
      }),
    );
    const moduleHrefs = modulesSection
      .getAllByRole('link')
      .map((l) => l.getAttribute('href'))
      .filter((h) => h && h.startsWith('/erp/product/'))
      .sort();
    expect(moduleHrefs).toEqual(PUBLIC_MODULES.map((mod) => `/erp/product/${mod.slug}`).sort());

    for (const app of PRODUCT_APPS.filter((a) => a.layer === 'erp')) {
      expect(moduleHrefs).toContain(`/erp${app.appPath}`);
    }

    const solutionsSection = within(screen.getByRole('region', { name: 'Industry solutions' }));
    const solutionHrefs = solutionsSection
      .getAllByRole('link')
      .map((l) => l.getAttribute('href'))
      .sort();
    expect(solutionHrefs).toEqual(PUBLIC_SOLUTIONS.map((s) => `/erp/solutions/${s.slug}`).sort());
  });

  it('validates demo name and renders DemoRequestPanel for signed-out visitors', () => {
    renderHome();
    expect(screen.getByRole('button', { name: 'Sign in to Linear ERP' })).toBeTruthy();
    const demoLink = screen.getByRole('link', { name: 'Request a demo' });
    expect(demoLink.getAttribute('href')).toBe('/erp/site#demo');

    const name = screen.getByLabelText('Full name');
    fireEvent.change(name, { target: { value: '   ' } });
    fireEvent.change(screen.getByLabelText('Work email'), {
      target: { value: 'demo@example.invalid' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Request a demo' }));
    expect(screen.getByRole('alert').textContent).toBe('Enter your full name.');
    expect(name.getAttribute('aria-invalid')).toBe('true');

    fireEvent.change(name, { target: { value: 'Ada Lovelace' } });
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('completely hides DemoRequestPanel and Sign in buttons when signed in', () => {
    state.accountId = 'member-1';
    state.selfServe = true;
    renderHome();
    expect(screen.queryByText(/Sign in to Linear ERP/i)).toBeNull();
    expect(screen.queryByRole('button', { name: /Request a demo/i })).toBeNull();
    expect(document.querySelector('#demo')).toBeNull();
    expect(
      screen
        .getAllByRole('link', { name: /Open ERP Workspace/i })
        .every((l) => l.getAttribute('href') === '/erp/workspace'),
    ).toBe(true);
    expect(
      screen.getAllByRole('link', { name: /Create company workspace/i })[0]?.getAttribute('href'),
    ).toBe('/erp/onboarding');
  });

  it('only offers demo form submission when ERP runtime is mounted', () => {
    state.erp = false;
    renderHome();
    expect(screen.queryByRole('button', { name: 'Request a demo' })).toBeNull();
    expect(
      screen.getByText(
        'Demos are currently unavailable. You can still explore all modules in the catalog.',
      ),
    ).toBeTruthy();
  });
});

describe('Level 3 ERP Modules, Solutions, and Pricing', () => {
  beforeEach(resetState);
  afterEach(cleanup);

  it('searches and filters modules on /erp/product and clears cleanly', () => {
    render(
      <MemoryRouter initialEntries={['/erp/product']}>
        <PublicProductOverviewPage />
      </MemoryRouter>,
    );
    const search = screen.getByRole<HTMLInputElement>('searchbox', {
      name: 'Search modules and capabilities',
    });
    fireEvent.change(search, { target: { value: 'nonexistent-xyz' } });
    expect(screen.getByText('No matching modules')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search.value).toBe('');
    expect(screen.getByRole('heading', { name: 'Point of Sale' })).toBeTruthy();
  });

  it('embeds consolidated feature capabilities inside /erp/product/:slug and hides demos when signed in', () => {
    state.accountId = 'member-1';
    render(
      <MemoryRouter initialEntries={['/erp/product/pos']}>
        <Routes>
          <Route path="/erp/product/:slug" element={<PublicModulePage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Point of Sale' })).toBeTruthy();
    expect(screen.getByText('Split and partial payments')).toBeTruthy();
    expect(document.getElementById('feature-split-tender-payments')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Request a demo/i })).toBeNull();
    expect(document.querySelector('#demo')).toBeNull();
    expect(
      screen.getAllByRole('link', { name: /Open Point of Sale/i })[0]?.getAttribute('href'),
    ).toBe('/erp/pos');
  });

  it('hides DemoRequestPanel and #demo links on /erp/pricing and /erp/solutions/:slug when signed in', () => {
    state.accountId = 'member-1';
    render(
      <MemoryRouter initialEntries={['/erp/pricing']}>
        <PublicPricingPage />
      </MemoryRouter>,
    );
    expect(document.querySelector('#demo')).toBeNull();
    expect(document.querySelector('a[href*="#demo"]')).toBeNull();
    expect(screen.queryByRole('button', { name: /Request a demo/i })).toBeNull();
    expect(screen.getAllByRole('link', { name: /Open ERP Workspace/i }).length).toBeGreaterThan(0);
    cleanup();

    render(
      <MemoryRouter initialEntries={['/erp/solutions/retail']}>
        <Routes>
          <Route path="/erp/solutions/:slug" element={<PublicSolutionPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Retail stores' })).toBeTruthy();
    expect(document.querySelector('#demo')).toBeNull();
    expect(screen.queryByRole('button', { name: /Request a demo/i })).toBeNull();
  });

  it('shows DemoRequestPanel on /erp/pricing for signed-out visitors', () => {
    render(
      <MemoryRouter initialEntries={['/erp/pricing']}>
        <PublicPricingPage />
      </MemoryRouter>,
    );
    expect(document.querySelectorAll('#demo')).toHaveLength(1);
    for (const [label, expected] of [
      ['Full name', 'name'],
      ['Work email', 'email'],
      ['Company name', 'company'],
      ['How can we help?', 'message'],
    ] as const) {
      const control = screen.getByLabelText(label);
      expect(control.getAttribute('id')).toBe(`demo-${expected}`);
      expect(control.getAttribute('name')).toBe(expected);
    }
    expect(
      screen
        .getAllByRole('link', { name: 'Request a demo' })
        .some((link) => link.getAttribute('href') === '/erp/pricing#demo'),
    ).toBe(true);
  });
});
