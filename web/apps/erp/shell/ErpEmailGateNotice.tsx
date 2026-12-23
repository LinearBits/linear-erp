import { useState, type MouseEvent } from 'react';
import { MailWarningIcon, XIcon } from 'lucide-react';
import { Admonition, Btn, chromeText, cn, focusRing, Notice } from '@linearbits/sdk/ui';
import { platformAuthRequest } from '@linearbits/shared/api/client';
import { navigateToAppUrl, pagePath } from '@/lib/navigation/appRoute';
import { useAuthOptional } from '@/platform/session/authContext';
import { humanizeRequestError, humanizeThrownError } from '@/shell/auth/humanizeRequestError';
import type { ErpEmailGate } from '@erp/platform/bridgeApi';

function openAccountSettings(event: MouseEvent<HTMLAnchorElement>): void {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)
    return;
  event.preventDefault();
  navigateToAppUrl(pagePath('profile'));
}

type ResendState = 'idle' | 'sending' | 'sent' | { readonly error: string };

/** Sends a fresh activation email, the way the app-wide activation banner does. */
function useResendActivation(): readonly [ResendState, () => void] {
  const [state, setState] = useState<ResendState>('idle');
  const resend = () => {
    setState('sending');
    void platformAuthRequest<{ ok: boolean }>('/api/auth/resend-activation', {
      method: 'POST',
      body: JSON.stringify({}),
    })
      .then((res) =>
        setState(
          res.ok ? 'sent' : { error: humanizeRequestError(res, 'Could not send the email.') },
        ),
      )
      .catch((err: unknown) =>
        setState({ error: humanizeThrownError(err, 'Could not send the email.') }),
      );
  };
  return [state, resend] as const;
}

/**
 * What a LinearBits account without a confirmed email needs to open company
 * workspaces: workspaces match people by verified email, so a phone or wallet
 * sign-in adds one, and an unconfirmed address is confirmed. `card` replaces
 * an error notice; `banner` sits above the shell without blocking Personal Mode.
 */
export function ErpEmailGateNotice({
  gate,
  onRetry,
  variant = 'card',
}: {
  readonly gate: ErpEmailGate;
  readonly onRetry: () => void;
  readonly variant?: 'card' | 'banner';
}) {
  const auth = useAuthOptional();
  const email = auth?.profile?.email?.trim() ?? '';
  const [resend, sendActivation] = useResendActivation();
  const [dismissed, setDismissed] = useState(false);
  const needsEmail = gate === 'email_required';
  const title = needsEmail
    ? 'Add an email to your LinearBits account'
    : 'Confirm your email to open company workspaces';
  const description = needsEmail
    ? 'Company workspaces find their members by email, and this account signs in without one. Add an email in your account settings, then try again.'
    : `Workspaces open once ${email || 'your email'} is confirmed. Use the link in your activation email, or send a new one.`;
  const settingsHref = pagePath('profile');
  const resendError = typeof resend === 'object' ? resend.error : null;

  const primary = needsEmail ? (
    <a
      href={settingsHref}
      onClick={openAccountSettings}
      className={cn(focusRing, 'font-semibold underline underline-offset-2')}
    >
      Open account settings
    </a>
  ) : resend === 'sent' ? (
    <span className="font-semibold">Sent — check your inbox, then try again.</span>
  ) : (
    <button
      tabIndex={0}
      type="button"
      disabled={resend === 'sending'}
      onClick={sendActivation}
      className={cn(focusRing, 'font-semibold underline underline-offset-2 disabled:opacity-60')}
    >
      {resend === 'sending' ? 'Sending…' : 'Resend activation email'}
    </button>
  );

  if (variant === 'banner') {
    if (dismissed) return null;
    return (
      <Admonition
        type="warning"
        flush
        role="status"
        icon={<MailWarningIcon aria-hidden="true" className="size-3.5" />}
        title={`${title}.`}
        description={
          <>
            {needsEmail ? 'Company workspaces find their members by email.' : null}
            {resendError ? <span className="ms-2 text-bad">{resendError}</span> : null}
          </>
        }
        className="shrink-0 border-b border-warn/30 px-4 py-2"
        actions={
          <>
            {primary}
            <button
              tabIndex={0}
              type="button"
              onClick={onRetry}
              className={cn(
                focusRing,
                'text-xs font-semibold text-ink underline underline-offset-2',
              )}
            >
              Try again
            </button>
            <button
              tabIndex={0}
              type="button"
              onClick={() => setDismissed(true)}
              aria-label="Dismiss"
              className={cn(
                focusRing,
                'grid size-6 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink',
              )}
            >
              <XIcon aria-hidden="true" className="size-3.5" />
            </button>
          </>
        }
      />
    );
  }

  return (
    <Notice
      className="mb-4"
      badge={needsEmail ? 'Email needed' : 'Confirm email'}
      badgeTone="warning"
      title={title}
      description={
        <>
          {description}
          {resendError ? <span className="mt-1 block text-bad">{resendError}</span> : null}
        </>
      }
      actions={
        <>
          {needsEmail ? (
            <a
              href={settingsHref}
              onClick={openAccountSettings}
              className={cn(
                focusRing,
                'inline-flex h-8 items-center rounded-[var(--radius)] bg-accent px-3 text-xs font-semibold text-accent-contrast',
              )}
            >
              Open account settings
            </a>
          ) : resend === 'sent' ? (
            <span className={cn(chromeText.xs, 'self-center font-medium text-good')}>
              Sent — check your inbox.
            </span>
          ) : (
            <Btn variant="primary" disabled={resend === 'sending'} onClick={sendActivation}>
              {resend === 'sending' ? 'Sending…' : 'Resend activation email'}
            </Btn>
          )}
          <Btn variant="ghost" onClick={onRetry}>
            Try again
          </Btn>
        </>
      }
    />
  );
}
