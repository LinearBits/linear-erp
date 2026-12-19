/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AlertError, formatAlertErrorDiagnostics } from './AlertError';
import { BannerStack, BannerStackCard, BannerStackProvider, useBannerStack } from './BannerStack';
import { buildErrorTroubleshootingPrompt, ErrorCodeTooltip } from './ErrorCodeTooltip';
import { FeatureBanner } from './FeatureBanner';
import { InformationBox } from './InformationBox';
import { NoPermission } from './NoPermission';
import { NoSearchResults } from './NoSearchResults';

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

function BannerSeeder() {
  const { addBanner, dismissBanner } = useBannerStack();
  return (
    <button tabIndex={0}
      type="button"
      onClick={() =>
        addBanner({
          id: 'b-1',
          priority: 10,
          content: (
            <BannerStackCard
              title="Close period"
              description="November closes tonight"
              onDismiss={() => dismissBanner('b-1')}
            />
          ),
        })
      }
    >
      Seed banner
    </button>
  );
}

describe('studio/feedback components', () => {
  it('BannerStack queues and dismisses banners', () => {
    render(
      <BannerStackProvider>
        <BannerSeeder />
        <BannerStack />
      </BannerStackProvider>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Seed banner' }));
    expect(screen.getByText('Close period')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss notification' }));
    expect(screen.queryByText('Close period')).toBeNull();
  });

  it('AlertError normalizes 503 and includes request/event IDs', () => {
    const diag = formatAlertErrorDiagnostics({
      subject: 'Invoice load',
      message: 'Failed',
      requestId: 'req-42',
    });
    expect(diag).toContain('Request ID: req-42');

    render(
      <AlertError
        subject="Ledger unavailable"
        error={{ message: 'Upstream 503 error' }}
        requestId="req-42"
        eventId="evt-7"
      />,
    );
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('503 Service Temporarily Unavailable');
    expect(alert.textContent).toContain('req-42');
    expect(alert.textContent).toContain('evt-7');
  });

  it('InformationBox expands and collapses details', () => {
    render(
      <InformationBox title="VAT rounding" description="Lines round half-up per tax rate." />,
    );
    expect(screen.queryByText(/Lines round half-up/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Expand details' }));
    expect(screen.getByText(/Lines round half-up/)).toBeTruthy();
  });

  it('NoPermission renders required permission code', () => {
    render(<NoPermission resourceText="run payroll" permission="payroll:execute" isFullPage />);
    expect(screen.getByRole('alert').textContent).toContain('run payroll');
    expect(screen.getByText('payroll:execute')).toBeTruthy();
  });

  it('NoSearchResults echoes query and calls onResetFilter', () => {
    const onReset = vi.fn();
    render(<NoSearchResults searchString="ACME" onResetFilter={onReset} />);
    expect(screen.getByRole('status').textContent).toContain('ACME');
    fireEvent.click(screen.getByRole('button', { name: 'Reset filter' }));
    expect(onReset).toHaveBeenCalledOnce();
  });

  it('ErrorCodeTooltip builds AI prompt and opens popover on click', () => {
    expect(buildErrorTroubleshootingPrompt('ERP-409', 'billing', 'Period locked')).toContain(
      'ERP-409',
    );
    render(
      <ErrorCodeTooltip errorCode="ERP-409" service="billing" description="Period is closed">
        <code>ERP-409</code>
      </ErrorCodeTooltip>,
    );
    const trigger = screen.getByRole('button', { name: /ERP-409/ });
    // Simulate real browser click sequence: pointerDown -> focus -> click.
    fireEvent.pointerDown(trigger);
    fireEvent.focus(trigger);
    fireEvent.click(trigger);
    expect(screen.getByRole('dialog', { name: 'Details for ERP-409' }).textContent).toContain(
      'Period is closed',
    );
    fireEvent.blur(trigger, { relatedTarget: null });
    expect(screen.queryByRole('dialog', { name: 'Details for ERP-409' })).toBeNull();
  });

  it('FeatureBanner persists dismissal in localStorage', () => {
    render(
      <FeatureBanner dismissable storageKey="erp-test-banner">
        <p>New label templates</p>
      </FeatureBanner>,
    );
    expect(screen.getByText('New label templates')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss announcement' }));
    expect(screen.queryByText('New label templates')).toBeNull();
    expect(window.localStorage.getItem('erp-test-banner')).toBe('true');
  });
});
