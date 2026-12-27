import { useMemo, useState } from 'react';
import { ChevronDownIcon, ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { CopyButton } from './CopyButton';

/** Subtle italic monospace NULL indicator (ported from Supabase Studio `NullValue`). */
export function NullValue({ className }: { readonly className?: string | undefined }) {
  return (
    <span
      className={cn('cursor-help font-mono text-[12px] text-ink3 italic', className)}
      title="NULL — no value is stored for this field"
      aria-label="Null value"
    >
      null
    </span>
  );
}

/** Subtle italic monospace empty-string indicator (ported from Supabase Studio `EmptyValue`). */
export function EmptyValue({ className }: { readonly className?: string | undefined }) {
  return (
    <span
      className={cn('cursor-help font-mono text-[12px] text-ink3 italic', className)}
      title="Empty string — this field exists with zero characters"
      aria-label="Empty string"
    >
      &quot;&quot;
    </span>
  );
}

function parseJsonValue(value: unknown): { readonly parsed: unknown; readonly text: string } {
  if (typeof value === 'string') {
    const trimmed = value.trim();
    if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
      try {
        const parsed: unknown = JSON.parse(trimmed);
        return { parsed, text: JSON.stringify(parsed, null, 2) };
      } catch {
        return { parsed: value, text: value };
      }
    }
    return { parsed: value, text: value };
  }
  try {
    return { parsed: value, text: JSON.stringify(value, null, 2) ?? String(value) };
  } catch {
    return { parsed: String(value), text: String(value) };
  }
}

function JsonNode({
  value,
  depth,
  collapseAllToken,
  expandAllToken,
}: {
  readonly value: unknown;
  readonly depth: number;
  readonly collapseAllToken: number;
  readonly expandAllToken: number;
}) {
  // A branch mounts when its parent opens: after "Expand" it has to open as well.
  const [localExpanded, setLocalExpanded] = useState<boolean>(
    depth < 2 || expandAllToken > collapseAllToken,
  );
  const [lastToken, setLastToken] = useState<{ expand: number; collapse: number }>({
    expand: expandAllToken,
    collapse: collapseAllToken,
  });

  if (expandAllToken !== lastToken.expand) {
    setLastToken({ expand: expandAllToken, collapse: collapseAllToken });
    setLocalExpanded(true);
  } else if (collapseAllToken !== lastToken.collapse) {
    setLastToken({ expand: expandAllToken, collapse: collapseAllToken });
    setLocalExpanded(depth === 0);
  }

  if (value === null || value === undefined) return <NullValue />;
  if (typeof value === 'boolean') {
    return <span className="font-medium text-[var(--eh-ink)]">{String(value)}</span>;
  }
  if (typeof value === 'number') {
    return <span className="text-warn">{value}</span>;
  }
  if (typeof value === 'string') {
    if (value === '') return <EmptyValue />;
    return <span className="break-all text-good">&quot;{value}&quot;</span>;
  }
  if (depth >= 12) {
    let summary = '[…]';
    try {
      summary = JSON.stringify(value) ?? '[…]';
    } catch {
      summary = '[…]';
    }
    return <span className="break-all text-ink3">{summary}</span>;
  }

  if (Array.isArray(value)) {
    if (value.length === 0) return <span className="text-ink3">[]</span>;
    return (
      <span>
        <button
          tabIndex={0}
          type="button"
          onClick={() => setLocalExpanded((v) => !v)}
          aria-expanded={localExpanded}
          className={cn(
            focusRing,
            'inline-flex items-center gap-0.5 rounded px-0.5 text-ink3 hover:bg-panel hover:text-ink',
          )}
        >
          {localExpanded ? (
            <ChevronDownIcon aria-hidden="true" className="size-3" />
          ) : (
            <ChevronRightIcon aria-hidden="true" className="size-3" />
          )}
          <span>{localExpanded ? '[' : `[… ${value.length}]`}</span>
        </button>
        {localExpanded && (
          <div className="ms-3.5 border-s border-edge/60 ps-2.5">
            {value.map((item, idx) => (
              <div key={idx}>
                <JsonNode
                  value={item}
                  depth={depth + 1}
                  collapseAllToken={collapseAllToken}
                  expandAllToken={expandAllToken}
                />
                {idx < value.length - 1 && <span className="text-ink3">,</span>}
              </div>
            ))}
            <span className="text-ink3">]</span>
          </div>
        )}
      </span>
    );
  }

  const entries = Object.entries(value as Record<string, unknown>);
  if (entries.length === 0) return <span className="text-ink3">{'{}'}</span>;

  return (
    <span>
      <button
        tabIndex={0}
        type="button"
        onClick={() => setLocalExpanded((v) => !v)}
        aria-expanded={localExpanded}
        className={cn(
          focusRing,
          'inline-flex items-center gap-0.5 rounded px-0.5 text-ink3 hover:bg-panel hover:text-ink',
        )}
      >
        {localExpanded ? (
          <ChevronDownIcon aria-hidden="true" className="size-3" />
        ) : (
          <ChevronRightIcon aria-hidden="true" className="size-3" />
        )}
        <span>{localExpanded ? '{' : `{… ${entries.length}}`}</span>
      </button>
      {localExpanded && (
        <div className="ms-3.5 border-s border-edge/60 ps-2.5">
          {entries.map(([key, item], idx) => (
            <div key={key}>
              <span className="text-[var(--eh-ink)]">&quot;{key}&quot;</span>
              <span className="text-ink3">: </span>
              <JsonNode
                value={item}
                depth={depth + 1}
                collapseAllToken={collapseAllToken}
                expandAllToken={expandAllToken}
              />
              {idx < entries.length - 1 && <span className="text-ink3">,</span>}
            </div>
          ))}
          <span className="text-ink3">{'}'}</span>
        </div>
      )}
    </span>
  );
}

