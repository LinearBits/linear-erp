// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { WeekendDaysField } from './WeekendDaysField';

afterEach(cleanup);

describe('WeekendDaysField', () => {
  it('names the buttons as one group described by its hint', () => {
    render(<WeekendDaysField value={['friday']} disabled={false} onToggle={() => undefined} />);
    const group = screen.getByRole('group', { name: 'Weekend days' });
    expect(group.getAttribute('aria-describedby')).toBeTruthy();
    expect(document.getElementById(group.getAttribute('aria-describedby') ?? '')?.textContent).toBe(
      'Excluded from working-day leave counts.',
    );
    expect(screen.getByRole('button', { name: 'Friday' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    expect(screen.getByRole('button', { name: 'Sunday' }).getAttribute('aria-pressed')).toBe(
      'false',
    );
  });

  it('toggles only the day pressed, never a day from a click on the label', () => {
    const onToggle = vi.fn();
    render(<WeekendDaysField value={[]} disabled={false} onToggle={onToggle} />);
    expect(document.querySelector('label')).toBeNull();
    fireEvent.click(screen.getByText('Weekend days'));
    expect(onToggle).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Saturday' }));
    expect(onToggle).toHaveBeenCalledWith('saturday');
  });
});
