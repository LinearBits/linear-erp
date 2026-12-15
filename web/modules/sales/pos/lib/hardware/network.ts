/**
 * Network receipt printer drivers: HTTP POST (Star CloudPRNT / Epson ePOS)
 * and WebSocket -> raw TCP (port 9100) local bridge.
 */

interface NetworkPrinterConfig {
  readonly host: string;
  readonly port?: number | undefined;
  readonly protocol: 'raw' | 'http';
  readonly wsBridgeUrl?: string | undefined;
  readonly httpPath?: string | undefined;
  readonly timeoutMs?: number | undefined;
}

const BLOCKED_PRINTER_HOSTS = new Set([
  '169.254.169.254',
  'fd00:ec2::254',
  'metadata.google.internal',
  'metadata.goog',
]);

const HOST_SHAPE =
  'Enter the printer as a hostname or IP address, with :port after it if you need one.';

/**
 * The printer's address as typed: a hostname or IP address, alone or as
 * `host:port` (`[::1]:9100` for IPv6). A port typed here is the one used.
 */
export function parsePrinterAddress(address: string): {
  readonly host: string;
  readonly port: number | undefined;
} {
  const trimmed = address.trim();
  if (!trimmed) throw new Error('Printer host is required.');
  if (trimmed.includes('://')) {
    throw new Error('Printer host must not include a URL scheme such as http://.');
  }
  if (/[\s/\\@?#]/.test(trimmed)) throw new Error(HOST_SHAPE);
  // An IPv6 address typed without brackets has no room for a port: it is the host as it is.
  if (/^[0-9a-f:.]+$/i.test(trimmed) && trimmed.split(':').length > 2) {
    if (BLOCKED_PRINTER_HOSTS.has(trimmed.toLowerCase())) {
      throw new Error('Printer host is not allowed.');
    }
    return { host: trimmed, port: undefined };
  }
  const parts =
    /^\[([0-9a-f:.]+)\](?::(\d+))?$/i.exec(trimmed) ?? /^([^:[\]]+)(?::(\d+))?$/.exec(trimmed);
  const host = parts?.[1] ?? '';
  if (!parts || !host) throw new Error(HOST_SHAPE);
  const port = parts[2] === undefined ? undefined : Number(parts[2]);
  if (port !== undefined && (port < 1 || port > 65535)) {
    throw new Error('Printer port must be between 1 and 65535.');
  }
  if (BLOCKED_PRINTER_HOSTS.has(host.toLowerCase())) {
    throw new Error('Printer host is not allowed.');
  }
  return { host, port };
}

/** The host of a printer address, without any port typed after it. */
export function validatePrinterHost(host: string): string {
  return parsePrinterAddress(host).host;
}

export function validatePrinterHttpPath(path: string): string {
  const trimmed = (path || '/print').trim();
  if (!trimmed.startsWith('/')) throw new Error('Printer HTTP path must start with /.');
  if (trimmed.includes('://') || trimmed.includes('@')) {
    throw new Error('Printer HTTP path is invalid.');
  }
  return trimmed;
}

function buildPrinterHttpUrl(address: string, fallbackPort: number, path: string): string {
  const typed = parsePrinterAddress(address);
  const safePath = validatePrinterHttpPath(path);
  const port = typed.port ?? fallbackPort;
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error('Printer port must be between 1 and 65535.');
  }
  const host = typed.host.includes(':') ? `[${typed.host}]` : typed.host;
  return `http://${host}:${port}${safePath}`;
}

export class HttpNetworkPrinter {
  private config: NetworkPrinterConfig | null = null;

  configure(config: NetworkPrinterConfig): void {
    validatePrinterHost(config.host);
    if (config.httpPath) validatePrinterHttpPath(config.httpPath);
    this.config = { ...config, protocol: 'http' };
  }

  async write(data: Uint8Array): Promise<void> {
    if (!this.config) throw new Error('Network printer is not configured.');
    const url = buildPrinterHttpUrl(
      this.config.host,
      this.config.port ?? 80,
      this.config.httpPath ?? '/print',
    );
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), this.config.timeoutMs ?? 5000);
    try {
      const res = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/octet-stream' },
        body: Uint8Array.from(data).buffer,
        signal: controller.signal,
      });
      if (!res.ok) throw new Error(`Printer HTTP error: ${res.status} ${res.statusText}`);
    } finally {
      clearTimeout(timer);
    }
  }

  async testConnection(): Promise<boolean> {
    if (!this.config) return false;
    const url = buildPrinterHttpUrl(this.config.host, this.config.port ?? 80, '/');
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), this.config.timeoutMs ?? 3000);
    try {
      const res = await fetch(url, { method: 'HEAD', signal: controller.signal });
      return res.ok || res.status === 405;
    } catch {
      return false;
    } finally {
      clearTimeout(timer);
    }
  }
}

