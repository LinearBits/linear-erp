import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import {
  ArrowRightIcon,
  BriefcaseBusinessIcon,
  Building2Icon,
  CheckCircle2Icon,
  SendIcon,
  ShapesIcon,
  StoreIcon,
  WarehouseIcon,
} from 'lucide-react';
import { chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useAuthOptional } from '@/platform/session/authContext';
import { useAppHeader } from '@/shell/AppHeaderContext';
import { LandingShell } from '@/shell/landing/LandingShell';
import type { LandingCrumb, LandingSubNavItem } from '@/shell/landing/LandingBreadcrumb';
import { LandingLink } from '@/shell/landing/LandingPrimitives';
import { ERP_PATHS } from '@erp/erpPaths';
import { usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { submitDemoRequest } from '@erp/platform/publicApi';
import { useErpRuntimeMounted, useWorkspaceCreation } from '../erpRuntime';

const SOLUTION_ICONS = new Map([
  ['retail', StoreIcon],
  ['wholesale', WarehouseIcon],
  ['multi-location', Building2Icon],
  ['services', BriefcaseBusinessIcon],
]);

export function solutionIcon(slug: string) {
  return SOLUTION_ICONS.get(slug) ?? ShapesIcon;
}

/** Lightweight ERP public page title & social meta updater (avoids host-internal @/hooks import). */
export function useErpPageTitle(title: string, enabled = true, description?: string): void {
  useEffect(() => {
    if (!enabled || typeof document === 'undefined') return;
    const prevTitle = document.title;
    const fullTitle = `${title} · LinearBits`;
    document.title = fullTitle;

    const updates: Array<{ el: Element; attr: 'content' | 'href'; prev: string | null }> = [];
    const setAttr = (selector: string, attr: 'content' | 'href', next: string) => {
      const el = document.head.querySelector(selector);
      if (!el) return;
      updates.push({ el, attr, prev: el.getAttribute(attr) });
      el.setAttribute(attr, next);
    };

    const pageUrl = `${window.location.origin}${window.location.pathname}`;
    setAttr('meta[property="og:title"]', 'content', fullTitle);
    setAttr('meta[name="twitter:title"]', 'content', fullTitle);
    setAttr('meta[property="og:url"]', 'content', pageUrl);
    setAttr('link[rel="canonical"]', 'href', pageUrl);
    setAttr('meta[property="og:image:alt"]', 'content', 'Linear ERP — decision-driven operations');
    setAttr('meta[name="twitter:image:alt"]', 'content', 'Linear ERP — decision-driven operations');
    if (description) {
      setAttr('meta[name="description"]', 'content', description);
      setAttr('meta[property="og:description"]', 'content', description);
      setAttr('meta[name="twitter:description"]', 'content', description);
    }

    return () => {
      document.title = prevTitle;
      for (const { el, attr, prev } of updates) {
        if (prev === null) el.removeAttribute(attr);
        else el.setAttribute(attr, prev);
      }
    };
  }, [title, enabled, description]);
}

/** True when a verified LinearBits member is signed in (from either Pad or ERP session). */
export function useErpSignedIn(): { signedIn: boolean; loading: boolean } {
  const account = usePadAccountId();
  const auth = useAuthOptional();
  const loading = Boolean(account.loading || auth?.loading);
  const signedIn = Boolean(
    !loading && (account.id || (auth && !auth.isAnonymous && (auth.profile || auth.userId))),
  );
  return { signedIn, loading };
}

export function usePublicWorkspaceAction() {
  const runtime = useErpRuntimeMounted();
  const { selfServe } = useWorkspaceCreation();
  const { signedIn, loading } = useErpSignedIn();
  if (!runtime || loading) return null;
  if (signedIn) {
    return selfServe
      ? { to: ERP_PATHS.onboarding, label: 'Create company workspace' }
      : { to: ERP_PATHS.workspaces, label: 'Manage workspaces' };
  }
  return selfServe
    ? { to: ERP_PATHS.onboarding, label: 'Create workspace' }
    : { to: '#demo', label: 'Request a demo' };
}

export function PublicSiteFrame({
  children,
  showHeader = true,
  level = 2,
  crumbs,
}: {
  readonly children: ReactNode;
  readonly showHeader?: boolean | undefined;
  readonly compact?: boolean;
  readonly level?: 2 | 3;
  readonly crumbs?: readonly LandingCrumb[];
}) {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  useAppHeader({ variant: 'none', enabled: !showHeader });

  if (!showHeader) {
    return (
      <div
        key={pathname}
        className="erp-root flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-y-auto overscroll-contain bg-studio text-foreground"
      >
        <main id="main-content" tabIndex={-1} className="min-w-0 grow shrink-0 outline-none">
          {children}
        </main>
      </div>
    );
  }

  const onNavigate = (href: string, event?: MouseEvent<HTMLAnchorElement>) => {
    if (event) {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
        return;
      }
      event.preventDefault();
    }
    if (href === '/erp' || href.startsWith('/erp/') || href.startsWith('/erp#')) {
      void navigate(href);
    } else {
      navigateToAppUrl(href);
    }
  };

  const defaultCrumbs: readonly LandingCrumb[] = crumbs ?? [
    { label: 'LinearBits', href: '/company' },
    { label: 'Linear ERP' },
  ];

  const subNav: readonly LandingSubNavItem[] = [
    {
      label: 'Overview',
      href: ERP_PATHS.publicSite,
      active:
        pathname === ERP_PATHS.home ||
        pathname === ERP_PATHS.publicSite ||
        pathname === '/erp/welcome',
    },
    {
      label: 'Modules',
      href: ERP_PATHS.publicProduct,
      active: pathname === ERP_PATHS.publicProduct || pathname.startsWith('/erp/product/'),
    },
    {
      label: 'Solutions',
      href: '/erp/solutions/retail',
      active: pathname.startsWith('/erp/solutions'),
    },
    {
      label: 'Pricing',
      href: ERP_PATHS.publicPricing,
      active: pathname === ERP_PATHS.publicPricing,
    },
  ];

  return (
    <LandingShell
      level={level}
      pillar="erp"
      crumbs={defaultCrumbs}
      subNav={level === 3 ? subNav : undefined}
      onNavigate={onNavigate}
      className="erp-root"
      testId="erp-public-shell"
    >
      {children}
    </LandingShell>
  );
}

