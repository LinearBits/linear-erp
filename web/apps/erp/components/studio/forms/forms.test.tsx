/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TwoOptionToggle } from './TwoOptionToggle';

afterEach(cleanup);

describe('studio/forms components', () => {
  it('TwoOptionToggle switches active option and respects disabled option', () => {
    const onChange = vi.fn();
    render(
      <TwoOptionToggle
        options={[
          { value: 'net', label: 'Net' },
          { value: 'gross', label: 'Gross', disabled: true, disabledReason: 'Locked' },
        ]}
        activeOption="net"
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Gross' }));
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Net' }).getAttribute('aria-pressed')).toBe('true');
  });
});