function detachWebSocketHandlers(ws: WebSocket): void {
  ws.onopen = null;
  ws.onmessage = null;
  ws.onerror = null;
  ws.onclose = null;
}

export class WsBridgePrinter {
  private config: NetworkPrinterConfig | null = null;
  private ws: WebSocket | null = null;
  private connected = false;
  private abortPendingConnect: ((reason: Error) => void) | null = null;

  configure(config: NetworkPrinterConfig): void {
    validatePrinterHost(config.host);
    this.config = { ...config, protocol: 'raw' };
  }

  async connect(): Promise<void> {
    if (!this.config?.wsBridgeUrl) {
      throw new Error('WebSocket bridge URL is not configured.');
    }
    // Close any prior active or pending socket before opening a new bridge connection.
    this.disconnect();
    const cfg = this.config;
    return new Promise<void>((resolve, reject) => {
      let ws: WebSocket;
      try {
        ws = new WebSocket(cfg.wsBridgeUrl!);
      } catch (err) {
        reject(err instanceof Error ? err : new Error(String(err)));
        return;
      }
      ws.binaryType = 'arraybuffer';
      this.ws = ws;

      let settled = false;
      let timer: ReturnType<typeof setTimeout> | null = null;

      const fail = (err: Error, closeSocket = true) => {
        if (this.ws === ws) {
          this.ws = null;
          this.connected = false;
        }
        if (this.abortPendingConnect === abort) {
          this.abortPendingConnect = null;
        }
        if (timer !== null) {
          clearTimeout(timer);
          timer = null;
        }
        detachWebSocketHandlers(ws);
        if (closeSocket) {
          try {
            ws.close();
          } catch {
            // Ignore close errors while tearing down a failed bridge socket.
          }
        }
        if (!settled) {
          settled = true;
          reject(err);
        }
      };

      const abort = (reason: Error) => fail(reason, true);
      this.abortPendingConnect = abort;

      timer = setTimeout(() => {
        fail(new Error('WebSocket bridge connection timeout.'), true);
      }, cfg.timeoutMs ?? 5000);

      ws.onopen = () => {
        if (this.ws !== ws) return;
        try {
          const typed = parsePrinterAddress(cfg.host);
          ws.send(
            JSON.stringify({
              action: 'connect',
              host: typed.host,
              port: typed.port ?? cfg.port ?? 9100,
            }),
          );
        } catch (err) {
          fail(err instanceof Error ? err : new Error(String(err)), true);
        }
      };

      ws.onmessage = (event) => {
        if (this.ws !== ws || typeof event.data !== 'string') return;
        let msg: { status?: string; error?: string };
        try {
          msg = JSON.parse(event.data) as { status?: string; error?: string };
        } catch {
          return;
        }
        if (msg.status === 'error') {
          fail(new Error(`Bridge failed to connect: ${msg.error ?? 'unknown error'}`), true);
          return;
        }
        if (timer !== null) {
          clearTimeout(timer);
          timer = null;
        }
        if (this.abortPendingConnect === abort) {
          this.abortPendingConnect = null;
        }
        ws.onmessage = null;
        this.connected = true;
        if (!settled) {
          settled = true;
          resolve();
        }
      };

      ws.onerror = () => {
        if (this.ws !== ws) return;
        fail(new Error('WebSocket bridge connection error.'), true);
      };

      ws.onclose = () => {
        if (this.ws !== ws) return;
        fail(new Error('WebSocket bridge closed before printer connection was confirmed.'), false);
      };
    });
  }

  async write(data: Uint8Array): Promise<void> {
    if (!this.ws || !this.connected) throw new Error('WebSocket bridge is not connected.');
    this.ws.send(Uint8Array.from(data).buffer);
  }

  disconnect(): void {
    const abort = this.abortPendingConnect;
    this.abortPendingConnect = null;
    if (abort) {
      abort(new Error('WebSocket bridge disconnected before connection completed.'));
      return;
    }
    const ws = this.ws;
    this.ws = null;
    this.connected = false;
    if (ws) {
      detachWebSocketHandlers(ws);
      ws.close();
    }
  }

  isConnected(): boolean {
    return this.connected;
  }
}
