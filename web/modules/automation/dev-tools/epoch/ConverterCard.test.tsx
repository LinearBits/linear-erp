// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { formatDate } from '@erp/kit/format';
import { ConverterCard } from './ConverterCard';
import { epochKey } from './sidebar-tools';
import { useEpochWorkspace } from './useEpochWorkspace';

const MOMENT = Date.UTC(2026, 10, 30, 14, 5);

function Converter() {
  const epoch = useEpochWorkspace();
  return <ConverterCard epoch={epoch} onFocus={() => undefined} />;
}

describe('ConverterCard', () => {
  afterEach(() => {
    cleanup();
    window.localStorage.clear();
  });

  it('jumps to UTC midnight of the selected moment', async () => {
    window.localStorage.setItem(epochKey('epoc-recents'), JSON.stringify([MOMENT]));
    render(<Converter />);
    const recents = await screen.findByRole('group', { name: 'Recently used moments' });
    fireEvent.click(within(recents).getByRole('button'));
    fireEvent.click(screen.getByRole('button', { name: 'UTC midnight' }));
    expect(screen.getByDisplayValue(String(Date.UTC(2026, 10, 30) / 1000))).toBeTruthy();
  });

  it('shows a recent moment as its day and 24-hour time, without the year', async () => {
    window.localStorage.setItem(epochKey('epoc-recents'), JSON.stringify([MOMENT]));
    render(<Converter />);
    const recents = await screen.findByRole('group', { name: 'Recently used moments' });
    const chip = within(recents).getByRole('button', {
      name: new RegExp(`^${formatDate(MOMENT, { year: false })} \\d{2}:\\d{2}$`),
    });
    expect(chip.getAttribute('title')).toBe(new Date(MOMENT).toISOString());
    expect(chip.textContent).not.toContain('2026');
  });
});
