/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { httpStatusDescription, httpStatusTone, StatusCode } from './StatusCode';

afterEach(cleanup);

describe('StatusCode', () => {
  it('maps HTTP codes to descriptions and semantic tones', () => {
    expect(httpStatusDescription(200)).toBe('200 OK');
    expect(httpStatusDescription(429)).toBe('429 Too Many Requests');
    expect(httpStatusTone(201)).toBe('good');
    expect(httpStatusTone(404)).toBe('warn');
    expect(httpStatusTone(502)).toBe('bad');
    expect(httpStatusTone(0)).toBe('bad');

    render(<StatusCode code={502} />);
    const el = screen.getByTestId('status-code');
    expect(el.getAttribute('title')).toBe('502 Bad Gateway');
    expect(el.textContent).toBe('502');
  });
});
