import {
  createAppRuntime as baseCreateAppRuntime,
  type CreateAppRuntimeOptions,
} from '@linearbits/shell-kit/runtime/createAppRuntime';
import type { AppRuntime } from './appRuntimeTypes';

export {
  DEFAULT_QUERY_GC_TIME_MS,
  DEFAULT_QUERY_STALE_TIME_MS,
  attachRuntimeQueryClient,
  getOrCreateRuntimeQueryClient,
  getQueryClientProvider,
  isQueryRuntimeReady,
  registerQueryRuntime,
  subscribeRuntimeQueryClient,
  type CreateAppRuntimeOptions,
  type QueryClientProviderComponent,
  type QueryRuntimeRegistration,
} from '@linearbits/shell-kit/runtime/createAppRuntime';

export type DisposableAppRuntime = AppRuntime & { dispose: () => void };

export function createAppRuntime(options?: CreateAppRuntimeOptions): DisposableAppRuntime {
  const runtime = baseCreateAppRuntime(options);
  return Object.assign(runtime, {
    dispose() {
      runtime.resetAccountState();
    },
  });
}

export function createTestRuntime(options: CreateAppRuntimeOptions = {}): DisposableAppRuntime {
  return createAppRuntime({
    ...options,
    defaultGcTimeMs: options.defaultGcTimeMs ?? 0,
  });
}