/**
 * Signed-in replacement for cold demo request forms across all ERP public pages.
 */
export function ErpSignedInActionBand({
  heading = 'Ready to work in Linear ERP?',
  moduleHref,
  moduleLabel,
}: {
  readonly heading?: string;
  readonly moduleHref?: string;
  readonly moduleLabel?: string;
}) {
  const { selfServe } = useWorkspaceCreation();
  const navigate = useNavigate();
  const onNavigate = (href: string, event?: MouseEvent<HTMLAnchorElement>) => {
    if (event) {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
        return;
      }
      event.preventDefault();
    }
    void navigate(href);
  };

  return (
    <section
      aria-label="Open ERP workspace"
      className="lb-card flex flex-wrap items-center justify-between gap-4 p-5 sm:p-6"
    >
      <div className="max-w-2xl">
        <h2 className="text-base font-bold text-foreground">{heading}</h2>
        <p className="mt-1 text-xs text-foreground-light">
          {selfServe
            ? 'You’re signed in with your LinearBits account. Open your workspace or set up a company directly.'
            : 'You’re signed in with your LinearBits account. Open your workspace or check invitations in Workspaces.'}
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <LandingLink
          href={moduleHref ?? ERP_PATHS.workspace}
          onNavigate={onNavigate}
          className="lb-btn lb-btn--primary lb-btn--sm"
        >
          <span>{moduleLabel ? `Open ${moduleLabel}` : 'Open ERP Workspace'}</span>
          <ArrowRightIcon className="size-3.5" aria-hidden="true" />
        </LandingLink>
        <Link
          to={selfServe ? ERP_PATHS.onboarding : ERP_PATHS.workspaces}
          className="lb-btn lb-btn--ghost lb-btn--sm"
        >
          <Building2Icon className="size-3.5" aria-hidden="true" />
          <span>{selfServe ? 'Create company workspace' : 'Switch workspace'}</span>
        </Link>
      </div>
    </section>
  );
}

/**
 * Cold-visitor ERP demo form. Defense-in-depth: strictly returns `null` when
 * the viewer is signed in or while session state is still resolving.
 */
