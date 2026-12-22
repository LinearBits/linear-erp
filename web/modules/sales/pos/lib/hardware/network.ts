/**
 * Prints to a receipt printer on the shop's network. A page cannot open a
 * socket to one, so the server sends the bytes; it does so only when it runs
 * inside the shop.
 */

import { callErpFunction } from '@erp-platform/api/client';

export const PRINTER_PORT = 9100;
const LAST_PRINTER_PORT = 9109;

const HOST_SHAPE =
  'Enter the printer as a hostname or IP address, with :port after it if you need one.';

/** The printer's address as typed: a hostname or IPv4 address, alone or as `host:port`. */
export function parsePrinterAddress(address: string): {
  readonly host: string;
  readonly port: number | undefined;
} {
  const trimmed = address.trim();
  if (!trimmed) throw new Error('Enter the printer’s address.');
  if (trimmed.includes('://')) {
    throw new Error('Enter only the printer’s address, without http://.');
  }
  const parts = /^([^\s:/\\@?#[\]]+)(?::(\d+))?$/.exec(trimmed);
  const host = parts?.[1];
  if (!host) throw new Error(HOST_SHAPE);
  const port = parts[2] === undefined ? undefined : Number(parts[2]);
  if (port !== undefined && (port < PRINTER_PORT || port > LAST_PRINTER_PORT)) {
    throw new Error('A receipt printer’s port is between 9100 and 9109. Most use 9100.');
  }
  return { host, port };
}

function base64(data: Uint8Array): string {
  let bin = '';
  for (let at = 0; at < data.length; at += 0x8000) {
    bin += String.fromCharCode(...data.subarray(at, at + 0x8000));
  }
  return btoa(bin);
}

/** Sends one job to a printer the till does not stay connected to. */
export async function sendToShopPrinter(address: string, data: Uint8Array): Promise<void> {
  const { host, port = PRINTER_PORT } = parsePrinterAddress(address);
  await callErpFunction('printToShopPrinter', { host, port, data: base64(data) });
}

export class ShopNetworkPrinter {
  private address: { readonly host: string; readonly port: number } | null = null;

  /** Fails unless the printer answers the server. */
  async connect(address: string): Promise<void> {
    const typed = parsePrinterAddress(address);
    const next = { host: typed.host, port: typed.port ?? PRINTER_PORT };
    await callErpFunction('printToShopPrinter', next);
    this.address = next;
  }

  async write(data: Uint8Array): Promise<void> {
    if (!this.address) throw new Error('The network printer is not connected.');
    await callErpFunction('printToShopPrinter', { ...this.address, data: base64(data) });
  }
}
