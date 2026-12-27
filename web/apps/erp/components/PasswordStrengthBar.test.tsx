/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { PasswordStrengthBar, scorePasswordStrength } from './PasswordStrengthBar';

afterEach(cleanup);

describe('PasswordStrengthBar', () => {
  it('scores password strength levels accurately and renders accessible meter', () => {
    expect(scorePasswordStrength('').level).toBe('empty');
    expect(scorePasswordStrength('abc').level).toBe('weak');
    expect(scorePasswordStrength('Abcd1234').level).toBe('good');
    expect(scorePasswordStrength('StrongPass!2026').level).toBe('strong');

    render(<PasswordStrengthBar password="StrongPass!2026" />);
    const meter = screen.getByRole('meter');
    expect(meter.getAttribute('aria-valuenow')).toBe('5');
    expect(screen.getByText('Strong')).toBeTruthy();
    expect(screen.getAllByText('(met)')).toHaveLength(4);
  });
});
