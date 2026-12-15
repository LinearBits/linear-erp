import { Chip } from '@linearbits/sdk/ui';

const HTTP_STATUS_TEXT: Readonly<Record<number, string>> = {
  100: '100 Continue',
  200: '200 OK',
  201: '201 Created',
  202: '202 Accepted',
  204: '204 No Content',
  301: '301 Moved Permanently',
  302: '302 Found',
  304: '304 Not Modified',
  400: '400 Bad Request',
  401: '401 Unauthorized',
  403: '403 Forbidden',
  404: '404 Not Found',
  405: '405 Method Not Allowed',
  408: '408 Request Timeout',
  409: '409 Conflict',
  422: '422 Unprocessable Entity',
  429: '429 Too Many Requests',
  500: '500 Internal Server Error',
  502: '502 Bad Gateway',
  503: '503 Service Unavailable',
  504: '504 Gateway Timeout',
};

export function httpStatusDescription(code: number): string {
  if (code <= 0) return 'No HTTP response';
  return HTTP_STATUS_TEXT[code] ?? `HTTP ${code}`;
}

export function httpStatusTone(code: number): 'good' | 'muted' | 'warn' | 'bad' {
  if (code <= 0 || code >= 500) return 'bad';
  if (code >= 400) return 'warn';
  if (code >= 300) return 'muted';
  return 'good';
}

/**
 * Color-coded monospace HTTP status code badge with full RFC description tooltip
 * (ported from archived linear-erp Supabase `StatusCode`, O06).
 */
export function StatusCode({
  code,
  fallbackText,
  className,
}: {
  readonly code: number;
  /** Displayed when `code <= 0` (e.g. network timeout / DNS error). */
  readonly fallbackText?: string | undefined;
  readonly className?: string | undefined;
}) {
  const description = httpStatusDescription(code);
  const text = code > 0 ? String(code) : (fallbackText ?? 'No reply');
  return (
    <span data-testid="status-code" title={description} className={className}>
      <Chip tone={httpStatusTone(code)} mono icon={null}>
        {text}
      </Chip>
    </span>
  );
}
