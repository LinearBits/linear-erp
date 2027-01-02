// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const promotion = {
  id: 'p1',
  name: 'Winter sale',
  promotion_type: 'percentage',
  status: 'draft',
  discount_value: 10,
  applies_to: 'all',
  current_uses: 0,
  updated_at: '2026-11-30T10:00:00Z',
};

const reload = vi.fn();
const read: { data: unknown; error: string | null } = { data: promotion, error: null };
const updateEntity = vi.fn();
const runStep = vi.fn();
const denied = new Set<string>();

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.startsWith('entity:Promotion:rules:')
      ? { ...read, loading: false, reload, updatedAt: null }
      : { data: undefined, error: null, loading: false, reload: vi.fn(), updatedAt: null },
}));
vi.mock('@erp-platform/api/client', () => ({
  getEntity: vi.fn(),
  updateEntity: (...args: unknown[]) => updateEntity(...args),
  fetchEntitiesById: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/components/entityActions', () => ({
  callForRecord: (fn: string) => (record: unknown) => runStep(fn, record),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('../components/RulePreview', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../components/RulePreview')>();
  return {
    RulePreview: (props: Parameters<typeof actual.RulePreview>[0]) => {
      if (props.draft.discountValue === '13') throw new Error('Unlucky preview');
      return <actual.RulePreview {...props} />;
    },
  };
});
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import PromotionRulesPage from './PromotionRulesPage';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  reload.mockClear();
  updateEntity.mockReset();
  runStep.mockReset();
  denied.clear();
  read.data = promotion;
  read.error = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <p data-testid="where">{location.pathname}</p>;
}

function renderRules() {
  return render(
    <MemoryRouter initialEntries={['/erp/promotions/rules?id=p1']}>
      <Routes>
        <Route path="*" element={<PromotionRulesPage />} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

const percentOff = () => screen.getByRole('textbox', { name: 'Percent off' }) as HTMLInputElement;

describe('PromotionRulesPage', () => {
  it('previews a capped free-unit rule and exposes its cap for editing', () => {
    read.data = {
      ...promotion,
      promotion_type: 'buy_x_get_y',
      buy_quantity: 2,
      get_quantity: 1,
      max_discount_amount: 15,
    };
    renderRules();
    expect(screen.getByRole('textbox', { name: 'Most off one order' })).toHaveProperty(
      'value',
      '15',
    );
    fireEvent.change(screen.getByLabelText('Try a basket total'), { target: { value: '100' } });
    fireEvent.change(screen.getByLabelText('Eligible line total'), { target: { value: '70' } });
    fireEvent.change(screen.getByLabelText('Units on that line'), { target: { value: '7' } });
    expect(screen.getByText(/2 free.*15.00 off.*85.00 after discount/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Eligible line total'), { target: { value: '101' } });
    expect(screen.queryByText(/after discount/)).toBeNull();
  });

  it('restores cleared targeting without changing the saved offer', () => {
    read.data = { ...promotion, applies_to: 'products', product_ids: ['p1', 'p2'] };
    renderRules();
    fireEvent.click(screen.getByRole('button', { name: 'Clear products' }));
    expect(screen.queryByRole('list', { name: 'Chosen products' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Undo removal' }));
    expect(screen.getByRole('list', { name: 'Chosen products' }).children).toHaveLength(2);
    expect(screen.getByRole('button', { name: 'Save rules' })).toHaveProperty('disabled', true);
  });

  it('blocks a form submit and lifecycle changes in read-only mode', () => {
    denied.add('promotions:update');
    denied.add('promotions:edit');
    renderRules();
    fireEvent.submit(screen.getByRole('form', { name: 'Promotion rules' }));
    expect(updateEntity).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Launch' })).toBeNull();
    expect(percentOff()).toHaveProperty('disabled', true);
  });

  it('shows the stored rule in its fields and in words', () => {
    renderRules();
    expect(screen.getByRole('region', { name: 'Winter sale' })).toBeTruthy();
    expect(percentOff().value).toBe('10');
    expect(screen.getByRole('list', { name: 'The rule in words' }).textContent).toContain('off');
    expect(screen.getByRole('button', { name: 'Save rules' }).hasAttribute('disabled')).toBe(true);
  });

  it('puts a refused value on its own field and focuses it', () => {
    renderRules();
    fireEvent.change(percentOff(), { target: { value: '0' } });
    fireEvent.submit(screen.getByRole('form', { name: 'Promotion rules' }));
    expect(updateEntity).not.toHaveBeenCalled();
    const field = percentOff();
    expect(field.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(field.getAttribute('aria-describedby') ?? '')?.textContent).toBe(
      'A percentage off is above 0 and at most 100.',
    );
    expect(document.activeElement).toBe(field);
  });

  it('saves the rules once, with the button busy while it saves', async () => {
    let finish: () => void = () => undefined;
    updateEntity.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)));
    renderRules();
    fireEvent.change(percentOff(), { target: { value: '25' } });
    const save = screen.getByRole('button', { name: 'Save rules' });
    fireEvent.submit(screen.getByRole('form', { name: 'Promotion rules' }));
    fireEvent.submit(screen.getByRole('form', { name: 'Promotion rules' }));
    expect(updateEntity).toHaveBeenCalledTimes(1);
    expect(updateEntity.mock.calls[0]?.[2]).toMatchObject({ discount_value: 25 });
    expect(save.getAttribute('aria-busy')).toBe('true');
    finish();
    await waitFor(() => expect(save.getAttribute('aria-busy')).not.toBe('true'));
  });

  it('asks before leaving with unsaved rules, and leaves on confirm', () => {
    renderRules();
    fireEvent.change(percentOff(), { target: { value: '25' } });
    fireEvent.click(screen.getByRole('link', { name: 'All promotions' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Discard your changes?' });
    expect(screen.getByTestId('where').textContent).toBe('/erp/promotions/rules');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByTestId('where').textContent).toBe('/erp/promotions');
  });

  it('discards the edits after asking, and needs no prompt once they are put back', () => {
    renderRules();
    fireEvent.change(percentOff(), { target: { value: '25' } });
    fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog', { name: 'Discard your changes?' })).getByRole(
        'button',
        { name: 'Discard changes' },
      ),
    );
    expect(percentOff().value).toBe('10');

    fireEvent.change(percentOff(), { target: { value: '25' } });
    fireEvent.change(percentOff(), { target: { value: '10' } });
    expect(screen.queryByRole('button', { name: 'Discard' })).toBeNull();
    fireEvent.click(screen.getByRole('link', { name: 'All promotions' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByTestId('where').textContent).toBe('/erp/promotions');
  });

  it('keeps focus on the page when a step takes its own button away', async () => {
    runStep.mockResolvedValue({});
    const { rerender } = renderRules();
    const launch = screen.getByRole('button', { name: 'Launch' });
    launch.focus();
    fireEvent.click(launch);
    await waitFor(() => expect(runStep).toHaveBeenCalledWith('launchPromotion', promotion));
    await waitFor(() => expect(launch.getAttribute('aria-busy')).not.toBe('true'));
    read.data = { ...promotion, status: 'active' };
    launch.blur();
    rerender(
      <MemoryRouter initialEntries={['/erp/promotions/rules?id=p1']}>
        <Routes>
          <Route path="*" element={<PromotionRulesPage />} />
        </Routes>
        <Where />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('button', { name: 'Launch' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Pause' }));
  });

  it('keeps focus on a step while it runs and after it fails', async () => {
    let refuse: (reason: Error) => void = () => undefined;
    runStep.mockReturnValue(new Promise((_, reject) => (refuse = reject)));
    renderRules();
    const launch = screen.getByRole('button', { name: 'Launch' });
    launch.focus();
    fireEvent.click(launch);
    expect(runStep).toHaveBeenCalledTimes(1);
    expect(launch.hasAttribute('disabled')).toBe(false);
    expect(launch.getAttribute('aria-busy')).toBe('true');
    expect(screen.getByRole('button', { name: 'Cancel' }).hasAttribute('disabled')).toBe(true);
    fireEvent.click(launch);
    expect(runStep).toHaveBeenCalledTimes(1);
    refuse(new Error('The promotion has no discount.'));
    await waitFor(() => expect(launch.getAttribute('aria-busy')).not.toBe('true'));
    expect(document.activeElement).toBe(launch);
    expect(screen.getByRole('button', { name: 'Cancel' }).hasAttribute('disabled')).toBe(false);
  });

  it('names the way back in a lifecycle confirm apart from the step itself', () => {
    renderRules();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Cancel Winter sale?' });
    const confirm = within(dialog).getByRole('button', { name: 'Cancel promotion' });
    expect(confirm.getAttribute('data-variant')).toBe('danger');
    expect(within(dialog).queryByRole('button', { name: 'Cancel' })).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Keep promotion' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(runStep).not.toHaveBeenCalled();
  });

  it('shows the rule in words again once the draft changes after the preview failed', () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined);
    renderRules();
    fireEvent.change(percentOff(), { target: { value: '13' } });
    expect(screen.getByText('Could not show the preview.')).toBeTruthy();
    expect(screen.queryByRole('list', { name: 'The rule in words' })).toBeNull();
    fireEvent.change(percentOff(), { target: { value: '14' } });
    expect(screen.queryByText('Could not show the preview.')).toBeNull();
    expect(screen.getByRole('list', { name: 'The rule in words' }).textContent).toContain('14');
  });

  it('asks which promotion to open when none is given, with / to search', () => {
    render(
      <MemoryRouter initialEntries={['/erp/promotions/rules']}>
        <Routes>
          <Route path="*" element={<PromotionRulesPage />} />
        </Routes>
      </MemoryRouter>,
    );
    expect(screen.getByRole('region', { name: 'Rules and targeting' })).toBeTruthy();
    const search = screen.getByRole('combobox', { name: 'Promotion' });
    expect(search.getAttribute('aria-keyshortcuts')).toBe('/');
    fireEvent.keyDown(document.body, { key: '/' });
    expect(document.activeElement).toBe(search);
  });

  it('offers a retry when the promotion could not be read', () => {
    read.data = undefined;
    read.error = 'The server is away.';
    renderRules();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load this promotion.');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('renders expired and cancelled promotions read-only', () => {
    for (const status of ['expired', 'cancelled'] as const) {
      cleanup();
      read.data = { ...promotion, status };
      renderRules();
      expect(screen.queryByRole('button', { name: 'Save rules' })).toBeNull();
      expect(
        screen.getByText(`This promotion is ${status} and can no longer be edited.`),
      ).toBeTruthy();
    }
  });
});
