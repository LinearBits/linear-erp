import { Button } from '@linearbits/design/ui/formControls';
import { useAppHeader } from '@linearbits/shell-kit/chrome/AppHeaderContext';
import { useToast } from '@linearbits/shell-kit/chrome/ToastProvider';
import { toggleProductTheme, useProductTheme } from '@linearbits/shell-kit/config/productTheme';
import { useAuth } from '@linearbits/shell-kit/session/authContext';
import { LayersIcon, LayoutGridIcon, LogOutIcon, MoonIcon, SunIcon } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { NavLink, useMatch, useNavigate } from 'react-router-dom';
import { ERP_PATHS } from '@erp/erpPaths';

export function StandaloneWorkspaceHeader({ children }: { children: ReactNode }) {
  const { setActionsHost } = useAppHeader();
  const { signOut } = useAuth();
  const navigate = useNavigate();
  const directory = useMatch(`${ERP_PATHS.workspaces}/*`);
  const toast = useToast();
  const [pending, setPending] = useState(false);
  const dark = useProductTheme() === 'dark';
  const themeLabel = dark ? 'Switch to light theme' : 'Switch to dark theme';
  const ThemeIcon = dark ? SunIcon : MoonIcon;

  async function leave() {
    setPending(true);
    const result = await signOut();
    if (result.error) {
      setPending(false);
      toast.push(result.error, 'error');
      return;
    }
    navigate(ERP_PATHS.publicSite, { replace: true });
  }

  return (
    <header
      aria-label="Linear ERP workspace"
      className="flex min-h-[var(--studio-header-h)] shrink-0 items-center gap-0.5 border-b border-edge bg-studio px-1 [--app-header-control:var(--studio-control-h)] sm:gap-1 sm:px-2 [html[data-erp-focus=true]_&]:hidden [html[data-pos-register]_&]:hidden"
    >
      <nav aria-label="ERP navigation" className="flex shrink-0 items-center gap-0.5">
        <Button asChild className="px-1.5 font-semibold text-ink max-md:min-h-11">
          <NavLink to={ERP_PATHS.workspace} aria-label="Linear ERP home" title="Linear ERP home">
            <LayersIcon aria-hidden="true" className="size-4 text-accent" />
            <span>
              <span className="hidden lg:inline">Linear </span>ERP
            </span>
          </NavLink>
        </Button>
        <Button
          asChild
          className="px-2 aria-[current=page]:bg-panel2 aria-[current=page]:text-ink max-md:size-11"
        >
          <NavLink to={ERP_PATHS.apps} aria-label="Apps" title="Apps">
            <LayoutGridIcon aria-hidden="true" className="size-4" />
            <span className="hidden md:inline">Apps</span>
          </NavLink>
        </Button>
      </nav>
      <div className="flex min-w-0 flex-1 items-center text-sm text-ink2 max-[360px]:justify-center max-[360px]:[&_.truncate]:hidden">
        {directory ? <span aria-current="page">Workspaces</span> : children}
      </div>
      <div
        ref={setActionsHost}
        className="flex shrink-0 items-center empty:hidden max-lg:[&_[data-header-icon-action]]:min-w-11"
      />
      <Button
        size="icon"
        className="shrink-0 max-md:size-11"
        aria-label={themeLabel}
        title={themeLabel}
        onClick={() => toggleProductTheme('erp')}
      >
        <ThemeIcon aria-hidden="true" className="size-4" />
      </Button>
      <Button
        size="icon"
        className="shrink-0 max-md:size-11"
        aria-label="Sign out"
        title="Sign out"
        loading={pending}
        onClick={leave}
      >
        <LogOutIcon aria-hidden="true" className="size-4" />
      </Button>
    </header>
  );
}
