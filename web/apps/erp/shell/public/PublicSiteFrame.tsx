import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from 'react';
import { Link, useLocation } from 'react-router-dom';
import {
  ArrowLeft,
  ArrowRight,
  BriefcaseBusiness,
  Building2,
  CheckCircle2,
  ChevronDown,
  CircleDollarSign,
  House,
  Layers,
  LayoutGrid,
  Menu,
  Send,
  Shapes,
  Store,
  Warehouse,
  X,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { useAppHeader } from '@/shell/AppHeaderContext';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useMediaQuery } from '@/lib/utils/useMediaQuery';
import { ERP_PATHS } from '@erp/erpPaths';
import { usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { submitDemoRequest } from '@erp/platform/publicApi';
import { useErpRuntimeMounted, useWorkspaceCreation } from '../erpRuntime';
import { PUBLIC_SOLUTIONS } from './data/solutions';

const NAV_LINKS = [
  { to: ERP_PATHS.home, label: 'Overview', Icon: House },
  { to: ERP_PATHS.publicProduct, label: 'Modules', Icon: Layers },
  { to: ERP_PATHS.publicFeatures, label: 'Features', Icon: LayoutGrid },
  { to: '/erp/solutions', label: 'Solutions', Icon: Shapes },
  { to: ERP_PATHS.publicPricing, label: 'Pricing', Icon: CircleDollarSign },
] as const;

const SOLUTION_ICONS = new Map([
  ['retail', Store],
  ['wholesale', Warehouse],
  ['multi-location', Building2],
  ['services', BriefcaseBusiness],
]);

export function solutionIcon(slug: string) {
  return SOLUTION_ICONS.get(slug) ?? Shapes;
}

const LEGAL_LINKS = [
  { to: '/erp/legal/privacy', label: 'Privacy Policy' },
  { to: '/erp/legal/terms', label: 'Terms of Service' },
  { to: '/erp/legal/security', label: 'Security' },
  { to: '/erp/legal/cookies', label: 'Cookies' },
] as const;

export function usePublicWorkspaceAction() {
  const runtime = useErpRuntimeMounted();
  const { selfServe } = useWorkspaceCreation();
  if (!runtime) return null;
  return selfServe
    ? { to: ERP_PATHS.onboarding, label: 'Create workspace' }
    : { to: `${ERP_PATHS.home}#demo`, label: 'Request a demo' };
}

function PublicSiteHeader({ pathname }: { readonly pathname: string }) {
  const [open, setOpen] = useState(false);
  const [solutionsOpen, setSolutionsOpen] = useState(false);
  const compact = useMediaQuery('(width < 64rem)');
  const headerRef = useRef<HTMLElement>(null);
  const navRef = useRef<HTMLElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  const solutionsButton = useRef<HTMLButtonElement>(null);
  const solutionsItem = useRef<HTMLLIElement>(null);
  const solutionsId = useId();
  const action = usePublicWorkspaceAction();
  const hiddenNav = compact && !open;

  const closeMenu = useCallback(() => {
    setOpen(false);
    setSolutionsOpen(false);
  }, []);

  useEffect(() => {
    closeMenu();
    if (compact && navRef.current?.contains(document.activeElement)) {
      menuButton.current?.focus({ preventScroll: true });
    }
  }, [closeMenu, compact]);

  useEffect(() => {
    if (!open && !solutionsOpen) return;
    const closeOutside = (event: PointerEvent) => {
      if (!(event.target instanceof Node)) return;
      if (!headerRef.current?.contains(event.target)) {
        closeMenu();
      } else if (!solutionsItem.current?.contains(event.target)) {
        setSolutionsOpen(false);
      }
    };
    document.addEventListener('pointerdown', closeOutside);
    return () => document.removeEventListener('pointerdown', closeOutside);
  }, [closeMenu, open, solutionsOpen]);

  return (
    <header
      ref={headerRef}
      className="erp-public-header sticky top-0 z-30 shrink-0 border-b bg-[var(--studio-rail,var(--surface))] pt-[env(safe-area-inset-top)] pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)]"
      onKeyDown={(event) => {
        if (event.key !== 'Escape' || (!open && !solutionsOpen)) return;
        event.preventDefault();
        if (solutionsOpen) {
          setSolutionsOpen(false);
          solutionsButton.current?.focus();
        } else {
          closeMenu();
          menuButton.current?.focus();
        }
      }}
    >
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-x-4 px-4 sm:px-6 lg:flex-nowrap">
        <Link
          to={ERP_PATHS.home}
          className={cn(
            focusRing,
            'erp-public-header__brand inline-flex shrink-0 items-center gap-2 rounded text-ink',
          )}
        >
          <span className="grid size-7 place-items-center rounded-md bg-accent/10 text-accent">
            <Layers className="size-4" aria-hidden="true" />
          </span>
          <span className="text-sm font-semibold tracking-tight">Linear ERP</span>
        </Link>
        <button
          ref={menuButton}
          type="button"
          className={cn(
            focusRing,
            'grid size-11 shrink-0 place-items-center rounded-lg text-ink2 hover:bg-panel2 lg:hidden',
          )}
          aria-label={open ? 'Close navigation menu' : 'Open navigation menu'}
          aria-expanded={open}
          aria-controls="erp-public-navigation"
          onClick={() => (open ? closeMenu() : setOpen(true))}
        >
          {open ? (
            <X aria-hidden="true" className="size-5" />
          ) : (
            <Menu aria-hidden="true" className="size-5" />
          )}
        </button>
        <nav
          ref={navRef}
          id="erp-public-navigation"
          aria-label="Public site navigation"
          data-mobile-expanded={open}
          inert={hiddenNav}
          aria-hidden={hiddenNav || undefined}
          className="erp-public-navigation flex w-full min-w-0 flex-1 basis-full flex-col gap-2 overflow-y-auto overscroll-contain border-t border-edge py-2 lg:basis-auto lg:flex-row lg:items-center lg:justify-between lg:gap-3 lg:overflow-visible lg:border-0 lg:py-0"
        >
          <ul className="flex flex-col gap-1 lg:flex-row">
            {NAV_LINKS.map((item) => {
              const { Icon } = item;
              const current =
                pathname === item.to ||
                (item.to === ERP_PATHS.home &&
                  (pathname === ERP_PATHS.publicSite || pathname === '/erp/welcome'));
              const withinSection =
                !current && item.to !== ERP_PATHS.home && pathname.startsWith(`${item.to}/`);
              const navClass = cn(
                focusRing,
                chromeText.sm,
                'erp-public-nav__link flex items-center gap-1.5 px-2.5 font-medium whitespace-nowrap text-ink2 transition-colors hover:bg-panel2 hover:text-ink',
              );
              if (item.to === '/erp/solutions') {
                return (
                  <li
                    className="relative"
                    ref={solutionsItem}
                    key={item.to}
                    onBlur={(event) => {
                      if (!event.currentTarget.contains(event.relatedTarget))
                        setSolutionsOpen(false);
                    }}
                  >
                    <button
                      ref={solutionsButton}
                      type="button"
                      className={cn(navClass, 'w-full text-start')}
                      aria-expanded={solutionsOpen}
                      aria-controls={solutionsId}
                      aria-current={withinSection ? 'location' : undefined}
                      onClick={() => setSolutionsOpen((value) => !value)}
                      onKeyDown={(event) => {
                        if (event.key !== 'ArrowDown') return;
                        event.preventDefault();
                        setSolutionsOpen(true);
                        requestAnimationFrame(() => {
                          const submenu = document.getElementById(solutionsId);
                          (
                            submenu?.querySelector<HTMLElement>('[aria-current="page"]') ??
                            submenu?.querySelector<HTMLElement>('a')
                          )?.focus();
                        });
                      }}
                    >
                      <Icon aria-hidden="true" className="erp-public-nav__icon size-4" />
                      {item.label}
                      <ChevronDown
                        aria-hidden="true"
                        className="erp-public-nav__chevron ms-auto size-3.5"
                      />
                    </button>
                    <ul
                      id={solutionsId}
                      className="erp-public-nav__submenu"
                      hidden={!solutionsOpen}
                      inert={!solutionsOpen}
                      aria-hidden={!solutionsOpen || undefined}
                    >
                      {PUBLIC_SOLUTIONS.map((solution) => {
                        const to = `${item.to}/${solution.slug}`;
                        const SolutionIcon = solutionIcon(solution.slug);
                        return (
                          <li key={solution.slug}>
                            <Link
                              to={to}
                              aria-current={pathname === to ? 'page' : undefined}
                              onClick={closeMenu}
                              className={cn(focusRing, 'erp-public-nav__solution')}
                            >
                              <SolutionIcon
                                aria-hidden="true"
                                className="size-4 shrink-0 text-accent"
                              />
                              {solution.title}
                            </Link>
                          </li>
                        );
                      })}
                    </ul>
                  </li>
                );
              }
              return (
                <li key={item.to}>
                  <Link
                    to={item.to}
                    aria-current={current ? 'page' : withinSection ? 'location' : undefined}
                    className={navClass}
                  >
                    <Icon aria-hidden="true" className="erp-public-nav__icon size-4" />
                    {item.label}
                  </Link>
                </li>
              );
            })}
          </ul>
          <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-3 lg:shrink-0 lg:flex-nowrap lg:border-0 lg:p-0">
            <a
              href="/"
              onClick={(event) => {
                if (
                  event.metaKey ||
                  event.ctrlKey ||
                  event.shiftKey ||
                  event.altKey ||
                  event.button !== 0
                ) {
                  return;
                }
                event.preventDefault();
                navigateToAppUrl('/');
              }}
              className={cn(
                focusRing,
                chromeText.xs,
                'erp-public-nav__action inline-flex items-center gap-1.5 px-2 font-medium whitespace-nowrap text-ink3 hover:bg-panel2 hover:text-ink',
              )}
            >
              <ArrowLeft aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
              LinearBits
            </a>
            <Link
              to={ERP_PATHS.workspace}
              className={cn(
                focusRing,
                chromeText.sm,
                'erp-public-nav__action inline-flex flex-1 items-center justify-center gap-1.5 border border-edge px-3 font-medium whitespace-nowrap text-ink2 hover:bg-panel2 lg:border-transparent',
              )}
            >
              <Building2 aria-hidden="true" className="size-3.5 shrink-0" />
              Open workspace
            </Link>
            {action && (
              <Link
                to={action.to}
                onClick={() => setOpen(false)}
                className={cn(
                  focusRing,
                  chromeText.sm,
                  'erp-public-nav__action inline-flex flex-1 items-center justify-center gap-1.5 bg-accent px-3 font-medium whitespace-nowrap text-accent-ink hover:opacity-95',
                )}
              >
                {action.label}{' '}
                <ArrowRight className="size-3.5 shrink-0 rtl:-scale-x-100" aria-hidden="true" />
              </Link>
            )}
          </div>
        </nav>
      </div>
    </header>
  );
}

export function PublicSiteFrame({
  children,
  showHeader = true,
  compact = false,
}: {
  readonly children: ReactNode;
  readonly showHeader?: boolean | undefined;
  readonly compact?: boolean;
}) {
  const { pathname } = useLocation();
  const account = usePadAccountId();
  useAppHeader({ variant: 'none', enabled: showHeader });

  return (
    <div
      key={pathname}
      className="erp-root flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-y-auto overscroll-contain bg-bg text-ink"
    >
      {showHeader && <PublicSiteHeader key={pathname} pathname={pathname} />}

      <div className="min-w-0 grow shrink-0">{children}</div>

      <footer className="shrink-0 border-t border-edge bg-panel">
        <div
          className={cn(
            'mx-auto grid max-w-7xl px-4 sm:px-6 lg:grid-cols-4',
            compact ? 'grid-cols-2 gap-5 py-6' : 'gap-8 py-10 sm:grid-cols-2',
          )}
        >
          <div className="space-y-2">
            <div className="flex items-center gap-2 font-bold text-ink">
              <Layers className="size-4 text-accent" aria-hidden="true" /> Linear ERP
            </div>
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Manage orders, inventory, accounting, and payroll in your LinearBits workspace.
            </p>
          </div>
          <div>
            <h2 className={cn(chromeText.xs, 'mb-2 font-semibold text-ink uppercase')}>Linear ERP</h2>
            <ul className="space-y-1.5 text-sm text-ink2">
              <li>
                <Link to={ERP_PATHS.publicProduct} className="hover:text-ink hover:underline">
                  All modules
                </Link>
              </li>
              <li>
                <Link to={ERP_PATHS.publicFeatures} className="hover:text-ink hover:underline">
                  Feature catalog
                </Link>
              </li>
              <li>
                <Link to={ERP_PATHS.publicPricing} className="hover:text-ink hover:underline">
                  Pricing
                </Link>
              </li>
              <li>
                <Link
                  to={account.id ? ERP_PATHS.workspace : ERP_PATHS.customerSignup}
                  className="hover:text-ink hover:underline"
                >
                  {account.id ? 'Open workspace' : 'Create a LinearBits account'}
                </Link>
              </li>
            </ul>
          </div>
          <div>
            <h2 className={cn(chromeText.xs, 'mb-2 font-semibold text-ink uppercase')}>
              Solutions
            </h2>
            <ul className="space-y-1.5 text-sm text-ink2">
              {PUBLIC_SOLUTIONS.map((sol) => (
                <li key={sol.slug}>
                  <Link
                    to={`/erp/solutions/${sol.slug}`}
                    className="hover:text-ink hover:underline"
                  >
                    {sol.title}
                  </Link>
                </li>
              ))}
            </ul>
          </div>
          <div>
            <h2 className={cn(chromeText.xs, 'mb-2 font-semibold text-ink uppercase')}>
              Legal and security
            </h2>
            <ul className="space-y-1.5 text-sm text-ink2">
              {LEGAL_LINKS.map((item) => (
                <li key={item.to}>
                  <Link to={item.to} className="hover:text-ink hover:underline">
                    {item.label}
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </footer>
    </div>
  );
}

export function DemoRequestPanel({
  heading = 'Talk to our team',
  compact = false,
}: {
  readonly heading?: string;
  readonly compact?: boolean;
}) {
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
        'scroll-mt-20 rounded-[var(--radius)] border border-edge bg-panel',
        compact ? 'grid gap-4 p-4 lg:grid-cols-[1fr_3fr] lg:gap-8 lg:p-5' : 'p-6',
      )}
    >
      <div>
        <h2 className="text-lg font-semibold text-ink">
          {runtimeMounted ? heading : 'Linear ERP demos'}
        </h2>
        {runtimeMounted && !sent && (
          <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>
            Tell us what your team needs so we can tailor the demo to your business.
          </p>
        )
      </div>
      {!runtimeMounted ? (
        <p role="status" className={cn(chromeText.sm, 'mt-4 text-ink3')}>
          Demos are currently unavailable. You can still explore the modules and features.
        </p>
      ) : sent ? (
        <div
          role="status"
          className="mt-4 flex items-center gap-2 rounded-[var(--radius)] border border-good/40 bg-goodbg px-4 py-3 text-sm text-good"
        >
          <CheckCircle2 className="size-4 shrink-0" aria-hidden="true" />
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
              <p id="demo-name-error" role="alert" className="mt-1 text-sm text-bad">
                Enter your full name.
              </p>
            )}
          </div>
          <Field label="Work email">
            <TextInput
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
              autoComplete="organization"
              maxLength={200}
              value={company}
              onChange={(e) => setCompany(e.target.value)}
            />
          </Field>
          <div
            className={cn(
              'col-span-full flex flex-col items-start gap-3',
              compact && 'md:flex-row md:items-end',
            )}
          >
            <div className="w-full">
              <Field label="How can we help?">
                <TextArea
                  rows={compact ? 2 : 3}
                  maxLength={4000}
                  value={message}
                  onChange={(e) => setMessage(e.target.value)}
                  placeholder="Which tasks or modules would you like to see?"
                />
              </Field>
            </div>
            <Btn
              type="submit"
              variant="primary"
              className="shrink-0"
              disabled={busy}
              icon={<Send className="size-3.5" />}
            >
              {busy ? 'Sending…' : 'Request a demo'}
            </Btn>
          </div>
        </form>
      )}
    </section>
  );
}
