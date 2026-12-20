import { DOTS_PER_COLUMN, EscPosBuilder, type EscPosAlign, type EscPosSize } from './escpos';
import { HttpNetworkPrinter, WsBridgePrinter } from './network';
import { bestUsbMethod, WebSerialPrinter, WebUsbPrinter } from './usb';

export { EscPosBuilder, ESCPOS } from './escpos';
export { buildEscPosReceipt } from './receiptTemplate';
export {
  HttpNetworkPrinter,
  WsBridgePrinter,
  validatePrinterHost,
  validatePrinterHttpPath,
} from './network';
export {
  WebSerialPrinter,
  WebUsbPrinter,
  bestUsbMethod,
  isWebSerialSupported,
  isWebUsbSupported,
} from './usb';

export type PrinterConnectionType = 'usb' | 'network';

export interface PrinterConfig {
  readonly type: PrinterConnectionType;
  readonly host?: string | undefined;
  readonly port?: number | undefined;
  readonly networkProtocol?: 'raw' | 'http' | undefined;
  readonly wsBridgeUrl?: string | undefined;
  readonly httpPath?: string | undefined;
  readonly label?: string | undefined;
  readonly paperWidth?: 58 | 80 | undefined;
  readonly baudRate?: number | undefined;
  readonly openDrawerOnCash?: boolean | undefined;
  /** Print the receipt as soon as a sale completes. */
  readonly autoPrintReceipt?: boolean | undefined;
  /** False once the user disconnects the printer: the till then waits for them to connect it. */
  readonly autoConnect?: boolean | undefined;
}

interface PrintLine {
  readonly text: string;
  readonly bold?: boolean | undefined;
  readonly align?: EscPosAlign | undefined;
  readonly size?: EscPosSize | undefined;
}

export interface PrintJob {
  readonly lines: readonly PrintLine[];
  readonly cut?: boolean | undefined;
  readonly openDrawer?: boolean | undefined;
}

const STORAGE_KEY = 'linearbits:pos:printer-config';

export function loadSavedPrinterConfig(): PrinterConfig | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PrinterConfig>;
    if (parsed.type !== 'usb' && parsed.type !== 'network') return null;
    return parsed as PrinterConfig;
  } catch {
    return null;
  }
}

export function savePrinterConfig(config: PrinterConfig | null): void {
  try {
    if (!config) window.localStorage.removeItem(STORAGE_KEY);
    else window.localStorage.setItem(STORAGE_KEY, JSON.stringify(config));
  } catch {
    /* private mode or quota full */
  }
}

export class PrinterManager {
  private config: PrinterConfig | null = null;
  private usbPrinter: WebSerialPrinter | WebUsbPrinter | null = null;
  private networkPrinter: HttpNetworkPrinter | WsBridgePrinter | null = null;
  private _isConnected = false;
  private reconnecting: Promise<boolean> | null = null;

  configure(config: PrinterConfig): void {
    this.config = config;
  }

  getConfig(): PrinterConfig | null {
    return this.config;
  }

  paperColumns(): number {
    return this.config?.paperWidth === 58 ? 32 : 48;
  }

  /** The paper's print width in dots, for rows printed as an image. */
  paperDots(): number {
    return this.paperColumns() * DOTS_PER_COLUMN;
  }

  /**
   * Connects the printer saved on this till again after a page load, without
   * asking. Resolves false when there is none or it does not answer.
   */
  reconnectSaved(): Promise<boolean> {
    if (this.isConnected()) return Promise.resolve(true);
    this.reconnecting ??= (async () => {
      const saved = loadSavedPrinterConfig();
      if (!saved || saved.autoConnect === false) return false;
      this.configure(saved);
      try {
        await this.connect({ remembered: true });
        return this.isConnected();
      } catch {
        return false;
      }
    })().finally(() => {
      this.reconnecting = null;
    });
    return this.reconnecting;
  }

  async connect({ remembered = false }: { readonly remembered?: boolean } = {}): Promise<void> {
    if (!this.config) throw new Error('Configure a receipt printer before connecting.');
    await this.disconnect().catch(() => undefined);

    if (this.config.type === 'usb') {
      const method = bestUsbMethod();
      if (!method) {
        throw new Error('Neither WebSerial nor WebUSB is supported in this browser.');
      }
      if (method === 'webserial') {
        const printer = new WebSerialPrinter();
        await printer.connect({ baudRate: this.config.baudRate, remembered });
        this.usbPrinter = printer;
      } else {
        const printer = new WebUsbPrinter();
        await printer.connect({ remembered });
        this.usbPrinter = printer;
      }
      this._isConnected = true;
      return;
    }

    const protocol = this.config.networkProtocol ?? 'http';
    if (protocol === 'http') {
      const printer = new HttpNetworkPrinter();
      printer.configure({
        host: this.config.host ?? '',
        port: this.config.port,
        protocol: 'http',
        httpPath: this.config.httpPath,
      });
      this.networkPrinter = printer;
      this._isConnected = true;
    } else {
      const printer = new WsBridgePrinter();
      printer.configure({
        host: this.config.host ?? '',
        port: this.config.port,
        protocol: 'raw',
        wsBridgeUrl: this.config.wsBridgeUrl,
      });
      await printer.connect();
      this.networkPrinter = printer;
      this._isConnected = true;
    }
  }

  async print(job: PrintJob): Promise<void> {
    const b = new EscPosBuilder({ dots: this.paperDots() });
    for (const line of job.lines) {
      if (line.align) b.align(line.align);
      if (line.size) b.size(line.size);
      if (line.bold) b.bold(true);
      b.line(line.text);
      if (line.bold) b.bold(false);
      if (line.size && line.size !== 'normal') b.size('normal');
      if (line.align && line.align !== 'left') b.align('left');
    }
    if (job.openDrawer) b.openDrawer();
    if (job.cut !== false) b.cut();
    await this.sendRaw(b.build());
  }

  async sendRaw(data: Uint8Array): Promise<void> {
    if (this.usbPrinter) {
      await this.usbPrinter.write(data);
    } else if (this.networkPrinter) {
      await this.networkPrinter.write(data);
    } else {
      throw new Error('No receipt printer is connected.');
    }
  }

  async openDrawer(pin: 'pin2' | 'pin5' = 'pin2'): Promise<void> {
    await this.sendRaw(new EscPosBuilder().openDrawer(pin).build());
  }

  async printTestSlip(): Promise<void> {
    await this.print({
      lines: [
        { text: 'LinearBits POS', align: 'center', size: 'double', bold: true },
        { text: 'Printer self-test OK', align: 'center' },
        { text: new Date().toLocaleString(), align: 'center' },
      ],
      cut: true,
    });
  }

  async testConnection(): Promise<boolean> {
    if (!this.config) return false;
    if (this.networkPrinter instanceof HttpNetworkPrinter) {
      return this.networkPrinter.testConnection();
    }
    if (this.usbPrinter) return this.usbPrinter.isConnected();
    return this.isConnected();
  }

  async disconnect(): Promise<void> {
    const usb = this.usbPrinter;
    const net = this.networkPrinter;
    this.usbPrinter = null;
    this.networkPrinter = null;
    this._isConnected = false;
    if (net instanceof WsBridgePrinter) net.disconnect();
    if (usb) await usb.disconnect();
  }

  isConnected(): boolean {
    if (this.networkPrinter instanceof WsBridgePrinter) return this.networkPrinter.isConnected();
    return this._isConnected;
  }
}

export const printerManager = new PrinterManager();

export function createPrinterManager(): PrinterManager {
  return new PrinterManager();
}
