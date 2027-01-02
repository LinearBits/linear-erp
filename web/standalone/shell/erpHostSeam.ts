import { createRuntimeToken, type AppRuntime } from '../lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '../lib/runtime/currentAppRuntime';

export { pageTitle, useDocumentTitle } from '@linearbits/shell-kit/config/useDocumentTitle';
export { canSpeculateSignedInSession } from '@linearbits/shell-kit/session/signedInHint';

const REACT_FLOW_STYLE_TOKEN = createRuntimeToken<{ promise: Promise<unknown> | null }>(
  'standalone/erpHostSeam/reactFlowCss',
);

export function ensureReactFlowCssLoaded(
  runtime: AppRuntime = currentAppRuntime(),
): Promise<unknown> {
  const slot = runtime.get(REACT_FLOW_STYLE_TOKEN, () => ({ promise: null }));
  if (!slot.promise) {
    slot.promise = import('@xyflow/react/dist/style.css').catch((err) => {
      slot.promise = null;
      throw err;
    });
  }
  return slot.promise;
}

export async function ensureReactFlowCssLoadedWithRetry(): Promise<unknown> {
  let lastError: unknown;
  for (let attempt = 1; attempt <= 3; attempt += 1) {
    try {
      return await ensureReactFlowCssLoaded();
    } catch (error) {
      lastError = error;
      if (attempt < 3) {
        await new Promise((resolve) => window.setTimeout(resolve, 250));
      }
    }
  }
  throw lastError;
}
