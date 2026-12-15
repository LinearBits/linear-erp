import { LogIn } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';

/** Takes the workspace switcher's place for signed-out viewers: workspaces need an account. */
export function GuestSignIn({
  collapsed,
  onNavigate,
}: {
  readonly collapsed: boolean;
  readonly onNavigate?: (() => void) | undefined;
}) {
  return (
    <div className="erp-rail__identity flex shrink-0 flex-col gap-1.5 border-b border-edge">
      <button
        type="button"
        title={collapsed ? 'Sign in' : undefined}
        onClick={() => {
          onNavigate?.();
          openAuthDialog({ source: 'erp-rail' });
        }}
        className={cn(
          focusRing,
          RADIUS_CTRL,
          'erp-rail__workspace flex w-full items-center gap-2 text-start hover:bg-panel2',
          collapsed ? 'justify-center' : 'px-2',
        )}
      >
        <span
          aria-hidden="true"
          data-erp-hue="cyan"
          className={cn(chromeText.tight, 'erp-chip size-8 font-bold')}
        >
          <LogIn className="size-4" />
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
    </div>
  );
}
