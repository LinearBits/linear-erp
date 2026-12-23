import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { MailCheckIcon, UserXIcon } from 'lucide-react';
import { Btn, EmptyState, Field, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { ErpFormError } from '@erp/components/ErpFormError';
import {
  askForMyPage,
  fetchCustomerWelcome,
  openMyPage,
  saveVisit,
  savedVisit,
  type CustomerWelcome,
} from '@erp/platform/customerPageApi';
import { CompanyPage, CompanyPanel, useCompanyPageTitle, usePageToken } from './CompanyPage';
import { CustomerVisit } from './CustomerVisit';
import { said } from './DocumentView';

/**
 * `/erp/my/<link>`: the page of one customer of a company. The link names the
 * company; `#<token>`, from an email to the customer, opens their page once and
 * starts a visit.
 */
export function CustomerOwnPage() {
  const { link = '' } = useParams();
  return <OwnPage key={link} link={link} />;
}

function OwnPage({ link }: { readonly link: string }) {
  const token = usePageToken();
  const navigate = useNavigate();
  const [session, setSession] = useState(() => savedVisit(link));
  const [ended, setEnded] = useState('');
  const keep = (next: string) => {
    saveVisit(link, next);
    setSession(next);
  };
  if (session && !token)
    return (
      <CustomerVisit
        key={session}
        session={session}
        onEnd={(why) => {
          setEnded(why);
          keep('');
        }}
      />
    );
  return (
    <Door
      link={link}
      token={token}
      ended={ended}
      onOpen={(next) => {
        setEnded('');
        keep(next);
        void navigate({ hash: '' }, { replace: true });
      }}
      onDeadLink={(why) => {
        setEnded(why);
        void navigate({ hash: '' }, { replace: true });
      }}
    />
  );
}

/** Before anybody is let in: the company, and a way to get a link. */
function Door({
  link,
  token,
  ended,
  onOpen,
  onDeadLink,
}: {
  readonly link: string;
  readonly token: string;
  readonly ended: string;
  readonly onOpen: (session: string) => void;
  readonly onDeadLink: (why: string) => void;
}) {
  const [welcome, setWelcome] = useState<CustomerWelcome | null>(null);
  const [error, setError] = useState<{ gone: boolean; text: string } | null>(null);
  const [attempt, setAttempt] = useState(0);
  useCompanyPageTitle('Your page', welcome?.company.name);

  useEffect(() => {
    const ctrl = new AbortController();
    setError(null);
    fetchCustomerWelcome(link, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setWelcome(next);
      })
      .catch((err: unknown) => {
        if (ctrl.signal.aborted) return;
        setError({
          gone: err instanceof ErpApiError && err.status === 404,
          text: said(err, 'The page could not be opened.'),
        });
      });
    return () => ctrl.abort();
  }, [link, attempt]);

  if (!welcome)
    return (
      <CompanyPage title="Your page">
        <CompanyPanel>
          {error ? (
            <EmptyState
              icon={<UserXIcon />}
              title={error.text}
              {...(error.gone
                ? {}
                : {
                    action: (
                      <Btn variant="primary" onClick={() => setAttempt((n) => n + 1)}>
                        Try again
                      </Btn>
                    ),
                  })}
            />
          ) : (
            <div role="status" aria-label="Loading the page" className="flex flex-col gap-3">
              <Skeleton className="h-10 w-1/2" />
              <Skeleton className="h-24 w-full" />
            </div>
          )}
        </CompanyPanel>
      </CompanyPage>
    );
  return (
    <CompanyPage company={welcome.company} title="Your page">
      <CompanyPanel>
        {welcome.message && (
          <p dir="auto" className="m-0 text-sm whitespace-pre-line text-ink2">
            {welcome.message}
          </p>
        )}
        {token ? (
          <OpenStep token={token} onOpen={onOpen} onDeadLink={onDeadLink} />
        ) : (
          <AskStep link={link} company={welcome.company.name} ended={ended} />
        )}
      </CompanyPanel>
    </CompanyPage>
  );
}

/** A press, not the visit itself, uses the link up: mail scanners open links. */
function OpenStep({
  token,
  onOpen,
  onDeadLink,
}: {
  readonly token: string;
  readonly onOpen: (session: string) => void;
  readonly onDeadLink: (why: string) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const open = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      onOpen((await openMyPage(token)).session);
    } catch (err) {
      const why = said(err, 'Your page could not be opened. Please try again.');
      if (err instanceof ErpApiError && err.status === 404) onDeadLink(why);
      else setError(why);
      setBusy(false);
    }
  };
  return (
    <>
      <p className="m-0 text-sm text-ink2">
        Your link works once. Your page stays open in this tab for an hour.
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      <Btn variant="primary" className="w-fit" loading={busy} onClick={() => void open()}>
        Open my page
      </Btn>
    </>
  );
}

function AskStep({
  link,
  company,
  ended,
}: {
  readonly link: string;
  readonly company: string;
  readonly ended: string;
}) {
  const [email, setEmail] = useState('');
  const [sentTo, setSentTo] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const send = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await askForMyPage(link, email.trim());
      setSentTo(email.trim());
    } catch (err) {
      setError(said(err, 'Nothing was sent. Please try again.'));
    } finally {
      setBusy(false);
    }
  };
  if (sentTo)
    return (
      <div role="status">
        <EmptyState
          icon={<MailCheckIcon />}
          title="Check your email"
          hint={`If ${company} has ${sentTo} on your customer card, a link to your page is on its way. It works once, for the next 30 minutes. Nothing there? Look in your spam folder, or ask ${company} which address they have.`}
          action={
            <Btn variant="ghost" onClick={() => setSentTo('')}>
              Use another address
            </Btn>
          }
        />
      </div>
    );
  return (
    <form className="flex min-w-0 flex-col gap-4" onSubmit={(event) => void send(event)}>
      {ended && (
        <p role="status" className="m-0 text-sm font-medium text-ink">
          {ended}
        </p>
      )}
      <p className="m-0 text-sm text-ink2">
        {`See what ${company} has on file for you. Type the email address they know you by and we send a link to it. You need no account or password.`}
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field label="Your email address" required>
        <TextInput
          type="email"
          required
          maxLength={254}
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </Field>
      <Btn type="submit" variant="primary" className="w-fit" loading={busy}>
        Email me my link
      </Btn>
    </form>
  );
}