/**
 * Collapsible, syntax-highlighted JSON tree viewer with copy button and
 * Expand/Collapse all controls (ported from Supabase Studio `JsonFormatter`).
 */
export function JsonFormatter({
  value,
  label,
  maxHeightClass = 'max-h-72',
  className,
}: {
  readonly value: unknown;
  readonly label?: string | undefined;
  readonly maxHeightClass?: string | undefined;
  readonly className?: string | undefined;
}) {
  const { parsed, text } = useMemo(() => parseJsonValue(value), [value]);
  const [expandAllToken, setExpandAllToken] = useState(0);
  const [collapseAllToken, setCollapseAllToken] = useState(0);
  const isComplex = typeof parsed === 'object' && parsed !== null;

  return (
    <div
      data-testid="json-formatter"
      className={cn(
        'overflow-hidden rounded-[var(--radius)] border border-edge bg-panel2/55',
        className,
      )}
    >
      <div className="flex items-center justify-between gap-2 border-b border-edge/70 bg-panel2/80 px-2.5 py-1">
        <span className={cn(chromeText.xs, 'font-medium text-ink3')}>
          {label ?? (Array.isArray(parsed) ? `JSON array (${parsed.length})` : 'JSON')}
        </span>
        <div className="flex items-center gap-1">
          {isComplex && (
            <>
              <button
                tabIndex={0}
                type="button"
                onClick={() => setExpandAllToken(Math.max(expandAllToken, collapseAllToken) + 1)}
                className={cn(
                  focusRing,
                  'rounded px-1.5 py-0.5 text-[12px] text-ink3 hover:bg-panel hover:text-ink',
                )}
              >
                Expand
              </button>
              <button
                tabIndex={0}
                type="button"
                onClick={() => setCollapseAllToken(Math.max(expandAllToken, collapseAllToken) + 1)}
                className={cn(
                  focusRing,
                  'rounded px-1.5 py-0.5 text-[12px] text-ink3 hover:bg-panel hover:text-ink',
                )}
              >
                Collapse
              </button>
            </>
          )}
          <CopyButton value={text} label="Copy JSON" />
        </div>
      </div>
      <div
        className={cn(
          'overflow-auto p-2.5 font-mono text-xs leading-relaxed text-ink',
          maxHeightClass,
        )}
      >
        {isComplex ? (
          <JsonNode
            value={parsed}
            depth={0}
            collapseAllToken={collapseAllToken}
            expandAllToken={expandAllToken}
          />
        ) : (
          <pre className="m-0 break-words whitespace-pre-wrap">{text}</pre>
        )}
      </div>
    </div>
  );
}
