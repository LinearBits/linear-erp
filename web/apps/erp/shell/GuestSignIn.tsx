import { LogInIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, SidebarTooltip } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';

/** Takes the workspace switcher's place for signed-out viewers: workspaces need an account. */
export function GuestSignIn({
  collapsed,
  showTooltips = collapsed,
  onNavigate,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly onNavigate?: (() => void) | undefined;
}) {
  return (
    <div className="erp-rail__identity flex shrink-0 flex-col border-b border-border-default">
      <SidebarTooltip label="Sign in" enabled={showTooltips}>
        <button
          tabIndex={0}
          type="button"
          onClick={() => {
            onNavigate?.();
            openAuthDialog({ source: 'erp-rail' });
          }}
          className={cn(
            focusRing,
            RADIUS_CTRL,
            'erp-rail__workspace flex w-full items-center gap-2 text-start transition-colors hover:bg-surface-200',
            collapsed ? 'justify-center px-0' : 'px-1.5',
          )}
        >
          <span
            aria-hidden="true"
            data-erp-hue="cyan"
            className={cn(chromeText.tight, 'erp-chip size-7 shrink-0 font-bold')}
          >
            <LogInIcon className="size-3.5" />
          </span>
          {collapsed ? (
            <span className="sr-only">Sign in</span>
          ) : (
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
                Sign in
              </span>
            </span>
          )}
        </button>
      </SidebarTooltip>
    </div>
  );
}
