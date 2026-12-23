import type { MouseEvent, ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { UserRoundCheckIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { navigateToAppUrl, pagePath } from '@/lib/navigation/appRoute';
import { erpModulePath } from '@erp/erpPaths';
import { ErpSection } from '@erp/components/PageKit';

const LINK_CLS = cn(focusRing, 'font-medium text-[var(--eh-ink)] hover:underline');

function openAccount(event: MouseEvent<HTMLAnchorElement>): void {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)
    return;
  event.preventDefault();
  navigateToAppUrl(pagePath('profile'));
}

/**
 * Read-only stand-in for the workspace's own sign-in settings (passwords,
 * single sign-on, two-step policy, sessions) while people sign in with their
 * LinearBits account. `stored` names a policy saved earlier: it is kept, and
 * said plainly not to apply, rather than silently dropped.
 */
export function LinearBitsSignInPanel({
  stored,
  children,
}: {
  readonly stored?: ReactNode;
  readonly children?: ReactNode;
}) {
  return (
    <ErpSection
      title="Signed in with LinearBits"
      icon={UserRoundCheckIcon}
      padded
      landmark
      bodyClassName={cn(chromeText.sm, 'flex flex-col gap-2 text-ink2')}
    >
      <p className="font-medium text-ink">
        Sign-in and sessions are managed by each person&apos;s LinearBits account.
      </p>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        People open this workspace from their LinearBits account, so passwords and signed-in devices
        are looked after there. LinearBits accounts have no two-step sign-in and no company sign-in
        yet. The workspace&apos;s own sign-in rules, its{' '}
        <Link to={erpModulePath('access', 'security')} className={LINK_CLS}>
          address allow-list
        </Link>{' '}
        and its{' '}
        <Link to={erpModulePath('access', 'api-keys')} className={LINK_CLS}>
          API keys
        </Link>{' '}
        apply here.
      </p>
      {stored ? <p className={cn(chromeText.xs, 'text-ink3')}>{stored}</p> : null}
      {children}
      <p className={chromeText.xs}>
        <a href={pagePath('profile')} onClick={openAccount} className={LINK_CLS}>
          Your LinearBits account security
        </a>
      </p>
    </ErpSection>
  );
}
