import { useCallback, useEffect, useRef, useState } from 'react';
import { unwrapData } from '@erp-platform/api/http';
import { previewErpTemplate } from '@erp-platform/api/platformApi';
import type { DocumentKind } from '../lib/catalog';
import { errorText } from '../lib/requests';

export interface PreviewState {
  readonly html: string;
  readonly error: string | null;
  readonly busy: boolean;
}

const PREVIEW_DELAY_MS = 600;

/**
 * The markup rendered with the server's sample document
 * (`POST /templates/preview`): while `live`, a moment after typing stops; a
 * newer render supersedes one still in flight. `renderNow` renders at once.
 */
export function useLivePreview(
  content: string,
  kind: DocumentKind,
  live: boolean,
): readonly [PreviewState, () => void] {
  const [preview, setPreview] = useState<PreviewState>({ html: '', error: null, busy: false });
  const seq = useRef(0);
  const render = useCallback(async (markup: string, category: DocumentKind) => {
    if (!markup.trim()) return;
    const current = ++seq.current;
    setPreview((p) => ({ ...p, busy: true }));
    try {
      const res = unwrapData<{ readonly html?: string; readonly rendered?: string } | null>(
        await previewErpTemplate({ category, content: markup }),
      );
      if (current !== seq.current) return;
      setPreview({ html: res?.html ?? res?.rendered ?? '', error: null, busy: false });
    } catch (err) {
      if (current !== seq.current) return;
      setPreview((p) => ({
        ...p,
        error: errorText(err, 'The layout could not render.'),
        busy: false,
      }));
    }
  }, []);

  useEffect(() => {
    seq.current += 1;
    setPreview((old) =>
      old.html || old.error || old.busy ? { html: '', error: null, busy: false } : old,
    );
    if (!live || !content.trim()) return;
    const timer = window.setTimeout(() => void render(content, kind), PREVIEW_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [live, content, kind, render]);

  const renderNow = useCallback(() => void render(content, kind), [render, content, kind]);
  return [preview, renderNow] as const;
}
