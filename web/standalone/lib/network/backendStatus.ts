import { serviceApiUrl } from '@linearbits/shared/api';
import { backendHealthProbePath } from '@linearbits/shell-kit/network/backendStatus';
import type { AppRuntime } from '../runtime/appRuntimeTypes';

export { backendHealthProbePath };

export async function probeBackend(signalOrRuntime?: AbortSignal | AppRuntime): Promise<boolean> {
  const signal =
    signalOrRuntime && typeof AbortSignal !== 'undefined' && signalOrRuntime instanceof AbortSignal
      ? signalOrRuntime
      : undefined;
  try {
    const res = await fetch(serviceApiUrl('erp', backendHealthProbePath('erp')), {
      headers: { Accept: 'application/json' },
      credentials: 'include',
      ...(signal ? { signal } : {}),
    });
    return res.ok;
  } catch {
    return false;
  }
}
