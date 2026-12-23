import { sendJson, unwrapData } from '@erp-platform/api/http';

/** Whose marketing mail a link stops (`/api/v1/public/stop-emails`). The secret travels in the body only. */
export interface StopEmailsLink {
  readonly company: string;
  readonly stopped: boolean;
}

async function ask(path: string, token: string, signal?: AbortSignal): Promise<StopEmailsLink> {
  const { data } = await sendJson<unknown>(`/api/v1/public/stop-emails${path}`, {
    method: 'POST',
    body: { token },
    signal,
  });
  return unwrapData<StopEmailsLink>(data);
}

export const fetchStopEmailsLink = (token: string, signal?: AbortSignal) =>
  ask('/view', token, signal);

export const stopEmails = (token: string) => ask('', token);
