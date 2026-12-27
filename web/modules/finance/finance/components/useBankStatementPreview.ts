import { useLayoutEffect, useMemo, useRef, useState, type ChangeEvent } from 'react';
import { readCsvFile } from '@erp/kit/csvBytes';
import { parseBankStatement } from '../lib/bankStatement';
import type { StatementPreview } from './ReconciliationParts';

interface PreviewState {
  readonly scope: string;
  readonly preview: StatementPreview | null;
  readonly error: string | null;
}

export function useBankStatementPreview(accountId: string, decimals: number) {
  const scope = JSON.stringify([accountId, decimals]);
  const activation = useMemo(() => ({ scope }), [scope]);
  const activeScope = useRef<typeof activation | null>(activation);
  const selectedFile = useRef<symbol | null>(null);
  const [state, setState] = useState<PreviewState>({ scope, preview: null, error: null });

  useLayoutEffect(() => {
    activeScope.current = activation;
    setState({ scope, preview: null, error: null });
    return () => {
      activeScope.current = null;
      selectedFile.current = null;
    };
  }, [scope, activation]);

  const onFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    const selection = Symbol();
    selectedFile.current = selection;
    setState({ scope, preview: null, error: null });
    try {
      const source = await readCsvFile(file);
      if (activeScope.current !== activation || selectedFile.current !== selection) return;
      const parsed = parseBankStatement(source, decimals);
      if (parsed.lines.length === 0) {
        setState({
          scope,
          preview: null,
          error: 'The file has no statement lines with a date and an amount.',
        });
        return;
      }
      setState({
        scope,
        preview: { fileName: file.name, lines: parsed.lines, skipped: parsed.skipped },
        error: null,
      });
    } catch (err) {
      if (activeScope.current !== activation || selectedFile.current !== selection) return;
      setState({
        scope,
        preview: null,
        error: err instanceof Error ? err.message : 'The file could not be read.',
      });
    }
  };

  const cancelPreview = (expected?: StatementPreview) => {
    if (!expected) selectedFile.current = null;
    setState((current) =>
      current.scope === scope && (!expected || current.preview === expected)
        ? { scope, preview: null, error: null }
        : current,
    );
  };

  /** Card statements often list charges as positive amounts: turn every line round. */
  const swapPreview = () =>
    setState((current) =>
      current.scope === scope && current.preview
        ? {
            ...current,
            preview: {
              ...current.preview,
              lines: current.preview.lines.map((l) => ({ ...l, amount: -l.amount })),
            },
          }
        : current,
    );

  return {
    preview: state.scope === scope ? state.preview : null,
    parseError: state.scope === scope ? state.error : null,
    onFile,
    cancelPreview,
    swapPreview,
    isCurrentScope: () => activeScope.current === activation,
  };
}
