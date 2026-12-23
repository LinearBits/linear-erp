import { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { LogOutIcon } from 'lucide-react';
import { Btn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Segments } from '@erp/components/Segments';
import {
  fetchMyPage,
  leaveMyPage,
  type CustomerPageView,
  type PaperOf,
} from '@erp/platform/customerPageApi';
import { CompanyPage, CompanyPanel, useCompanyPageTitle } from './CompanyPage';
import { MyDocument, MyTicket } from './CustomerVisitRecord';
import { PaperList, PointsPanel, TicketList } from './CustomerVisitLists';
import { said } from './DocumentView';

type Part = 'invoices' | 'orders' | 'purchases' | 'points' | 'tickets';

const EMPTY: Readonly<Record<'invoices' | 'orders' | 'purchases', string>> = {
  invoices: 'No invoices yet',
  orders: 'No orders yet',
  purchases: 'No purchases yet',
};

/** What `?open=` names: a paper (`invoice.<id>`) or a ticket (`ticket.<id>`). */
function opened(value: string): PaperOf | null {
  const [document = '', ...id] = value.split('.');
  return document && id.length > 0 ? { document, id: id.join('.') } : null;
}

/** One customer's visit: what the company has on file for them. */
export function CustomerVisit({
  session,
  onEnd,
}: {
  readonly session: string;
  /** The visit is over, and why. */
  readonly onEnd: (why: string) => void;
}) {
  const [params, setParams] = useSearchParams();
  const [page, setPage] = useState<CustomerPageView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const reload = useCallback(() => setAttempt((n) => n + 1), []);
  useCompanyPageTitle('Your page', page?.company.name);

  useEffect(() => {
    const ctrl = new AbortController();
    setError(null);
    fetchMyPage(session, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setPage(next);
      })
      .catch((err: unknown) => {
        if (ctrl.signal.aborted) return;
        const why = said(err, 'Your page could not be read.');
        if (err instanceof ErpApiError && err.status === 404) onEnd(why);
        else setError(why);
      });
    return () => ctrl.abort();
    // onEnd is new on every render of the page around this one.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, attempt]);

  // Nothing stays on screen once the visit is over.
  const endsAt = page?.ends_at;
  useEffect(() => {
    if (!endsAt) return undefined;
    const timer = setTimeout(reload, Math.max(0, Date.parse(endsAt) - Date.now()) + 1000);
    return () => clearTimeout(timer);
  }, [endsAt, reload]);

  const parts = useMemo(() => {
    const out: { value: Part; label: string; count?: number }[] = [];
    if (!page) return out;
    for (const [value, label] of [
      ['invoices', 'Invoices'],
      ['orders', 'Orders'],
      ['purchases', 'Purchases'],
    ] as const) {
      const rows = page.papers?.[value];
      if (rows) out.push({ value, label, count: rows.length });
    }
    if (page.points) out.push({ value: 'points', label: 'Points' });
    if (page.tickets) out.push({ value: 'tickets', label: 'Support', count: page.tickets.length });
    return out;
  }, [page]);
  const asked = params.get('part');
  const part =
    parts.find((p) => p.value === asked)?.value ??
    parts.find((p) => p.count)?.value ??
    parts[0]?.value;
  const go = (change: Readonly<Record<string, string>>) => {
    const next = new URLSearchParams(params);
    for (const [key, value] of Object.entries(change)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    setParams(next);
  };
  const leave = () => {
    void leaveMyPage(session).catch(() => undefined);
    onEnd('You have left your page. Ask for a new link to come back.');
  };

  const shown = opened(params.get('open') ?? '');
  if (page && shown) {
    const back = () => go({ open: '' });
    return shown.document === 'ticket' ? (
      <MyTicket
        key={shown.id}
        session={session}
        id={shown.id}
        company={page.company}
        onBack={back}
        onGone={reload}
      />
    ) : (
      <MyDocument
        key={shown.id}
        session={session}
        paper={shown}
        company={page.company}
        onBack={back}
        onGone={reload}
      />
    );
  }
  if (!page)
    return (
      <CompanyPage title="Your page">
        <CompanyPanel>
          {error ? (
            <EmptyState
              title={error}
              action={
                <Btn variant="primary" onClick={reload}>
                  Try again
                </Btn>
              }
            />
          ) : (
            <div role="status" aria-label="Loading your page" className="flex flex-col gap-3">
              <Skeleton className="h-10 w-1/2" />
              <Skeleton className="h-48 w-full" />
            </div>
          )}
        </CompanyPanel>
      </CompanyPage>
    );
  const papers = part && part !== 'points' && part !== 'tickets' ? page.papers?.[part] : null;
  return (
    <CompanyPage
      company={page.company}
      title={page.customer}
      actions={
        <Btn
          variant="ghost"
          icon={<LogOutIcon aria-hidden="true" className="size-4" />}
          onClick={leave}
        >
          Leave
        </Btn>
      }
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      {parts.length > 1 && part && (
        <Segments<Part>
          label="What to see"
          value={part}
          onChange={(next) => go({ part: next })}
          options={parts}
        />
      )}
      <CompanyPanel label={parts.find((p) => p.value === part)?.label}>
        {papers && part && part !== 'points' && part !== 'tickets' ? (
          <PaperList
            papers={papers}
            most={page.most}
            empty={EMPTY[part]}
            onOpen={(paper) => go({ open: `${paper.document}.${paper.id}` })}
          />
        ) : part === 'points' && page.points ? (
          <PointsPanel points={page.points} most={page.most} />
        ) : part === 'tickets' && page.tickets ? (
          <TicketList
            tickets={page.tickets}
            most={page.most}
            onOpen={(id) => go({ open: `ticket.${id}` })}
          />
        ) : (
          <EmptyState title="There is nothing to show yet" />
        )}
      </CompanyPanel>
    </CompanyPage>
  );
}
