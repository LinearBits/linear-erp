import { useCallback, useRef, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { formatCount } from '@erp/kit/format';
import { parsePayload, resultText, withRun, type InvocationRun } from './functions';
import { DEFAULT_PAYLOAD } from './templates';

/**
 * The error a function's script raised: the server answers it as `{ error }`
 * (a thrown exception, a timeout), not as a failed request.
 */
function scriptError(response: unknown): string | null {
  if (typeof response !== 'object' || response === null) return null;
  const error = (response as { readonly error?: unknown }).error;
  return typeof error === 'string' && error.trim() ? error : null;
}

/** The last invocation's response (or `{ error }`), kept raw so the runner can format it. */
export interface RunnerResult {
  readonly value: unknown;
}

/**
 * The test runner's state: payload, last result, this session's runs. A result
 * that arrives after `clearResult` (another function was opened) is logged but
 * not shown. A payload that is not JSON is logged as a failed run and kept as
 * `payloadError` until the payload changes.
 */
export function useTestRunner() {
  const toast = useToast();
  const [payload, setPayloadText] = useState(DEFAULT_PAYLOAD);
  const [payloadError, setPayloadError] = useState<string | null>(null);
  const [result, setResult] = useState<RunnerResult | null>(null);
  const [history, setHistory] = useState<readonly InvocationRun[]>([]);
  const [running, setRunning] = useState(false);
  const runCount = useRef(0);
  const shownRun = useRef(0);
  const inFlight = useRef(false);

  const clearResult = useCallback(() => {
    shownRun.current += 1;
    setResult(null);
  }, []);

  const setPayload = useCallback(
    (next: string) => {
      setPayloadText(next);
      setPayloadError(null);
      clearResult();
    },
    [clearResult],
  );

  const formatPayload = () => {
    try {
      setPayload(resultText(parsePayload(payload), true));
    } catch (err) {
      setPayloadError(err instanceof Error ? err.message : 'The payload is not valid JSON.');
    }
  };

  /** Resolves `false` when the payload is not valid JSON, so the caller can return focus to it. */
  const invoke = async (name: string): Promise<boolean> => {
    if (!name || inFlight.current) return true;
    shownRun.current += 1;
    const token = shownRun.current;
    const startedAt = performance.now();
    const at = Date.now();
    const logRun = (ok: boolean, preview: string, sent = false) => {
      runCount.current += 1;
      const run: InvocationRun = {
        id: `run-${runCount.current}`,
        at,
        name,
        durationMs: Math.round(performance.now() - startedAt),
        ok,
        preview,
        ...(sent && payload.length <= 65536 ? { payload } : {}),
      };
      setHistory((prev) => withRun(prev, run));
      return run.durationMs;
    };
    const show = (value: unknown) => {
      if (token === shownRun.current) setResult({ value });
    };
    let input: unknown;
    try {
      input = parsePayload(payload);
    } catch (err) {
      const message = err instanceof Error ? err.message : 'The payload is not valid JSON.';
      setPayloadError(message);
      show({ error: message });
      logRun(false, message);
      return false;
    }
    inFlight.current = true;
    setRunning(true);
    setResult(null);
    try {
      const res = await callErpFunction<unknown>('edgeFunctionsInvoke', { name, payload: input });
      show(res ?? null);
      const failure = scriptError(res);
      if (failure) {
        logRun(false, failure, true);
        if (token === shownRun.current) toast.push(failure, 'error');
      } else {
        const durationMs = logRun(true, resultText(res, true).slice(0, 140), true);
        if (token === shownRun.current)
          toast.push(`Executed in ${formatCount(durationMs)} ms`, 'success');
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : 'Execution failed';
      show({ error: message });
      logRun(false, message, true);
      if (token === shownRun.current) toast.push(message, 'error');
    } finally {
      inFlight.current = false;
      setRunning(false);
    }
    return true;
  };

  return {
    payload,
    setPayload,
    formatPayload,
    clearHistory: () => setHistory([]),
    payloadError,
    result,
    clearResult,
    history,
    running,
    invoke,
  };
}
