/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from './pageKeys';
import { PeriodStepper } from './PeriodStepper';

afterEach(cleanup);

const press = (key: string) => {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
  document.body.dispatchEvent(event);
  return event;
};

describe('PeriodStepper shortcuts', () => {
  it('steps with , and . and goes to today with t, announced on its buttons', () => {
    const onStep = vi.fn();
    const onToday = vi.fn();
    let listed: ReturnType<typeof usePageShortcuts> = [];
    function Sheet() {
      listed = usePageShortcuts();
      return null;
    }
    render(
      <>
        <Sheet />
        <PeriodStepper label="Week 48" unit="week" onStep={onStep} onToday={onToday} shortcuts />
      </>,
    );
    press(',');
    press('.');
    press('t');
    expect(onStep.mock.calls).toEqual([[-1], [1]]);
    expect(onToday).toHaveBeenCalledTimes(1);
    expect(
      screen.getByRole('button', { name: 'Previous week' }).getAttribute('aria-keyshortcuts'),
    ).toBe(',');
    expect(
      screen.getByRole('button', { name: 'Next week' }).getAttribute('aria-keyshortcuts'),
    ).toBe('.');
    expect(screen.getByRole('button', { name: 'Today' }).getAttribute('aria-keyshortcuts')).toBe(
      't',
    );
    expect(listed).toEqual([
      { key: ',', label: 'Previous week' },
      { key: '.', label: 'Next week' },
      { key: 't', label: 'Today' },
    ]);
  });

  it('leaves a blocked step key unhandled', () => {
    const onStep = vi.fn();
    render(
      <PeriodStepper
        label="2026"
        unit="year"
        onStep={onStep}
        onToday={() => undefined}
        canStepForward={false}
        shortcuts
      />,
    );
    expect(press('.').defaultPrevented).toBe(false);
    expect(onStep).not.toHaveBeenCalled();
  });

  it('has no keys unless asked', () => {
    const onStep = vi.fn();
    render(<PeriodStepper label="Week 48" unit="week" onStep={onStep} onToday={() => undefined} />);
    press(',');
    expect(onStep).not.toHaveBeenCalled();
    expect(
      screen.getByRole('button', { name: 'Previous week' }).hasAttribute('aria-keyshortcuts'),
    ).toBe(false);
  });
});
