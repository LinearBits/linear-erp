// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { DenominationCounter, FloatPresets } from './DenominationCounter';

afterEach(cleanup);

describe('DenominationCounter', () => {
  it('increments denomination by +1 on click and +5 on Shift+click', () => {
    const onChange = vi.fn();
    render(<DenominationCounter currency="USD" count={{ '20': 1 }} onChange={onChange} />);

    const billBtn = screen.getByTitle(/Add \$20\.00/i);
    fireEvent.click(billBtn);
    expect(onChange).toHaveBeenLastCalledWith({ '20': 2 });

    fireEvent.click(billBtn, { shiftKey: true });
    expect(onChange).toHaveBeenLastCalledWith({ '20': 6 });
  });

  it('resets counts when Reset count is clicked', () => {
    const onChange = vi.fn();
    render(<DenominationCounter currency="USD" count={{ '10': 3 }} onChange={onChange} />);

    fireEvent.click(screen.getByRole('button', { name: /Reset count/i }));
    expect(onChange).toHaveBeenCalledWith({});
  });
});

describe('FloatPresets', () => {
  it('renders register default float once and fires onPick', () => {
    const onPick = vi.fn();
    render(<FloatPresets currency="USD" defaultFloat={200} active={200} onPick={onPick} />);

    const preset = screen.getByRole('button', { name: /\$200\.00.*Default/i });
    expect(preset.getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: /\$500\.00/i }));
    expect(onPick).toHaveBeenCalledWith(500);
  });
});
