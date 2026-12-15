import { renderToString } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import CronStudio from './CronStudio';

describe('CronStudio', () => {
  it('renders the default schedule, its grid, and its checks before hydration', () => {
    const html = renderToString(<CronStudio />);
    expect(html).toMatch(/When it fires/);
    expect(html).toMatch(/What we checked/);
    expect(html).toMatch(/\*\/15 9-17 \* \* 1-5/);
    // The grid is a pure function of the string, so it renders in full.
    expect(html).toMatch(/Monday 09:00 — fires 4 times/);
    expect(html).toMatch(/class="erp-dev-tools dt-cron[^"]*"/);
  });
});
