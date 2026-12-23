import { useEffect, useState, type CSSProperties } from 'react';
import { useQuery } from '@tanstack/react-query';
import { CheckIcon, CopyIcon, WrapTextIcon } from 'lucide-react';
import { announce, chromeText, cn, focusRing, RADIUS_CTRL, useToast } from '@linearbits/sdk/ui';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { grammarFor, highlightCode, type CodeToken } from '../lib/highlight';

const LANG_LABELS: Readonly<Record<string, string>> = {
  shellscript: 'Shell',
  go: 'Go',
  javascript: 'JavaScript',
  typescript: 'TypeScript',
  jsx: 'JSX',
  tsx: 'TSX',
  json: 'JSON',
  python: 'Python',
  sql: 'SQL',
  yaml: 'YAML',
  toml: 'TOML',
  css: 'CSS',
  diff: 'Diff',
  mermaid: 'Mermaid diagram',
};

function langLabel(lang: string): string {
  if (!lang) return 'Text';
  return LANG_LABELS[grammarFor(lang) ?? lang] ?? lang.toUpperCase();
}

const TOKEN_CLASS = 'text-[color:var(--tok-l,inherit)] dark:text-[color:var(--tok-d,inherit)]';

function tokenStyle(token: CodeToken): CSSProperties {
  const style: Record<string, string> = {};
  if (token.light) style['--tok-l'] = token.light;
  if (token.dark) style['--tok-d'] = token.dark;
  if (token.italic) style.fontStyle = 'italic';
  if (token.bold) style.fontWeight = '600';
  return style as CSSProperties;
}

function iconButton(active = false): string {
  return cn(
    focusRing,
    RADIUS_CTRL,
    'grid size-7 place-items-center text-ink3 hover:bg-panel hover:text-ink pointer-coarse:size-8',
    active && 'text-[var(--eh-ink)]',
  );
}

/** A fenced code block: language label, optional title, wrap toggle, copy, and lazy highlighting. */
export function CodeBlock({
  code,
  lang,
  title,
}: {
  readonly code: string;
  readonly lang: string;
  readonly title?: string | undefined;
}) {
  const { queryClient } = useAppRuntime();
  const toast = useToast();
  const [wrap, setWrap] = useState(false);
  const [copied, setCopied] = useState(false);
  const grammar = grammarFor(lang);
  const highlightQuery = useQuery(
    {
      queryKey: ['erp', 'docs', 'highlight', lang, code],
      queryFn: () => highlightCode(code, lang),
      enabled: Boolean(grammar),
      staleTime: Infinity,
      retry: false,
    },
    queryClient,
  );
  const lines: CodeToken[][] | null = grammar ? (highlightQuery.data ?? null) : null;

  useEffect(() => {
    if (!copied) return undefined;
    const timer = window.setTimeout(() => setCopied(false), 1600);
    return () => window.clearTimeout(timer);
  }, [copied]);

  const copy = () => {
    if (!navigator.clipboard) {
      toast.push('Copying is not available in this browser', 'warn');
      return;
    }
    navigator.clipboard.writeText(code).then(
      () => {
        setCopied(true);
        announce('Code copied');
      },
      () => toast.push('Could not copy the code', 'bad'),
    );
  };

  return (
    <figure className="my-4 overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2">
      <figcaption className="flex items-center gap-2 border-b border-edge py-1 ps-3 pe-1">
        <span className={cn(chromeText.xs, 'min-w-0 flex-1 truncate text-ink3')}>
          {title ? (
            <>
              <span className="font-medium text-ink2">{title}</span>
              <span aria-hidden="true"> · </span>
              {langLabel(lang)}
            </>
          ) : (
            langLabel(lang)
          )}
        </span>
        <button
          tabIndex={0}
          type="button"
          data-print="hide"
          className={iconButton(wrap)}
          aria-pressed={wrap}
          aria-label="Wrap long lines"
          title="Wrap long lines"
          onClick={() => setWrap((value) => !value)}
        >
          <WrapTextIcon aria-hidden="true" className="size-3.5" />
        </button>
        <button
          tabIndex={0}
          type="button"
          data-print="hide"
          className={iconButton(copied)}
          aria-label={copied ? 'Copied' : 'Copy code'}
          title={copied ? 'Copied' : 'Copy code'}
          onClick={copy}
        >
          {copied ? (
            <CheckIcon aria-hidden="true" className="size-3.5" />
          ) : (
            <CopyIcon aria-hidden="true" className="size-3.5" />
          )}
        </button>
      </figcaption>
      <pre
        className={cn(
          'overflow-x-auto px-3 py-2.5 font-mono text-[length:var(--fs-sm,13px)] leading-relaxed text-ink',
          wrap ? 'whitespace-pre-wrap break-words' : 'whitespace-pre',
          'print:overflow-visible print:break-words print:whitespace-pre-wrap',
        )}
        tabIndex={0}
      >
        <code>
          {lines
            ? lines.map((line, row) => (
                <span key={row} className="block min-h-[1lh]">
                  {line.map((token, col) => (
                    <span key={col} className={TOKEN_CLASS} style={tokenStyle(token)}>
                      {token.content}
                    </span>
                  ))}
                </span>
              ))
            : code}
        </code>
      </pre>
    </figure>
  );
}
