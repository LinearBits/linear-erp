// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { usePageShortcuts } from '@erp/components/pageKeys';

const announce = vi.hoisted(() => vi.fn());
const writes = vi.hoisted(() => ({
  toast: vi.fn(),
  cancel: vi.fn(),
  replace: vi.fn(),
  breakage: vi.fn(),
  outstanding: vi.fn(),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
  useToast: () => ({ push: writes.toast }),
}));

const reload = vi.fn();
const list: {
  data: unknown;
  error: string | null;
  retrying: boolean;
  pages: Record<number, unknown>;
} = {
  data: undefined,
  error: null,
  retrying: false,
  pages: {},
};
const opened: { error: string | null } = { error: null };
const FIGURES = {
  total: 3,
  active: 2,
  outstanding: 20,
  owedCards: 1,
  expiredValue: 35,
  expiredCards: 1,
  recognizedValue: 0,
  recognizedCards: 0,
  fresh: 0,
};
const figures: { data: unknown; error: string | null } = {
  data: FIGURES,
  error: null,
};
const resource = (data: unknown, error: string | null = null, retrying = false) => ({
  data,
  error: retrying ? null : error,
  errorStatus: null,
  loading: retrying,
  lastError: error,
  reload,
  updatedAt: data === undefined ? null : Date.now() - 120_000,
});

vi.mock('../lib/giftCardsApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/giftCardsApi')>()),
  useGiftCardFigures: () => resource(figures.data, figures.error),
  useGiftCardPage: (_status: string, _q: string, page: number) =>
    resource(list.pages[page] ?? list.data, list.error, list.retrying),
  useGiftCard: (cardId: string) => resource(undefined, cardId ? opened.error : null),
  useCardLedger: () => resource({ rows: [], cards: {} }),
  cancelGiftCard: writes.cancel,
  replaceGiftCard: writes.replace,
  recognizeGiftCardBreakage: writes.breakage,
  readGiftCardOutstanding: writes.outstanding,
  invalidateGiftCards: vi.fn(),
  useOpenDrawers: () => resource({ items: [], total: 0 }),
  useBalanceCheck: () => resource(undefined),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ label }: { readonly label: string }) => <input aria-label={label} />,
}));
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
      {actions}
      {children}
    </section>
  ),
}));

import GiftCardsPage from './GiftCardsPage';

const CARD = {
  id: 'g1',
  card_number: 'GC-0001',
  status: 'ACTIVE',
  balance: 20,
  initial_balance: 50,
};

afterEach(() => {
  cleanup();
  reload.mockClear();
  announce.mockClear();
  writes.toast.mockClear();
  writes.cancel.mockReset();
  writes.replace.mockReset();
  writes.breakage.mockReset();
  writes.outstanding.mockReset();
  list.data = undefined;
  list.error = null;
  list.retrying = false;
  list.pages = {};
  opened.error = null;
  figures.data = FIGURES;
  figures.error = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  const navigate = useNavigate();
  return (
    <>
      <output data-testid="search">{useLocation().search}</output>
      <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
        Go back
      </button>
    </>
  );
}

function Shortcuts() {
  const keys = usePageShortcuts().map((item) => `${item.key}: ${item.label}`);
  return <output data-testid="shortcuts">{keys.join(' | ')}</output>;
}

function pageTree(...at: readonly string[]) {
  return (
    <MemoryRouter initialEntries={at.length > 0 ? [...at] : ['/']}>
      <GiftCardsPage />
      <Search />
      <Shortcuts />
    </MemoryRouter>
  );
}

function renderPage(...at: readonly string[]) {
  return render(pageTree(...at));
}

const search = () => screen.getByTestId('search').textContent;

export {
  announce,
  CARD,
  figures,
  FIGURES,
  list,
  opened,
  pageTree,
  reload,
  renderPage,
  search,
  writes,
};
