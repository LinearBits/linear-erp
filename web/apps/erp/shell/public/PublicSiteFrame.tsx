import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { ArrowRight, CheckCircle2, Layers, Menu, Send, X } from 'lucide-react';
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
import { ERP_PATHS } from '@erp/erpPaths';
import { usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { submitDemoRequest } from '@erp/platform/publicApi';
import { useErpRuntimeMounted, useWorkspaceCreation } from '../erpRuntime';
import { PUBLIC_SOLUTIONS } from './data/solutions';

const NAV_LINKS = [
  { to: ERP_PATHS.home, label: 'Overview' },
  { to: ERP_PATHS.publicProduct, label: 'Product' },
  { to: ERP_PATHS.publicFeatures, label: 'Features' },
  { to: '/erp/solutions/retail', label: 'Solutions', section: '/erp/solutions' },
  { to: ERP_PATHS.publicPricing, label: 'Pricing' },
] as const;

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
    ? { to: ERP_PATHS.onboarding, label: 'Start workspace' }
    : { to: `${ERP_PATHS.home}#demo`, label: 'Request a demo' };
}

function PublicSiteHeader({ pathname }: { readonly pathname: string }) {
  const [open, setOpen] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  const action = usePublicWorkspaceAction();

  return (
    <header
      className="sticky top-0 z-30 shrink-0 border-b border-edge bg-[var(--studio-rail,var(--surface))] pt-[env(safe-area-inset-top)] pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)]"
      onKeyDown={(event) => {
        if (event.key !== 'Escape' || !open) return;
        event.preventDefault();
        setOpen(false);
        menuButton.current?.focus();
      }}
    >
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-x-5 px-4 sm:px-6 lg:flex-nowrap">
        <Link
          to={ERP_PATHS.home}
          className={cn(
            focusRing,
            'inline-flex min-h-14 shrink-0 items-center gap-2.5 rounded text-ink',
          )}
        >
          <span className="grid size-8 place-items-center rounded-md border border-edge bg-panel text-[var(--studio-active,var(--text))]">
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
          onClick={() => setOpen((value) => !value)}
        >
          {open ? (
            <X aria-hidden="true" className="size-5" />
          ) : (
            <Menu aria-hidden="true" className="size-5" />
          )}
        </button>
        <nav
          id="erp-public-navigation"
          aria-label="Public site navigation"
          className={cn(
            'max-h-[calc(100dvh-3.5rem-env(safe-area-inset-top))] w-full min-w-0 flex-1 basis-full flex-col gap-3 overflow-y-auto overscroll-contain border-t border-edge py-3 lg:flex lg:basis-auto lg:flex-row lg:items-center lg:justify-between lg:gap-6 lg:overflow-visible lg:border-0 lg:py-0',
            open ? 'flex' : 'hidden',
          )}
        >
          <ul className="flex flex-col gap-1 lg:flex-row">
            {NAV_LINKS.map((item) => {
              const section = 'section' in item ? item.section : item.to;
              const current =
                pathname === item.to ||
                (item.to === ERP_PATHS.home &&
                  (pathname === ERP_PATHS.publicSite || pathname === '/erp/welcome'));
              const withinSection = !current && pathname.startsWith(`${section}/`);
              return (
                <li key={item.to}>
                  <Link
                    to={item.to}
                    aria-current={current ? 'page' : withinSection ? 'location' : undefined}
                    className={cn(
                      focusRing,
                      chromeText.sm,
                      'erp-public-nav__link flex min-h-11 items-center rounded-lg px-3 font-medium whitespace-nowrap transition-colors lg:min-h-9',
                      current || withinSection
                        ? 'bg-accent/10 text-ink'
                        : 'text-ink2 hover:bg-panel2 hover:text-ink',
                    )}
                  >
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
                'inline-flex min-h-9 items-center rounded-lg px-2.5 font-medium whitespace-nowrap text-ink3 hover:bg-panel2 hover:text-ink',
              )}
            >
              ← Tech Prep
            </a>
            <Link
              to={ERP_PATHS.workspace}
              className={cn(
                focusRing,
                chromeText.sm,
                'inline-flex min-h-11 flex-1 items-center justify-center rounded-lg border border-edge px-3 font-medium whitespace-nowrap text-ink2 hover:bg-panel2 lg:min-h-9 lg:border-transparent',
              )}
            >
              Open workspace
            </Link>
            {action && (
              <Link
                to={action.to}
                onClick={() => setOpen(false)}
                className={cn(
                  focusRing,
                  chromeText.sm,
                  'inline-flex min-h-11 flex-1 items-center justify-center gap-1.5 rounded-lg bg-accent px-3 font-medium whitespace-nowrap text-accent-ink hover:opacity-95 lg:min-h-9',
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
}: {
  readonly children: ReactNode;
  readonly showHeader?: boolean | undefined;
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
        <div className="mx-auto grid max-w-7xl gap-8 px-4 py-10 sm:grid-cols-2 sm:px-6 lg:grid-cols-4">
          <div className="space-y-2">
            <div className="flex items-center gap-2 font-bold text-ink">
              <Layers className="size-4 text-accent" aria-hidden="true" /> Linear ERP
            </div>
            <p className={cn(chromeText.xs, 'text-ink3')}>
              One unified ERP workspace for POS, inventory, accounting, purchasing, HR, payroll, and
              automation — built inside LinearBits.
            </p>
          </div>
          <div>
            <h2 className={cn(chromeText.xs, 'mb-2 font-semibold text-ink uppercase')}>Product</h2>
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
              Legal & Access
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

export function DemoRequestPanel({ heading = 'Talk to our team' }: { readonly heading?: string }) {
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
      className="scroll-mt-20 rounded-[var(--radius)] border border-edge bg-panel p-6"
    >
      <h2 className="text-lg font-semibold text-ink">{heading}</h2>
      <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>
        Tell us about your stores, warehouses, or accounting setup and we will tailor a live
        walkthrough.
      </p>
      {!runtimeMounted ? (
        <p role="status" className={cn(chromeText.sm, 'mt-4 text-ink3')}>
          Guided demos open once company workspaces launch on LinearBits.
        </p>
      ) : sent ? (
        <div
          role="status"
          className="mt-4 flex items-center gap-2 rounded-[var(--radius)] border border-good/40 bg-goodbg px-4 py-3 text-sm text-good"
        >
          <CheckCircle2 className="size-4 shrink-0" aria-hidden="true" />
          Thanks, {name.trim()}! Your request is queued with our platform team.
        </div>
      ) : (
        <form onSubmit={(e) => void onSubmit(e)} className="mt-4 grid gap-3 sm:grid-cols-2">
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
          <div className="sm:col-span-2">
            <Field label="How can we help?">
              <TextArea
                rows={3}
                maxLength={4000}
                value={message}
                onChange={(e) => setMessage(e.target.value)}
                placeholder="Tell us about your team size, outlets, or modules of interest"
              />
            </Field>
          </div>
          <div className="sm:col-span-2">
            <Btn
              type="submit"
              variant="primary"
              disabled={busy}
              icon={<Send className="size-3.5" />}
            >
              {busy ? 'Sending…' : 'Request demo'}
            </Btn>
          </div>
        </form>
      )}
    </section>
  );
}
