import { useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useParams } from 'react-router-dom';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import {
  ArrowRightIcon,
  Code2Icon,
  LockIcon,
  WifiIcon,
  WifiOffIcon,
  WrapTextIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  Skeleton,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import {
  fetchPublicInterviewSession,
  interviewCanvasWsUrl,
  type PublicInterviewSession,
} from '@erp/platform/publicApi';
import { CopyButton } from '@erp/components/CopyButton';
import { PublicSiteFrame } from './PublicSiteFrame';

export function InterviewGuestPage() {
  const { token = '' } = useParams();
  return <InterviewRoom key={token} token={token} />;
}

function recordOf(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function InterviewRoom({ token }: { readonly token: string }) {
  const [wrap, setWrap] = useState(true);
  const [session, setSession] = useState<PublicInterviewSession | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [guestName, setGuestName] = useState('');
  const [joined, setJoined] = useState(false);
  const [code, setCode] = useState('');
  const [language, setLanguage] = useState('');
  const [prompt, setPrompt] = useState('');
  const [locked, setLocked] = useState(false);
  const [status, setStatus] = useState('active');
  const [wsState, setWsState] = useState<'disconnected' | 'connecting' | 'connected'>(
    'disconnected',
  );
  const wsRef = useRef<WebSocket | null>(null);
  const guestNameRef = useRef(guestName);
  guestNameRef.current = guestName;

  const { queryClient } = useAppRuntime();
  const isEnded = status === 'ended';
  const readOnly = locked || isEnded;

  const sessionQuery = useQuery(
    {
      queryKey: ['erp', 'interview-guest', token],
      queryFn: ({ signal }) => fetchPublicInterviewSession(token, signal),
      enabled: Boolean(token),
      ...LIVE_QUERY,
    },
    queryClient,
  );

  useEffect(() => {
    if (!token) {
      setError('Missing interview link token.');
      setLoading(false);
      return;
    }
    if (sessionQuery.isPending) {
      setLoading(true);
      setError(null);
      return;
    }
    if (sessionQuery.isError) {
      const err = sessionQuery.error;
      setError(err instanceof Error ? err.message : 'Interview session not found or expired.');
      setLoading(false);
      return;
    }
    const res = sessionQuery.data;
    const canvas = recordOf(res.canvas);
    setSession(res);
    setCode(typeof canvas?.['code'] === 'string' ? canvas['code'] : (res.initial_code ?? ''));
    setLanguage(
      typeof canvas?.['language'] === 'string' ? canvas['language'] : (res.language ?? ''),
    );
    setPrompt(typeof canvas?.['prompt'] === 'string' ? canvas['prompt'] : (res.prompt ?? ''));
    setLocked(Boolean(res.canvas_locked));
    setStatus(typeof res.status === 'string' && res.status ? res.status : 'active');
    if (res.candidate_name) setGuestName(res.candidate_name);
    setLoading(false);
  }, [token, sessionQuery.isPending, sessionQuery.isError, sessionQuery.error, sessionQuery.data]);

  useEffect(() => {
    if (!joined || !token || typeof WebSocket === 'undefined') return;
    setWsState('connecting');
    let ws: WebSocket;
    try {
      ws = new WebSocket(interviewCanvasWsUrl(token));
    } catch {
      setWsState('disconnected');
      return;
    }
    wsRef.current = ws;

    ws.onopen = () => {
      setWsState('connected');
      ws.send(JSON.stringify({ type: 'join', name: guestNameRef.current.trim() || 'Candidate' }));
    };
    ws.onmessage = (evt) => {
      try {
        const msg = recordOf(JSON.parse(String(evt.data)));
        if (!msg) return;
        const type = msg['type'];
        if (type === 'room_state') {
          if (typeof msg['locked'] === 'boolean') setLocked(msg['locked']);
          if (msg['ended'] === true || msg['status'] === 'ended') setStatus('ended');
          const snap = recordOf(msg['canvas']) ?? recordOf(msg['state']);
          if (snap) {
            if (typeof snap['code'] === 'string') setCode(snap['code']);
            else if (typeof snap['content'] === 'string') setCode(snap['content']);
            if (typeof snap['language'] === 'string') setLanguage(snap['language']);
            if (typeof snap['prompt'] === 'string') setPrompt(snap['prompt']);
          }
          return;
        }
        if (type === 'session_ended') {
          setStatus('ended');
          return;
        }
        if (type === 'lock' || type === 'locked' || type === 'state') {
          if (typeof msg['locked'] === 'boolean') setLocked(msg['locked']);
          if (msg['ended'] === true) setStatus('ended');
          return;
        }
        const op = recordOf(msg['op']);
        if (!op) return;
        if (typeof op['code'] === 'string') {
          setCode(op['code']);
        } else if (op['kind'] === 'code_update' && typeof op['content'] === 'string') {
          setCode(op['content']);
        }
        if (typeof op['language'] === 'string') {
          setLanguage(op['language']);
        }
        if (typeof op['prompt'] === 'string') {
          setPrompt(op['prompt']);
        }
        if (op['kind'] === 'lock' || op['kind'] === 'locked') {
          if (typeof op['locked'] === 'boolean') setLocked(op['locked']);
          else if (typeof op['value'] === 'boolean') setLocked(op['value']);
        }
        if (op['kind'] === 'ended' || op['kind'] === 'session_ended') {
          setStatus('ended');
        }
      } catch {
        // ignore non-JSON frames
      }
    };
    ws.onclose = () => setWsState('disconnected');
    ws.onerror = () => setWsState('disconnected');

    return () => {
      ws.onopen = ws.onmessage = ws.onerror = ws.onclose = null;
      ws.close();
      wsRef.current = null;
    };
  }, [joined, token]);

  const handleCodeChange = (next: string) => {
    if (readOnly) return;
    setCode(next);
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify({ type: 'op', op: { kind: 'code', code: next } }));
    }
  };

  return (
    <PublicSiteFrame showHeader={false}>
      <div className="mx-auto w-full max-w-6xl space-y-4 px-3 py-5 sm:px-6 sm:py-8">
        {loading ? (
          <div className="space-y-3">
            <Skeleton className="h-10 w-64" />
            <Skeleton className="h-96 w-full" />
          </div>
        ) : error || !session ? (
          <EmptyState
            icon={<Code2Icon />}
            title="Interview link unavailable"
            hint={error ?? 'This interview session may have ended or rotated its link.'}
          />
        ) : !joined ? (
          <section className="mx-auto max-w-lg rounded-[var(--radius)] border border-edge bg-panel p-4 sm:p-6">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Chip tone="accent" icon={<Code2Icon aria-hidden="true" className="size-3" />}>
                Live Technical Interview
              </Chip>
              {language && (
                <span className="min-w-0 break-all font-mono text-xs text-ink2">{language}</span>
              )}
            </div>
            <h1 className="mt-4 break-words text-xl font-semibold tracking-tight text-ink">
              {session.title || 'Collaborative Interview Canvas'}
            </h1>
            {session.company_name && (
              <p className={cn(chromeText.sm, 'mt-1 break-words text-ink2')}>
                Hosted by {session.company_name}
              </p>
            )}
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!guestName.trim()) return;
                setGuestName(guestName.trim());
                setJoined(true);
              }}
              className="mt-5 space-y-4 border-t border-edge pt-4"
            >
              <Field label="Your display name">
                <TextInput
                  value={guestName}
                  onChange={(e) => setGuestName(e.target.value)}
                  placeholder="Enter your name"
                  autoComplete="nickname"
                  required
                />
              </Field>
              <Btn
                type="submit"
                disabled={!guestName.trim()}
                className="w-full"
                variant="primary"
                icon={<ArrowRightIcon className="size-3.5" />}
              >
                Join interview room
              </Btn>
            </form>
          </section>
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel px-4 py-3">
              <div className="min-w-0 break-words">
                <h1 className="text-base font-semibold text-ink">
                  {session.title || 'Interview Canvas'}
                </h1>
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Participant: {guestName || 'Candidate'} · Language: {language || 'plaintext'}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2" role="status">
                {readOnly && (
                  <Chip tone="warn" icon={<LockIcon className="size-3" />}>
                    {isEnded ? 'Session ended' : 'Read-only'}
                  </Chip>
                )}
                <Chip
                  tone={wsState === 'connected' ? 'good' : 'warn'}
                  icon={
                    wsState === 'connected' ? (
                      <WifiIcon className="size-3" />
                    ) : (
                      <WifiOffIcon className="size-3" />
                    )
                  }
                >
                  {wsState === 'connected'
                    ? 'Live synced'
                    : wsState === 'connecting'
                      ? 'Connecting…'
                      : 'Offline'}
                </Chip>
              </div>
            </div>
            <div className="grid min-w-0 overflow-hidden rounded-[var(--radius)] border border-edge bg-panel lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
              <details open className="min-w-0 border-b border-edge lg:border-e lg:border-b-0">
                <summary className="cursor-pointer bg-panel2 px-4 py-3 text-sm font-medium text-ink focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent">
                  Problem statement
                </summary>
                <div className="max-h-[42dvh] overflow-auto px-4 py-3 text-sm leading-relaxed whitespace-pre-wrap break-words text-ink2 lg:max-h-[65dvh]">
                  {prompt || 'Follow your interviewer’s instructions on the live canvas.'}
                </div>
              </details>
              <section className="flex min-w-0 flex-col">
                <div className="flex flex-wrap items-center justify-between gap-2 bg-panel2 px-3 py-2">
                  <h2 className="text-sm font-medium text-ink">Shared workspace editor</h2>
                  <div className="flex items-center gap-1">
                    <Btn
                      variant="quiet"
                      size="xs"
                      icon={<WrapTextIcon aria-hidden="true" className="size-3.5" />}
                      aria-pressed={wrap}
                      onClick={() => setWrap((current) => !current)}
                    >
                      Wrap lines
                    </Btn>
                    <CopyButton value={code} label="Copy code" text="Copy code" />
                  </div>
                </div>
                <TextArea
                  aria-label="Shared workspace editor"
                  wrap={wrap ? 'soft' : 'off'}
                  spellCheck={false}
                  autoCapitalize="off"
                  autoCorrect="off"
                  rows={18}
                  readOnly={readOnly}
                  value={code}
                  onChange={(e) => handleCodeChange(e.target.value)}
                  className={cn(
                    'min-h-64 flex-1 rounded-none border-0 px-4 py-3 font-mono text-sm leading-6',
                    !wrap && 'overflow-x-auto whitespace-pre',
                  )}
                  placeholder="Start typing your solution…"
                />
                <div
                  className={cn(
                    chromeText.xs,
                    'flex flex-wrap items-center justify-between gap-2 border-t border-edge bg-panel2 px-3 py-2 text-ink2',
                  )}
                >
                  <span className="tabular-nums">
                    {code.split('\n').length} {code.includes('\n') ? 'lines' : 'line'}
                  </span>
                  {wsState !== 'connected' && (
                    <span className="text-warn">
                      {wsState === 'connecting'
                        ? 'Waiting for the shared document.'
                        : 'Offline. Copy your edits before leaving.'}
                    </span>
                  )}
                </div>
              </section>
            </div>
          </div>
        )}
      </div>
    </PublicSiteFrame>
  );
}
