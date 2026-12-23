import { useEffect, type ReactNode } from 'react';
import { useLocation } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** What a company tells people without an account about itself. */
export interface PageCompany {
  readonly name: string;
  readonly phone?: string | undefined;
  readonly email?: string | undefined;
  readonly address?: string | undefined;
}

/** The secret of a link, after the # of its address: no server is sent that part. */
export function usePageToken(): string {
  const { hash } = useLocation();
  try {
    return decodeURIComponent(hash.slice(1));
  } catch {
    return '';
  }
}

/** The browser tab of a company's page: the company's name, never LinearBits. */
export function useCompanyPageTitle(title: string, company?: string): void {
  useEffect(() => {
    const before = document.title;
    document.title = company ? `${title} · ${company}` : title;
    return () => {
      document.title = before;
    };
  }, [title, company]);
}

/**
 * The page a company shows its own customers: a booking, a document, the
 * customer's own page. It carries the company's name and nothing of LinearBits;
 * the host leaves its header, search and sign-in out for the same addresses
 * (linear-bits `web/src/shell/companyPage.ts`).
 */
export function CompanyPage({
  company,
  title,
  wide = false,
  actions,
  children,
}: {
  readonly company?: PageCompany | undefined;
  readonly title: string;
  /** Room for a printed sheet. */
  readonly wide?: boolean | undefined;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <div className="erp-root flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-y-auto overscroll-contain bg-studio text-foreground">
      <main
        id="main-content"
        tabIndex={-1}
        className={cn(
          'mx-auto w-full min-w-0 px-3 py-5 outline-none sm:px-6 sm:py-10',
          wide ? 'max-w-4xl' : 'max-w-2xl',
        )}
      >
        <header className="mb-4 flex flex-wrap items-end justify-between gap-3">
          <div className="min-w-0">
            {company && (
              <p dir="auto" className="m-0 text-sm font-semibold break-words text-ink2">
                {company.name}
              </p>
            )}
            <h1 className="m-0 mt-1 text-xl leading-tight font-semibold tracking-tight break-words text-ink sm:text-2xl">
              {title}
            </h1>
          </div>
          {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
        </header>
        <div className="flex min-w-0 flex-col gap-4">{children}</div>
        {company && (company.address || company.phone || company.email) && (
          <footer className={cn(chromeText.sm, 'mt-4 flex flex-col gap-1 text-ink3')}>
            {company.address && <span dir="auto">{company.address}</span>}
            {company.phone && (
              <a className={cn(focusRing, 'w-fit hover:underline')} href={`tel:${company.phone}`}>
                {company.phone}
              </a>
            )}
            {company.email && (
              <a
                className={cn(focusRing, 'w-fit hover:underline')}
                href={`mailto:${company.email}`}
              >
                {company.email}
              </a>
            )}
          </footer>
        )}
      </main>
    </div>
  );
}

/** A step or an answer on a company's page. */
export function CompanyPanel({
  label,
  children,
}: {
  /** Names the panel as a region when the page has several. */
  readonly label?: string | undefined;
  readonly children: ReactNode;
}) {
  const look =
    'flex min-w-0 flex-col gap-4 rounded-[var(--radius)] border border-edge bg-panel p-4 wrap-anywhere sm:p-6';
  return label ? (
    <section aria-label={label} className={look}>
      {children}
    </section>
  ) : (
    <div className={look}>{children}</div>
  );
}