export function DemoRequestPanel({
  heading = 'Request a Linear ERP demo',
  compact = false,
}: {
  readonly heading?: string;
  readonly compact?: boolean;
}) {
  const { signedIn, loading } = useErpSignedIn();
  const toast = useToast();
  const panel = useRef<HTMLElement>(null);
  const location = useLocation();
  useEffect(() => {
    if (location.hash === '#demo') panel.current?.scrollIntoView({ block: 'start' });
  }, [location]);
  const runtimeMounted = useErpRuntimeMounted();
  const nameInput = useRef<HTMLInputElement>(null);
  const [name, setName] = useState('');
  const [nameInvalid, setNameInvalid] = useState(false);
  const [email, setEmail] = useState('');
  const [company, setCompany] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);

  if (loading || signedIn) return null;

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      setNameInvalid(true);
      nameInput.current?.focus();
      return;
    }
    if (!email.trim() || busy) return;
    setBusy(true);
    try {
      await submitDemoRequest({
        name: name.trim(),
        email: email.trim(),
        company: company.trim() || undefined,
        message: message.trim() || undefined,
      });
      setSent(true);
      toast.push('Demo request received — we will follow up shortly.', 'success');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not send request.', 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <section
      id="demo"
      ref={panel}
      className={cn(
        'lb-card scroll-mt-20',
        compact ? 'grid gap-4 p-5 lg:grid-cols-[1fr_2.4fr] lg:gap-6' : 'p-6',
      )}
    >
      <div>
        <h2 className="text-base font-bold text-foreground">
          {runtimeMounted ? heading : 'Linear ERP demos'}
        </h2>
        {runtimeMounted && !sent && (
          <p className={cn(chromeText.sm, 'mt-1 text-foreground-light')}>
            Share your team size and priority modules so we can walk you through a tailored setup.
          </p>
        )}
      </div>
      {!runtimeMounted ? (
        <p role="status" className={cn(chromeText.sm, 'text-foreground-lighter')}>
          Demos are currently unavailable. You can still explore all modules in the catalog.
        </p>
      ) : sent ? (
        <div
          role="status"
          className="flex items-center gap-2 rounded-lg border border-border-brand bg-surface-75 px-4 py-3 text-sm text-foreground"
        >
          <CheckCircle2Icon className="size-4 shrink-0 text-accent" aria-hidden="true" />
          Thanks, {name.trim()}! We received your request.
        </div>
      ) : (
        <form
          onSubmit={(e) => void onSubmit(e)}
          className={cn('grid gap-3', compact ? 'sm:grid-cols-3' : 'mt-4 sm:grid-cols-2')}
        >
          <div>
            <Field label="Full name">
              <TextInput
                id="demo-name"
                name="name"
                ref={nameInput}
                autoComplete="name"
                maxLength={120}
                value={name}
                aria-invalid={nameInvalid}
                aria-describedby={nameInvalid ? 'demo-name-error' : undefined}
                onChange={(e) => {
                  setName(e.target.value);
                  if (e.target.value.trim()) setNameInvalid(false);
                }}
                required
              />
            </Field>
            {nameInvalid && (
              <p id="demo-name-error" role="alert" className="mt-1 text-xs text-bad">
                Enter your full name.
              </p>
            )}
          </div>
          <Field label="Work email">
            <TextInput
              id="demo-email"
              name="email"
              type="email"
              autoComplete="email"
              maxLength={254}
              pattern=".+@.+[.].+"
              title="Enter a work email such as name@company.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
            />
          </Field>
          <Field label="Company name">
            <TextInput
              id="demo-company"
              name="company"
              autoComplete="organization"
              maxLength={200}
              value={company}
              onChange={(e) => setCompany(e.target.value)}
            />
          </Field>
          <div className="col-span-full flex flex-col items-start gap-3 md:flex-row md:items-end">
            <div className="w-full">
              <Field label="How can we help?">
                <TextArea
                  id="demo-message"
                  name="message"
                  rows={2}
                  maxLength={4000}
                  value={message}
                  onChange={(e) => setMessage(e.target.value)}
                  placeholder="Which workflows or modules would you like to see?"
                />
              </Field>
            </div>
            <button
              tabIndex={0}
              type="submit"
              disabled={busy}
              className="lb-btn lb-btn--primary shrink-0 disabled:cursor-not-allowed disabled:opacity-60"
            >
              <SendIcon className="size-3.5" aria-hidden="true" />
              <span>{busy ? 'Sending…' : 'Request a demo'}</span>
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
