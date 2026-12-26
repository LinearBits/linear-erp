/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { DEFAULT_DASHBOARD_LAYOUT } from '../lib/dashboardLayout';
import { useDashboardDisplay } from '../hooks/useDashboardDisplay';
import { WidgetCatalogSheet } from './WidgetCatalogSheet';

function Harness() {
  const display = useDashboardDisplay();
  const [layout, setLayout] = useState(DEFAULT_DASHBOARD_LAYOUT);
  return (
    <>
      <output data-testid="display">{`${display.charts}/${display.comparisons}`}</output>
      <WidgetCatalogSheet
        open
        onClose={() => undefined}
        layout={layout}
        onChange={(change) => setLayout(change)}
        display={display}
      />
    </>
  );
}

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

describe('WidgetCatalogSheet display options', () => {
  it('turns charts and comparisons off and resets them with the layout', () => {
    render(<Harness />);
    const charts = screen.getByRole('switch', { name: 'Trend charts' });
    const compare = screen.getByRole('switch', { name: 'Compare with the previous period' });
    const reset = screen.getByRole('button', { name: 'Reset to default' });
    expect(charts.getAttribute('aria-checked')).toBe('true');
    expect(reset).toHaveProperty('disabled', true);

    fireEvent.click(charts);
    fireEvent.click(compare);
    expect(screen.getByTestId('display').textContent).toBe('false/false');
    expect(reset).toHaveProperty('disabled', false);

    fireEvent.click(reset);
    expect(screen.getByTestId('display').textContent).toBe('true/true');
    expect(charts.getAttribute('aria-checked')).toBe('true');
    expect(reset).toHaveProperty('disabled', true);
  });

  it('offers a reset once a widget is hidden', () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole('checkbox', { name: /Headline figures/ }));
    expect(screen.getByRole('button', { name: 'Reset to default' })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('hands focus to Done once a reset disables the reset button', async () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole('checkbox', { name: /Headline figures/ }));
    const reset = screen.getByRole('button', { name: 'Reset to default' });
    reset.focus();
    fireEvent.click(reset);
    expect(reset).toHaveProperty('disabled', true);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Done' })),
    );
  });

  it('keeps focus on a widget’s arrow as it moves down the list', async () => {
    render(<Harness />);
    const down = screen.getByRole('button', { name: 'Move Headline figures down' });
    down.focus();
    fireEvent.click(down);
    const rows = screen.getAllByRole('listitem');
    expect(rows[1]?.textContent).toContain('Headline figures');
    await waitFor(() => expect(document.activeElement).toBe(down));
  });
});
