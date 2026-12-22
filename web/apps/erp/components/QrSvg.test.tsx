/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { QrSvg } from './QrSvg';

afterEach(cleanup);

describe('QrSvg', () => {
  it('renders a scannable inline SVG QR code with an accessible label', () => {
    render(<QrSvg value="lb-badge:B-102" size={140} label="Staff QR badge" />);
    const img = screen.getByRole('img', { name: 'Staff QR badge' });
    expect(img.getAttribute('width')).toBe('140');
    expect(img.querySelector('path')?.getAttribute('d')).toContain('M');
  });

  it('renders nothing for an empty value', () => {
    const { container } = render(<QrSvg value="" />);
    expect(container.firstChild).toBeNull();
  });
});
