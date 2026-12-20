/**
 * Browser USB thermal printer drivers via WebSerial (preferred) and WebUSB (fallback).
 */

interface SerialPortLike {
  open(options: { baudRate: number }): Promise<void>;
  close(): Promise<void>;
  writable: WritableStream<Uint8Array> | null;
}

interface UsbDeviceLike {
  open(): Promise<void>;
  close(): Promise<void>;
  selectConfiguration(configurationValue: number): Promise<void>;
  claimInterface(interfaceNumber: number): Promise<void>;
  releaseInterface(interfaceNumber: number): Promise<void>;
  transferOut(endpointNumber: number, data: BufferSource): Promise<unknown>;
  configuration: {
    interfaces: {
      interfaceNumber: number;
      alternate: {
        interfaceClass: number;
        endpoints: { direction: string; endpointNumber: number }[];
      };
    }[];
  } | null;
}

interface UsbDeviceFilter {
  vendorId?: number | undefined;
  classCode?: number | undefined;
}

type UsbConnectionMethod = 'webserial' | 'webusb';

interface UsbPrinterConfig {
  /** Reopen the printer this browser was already allowed to use, without asking. */
  readonly remembered?: boolean | undefined;
  readonly preferredMethod?: UsbConnectionMethod | undefined;
  readonly baudRate?: number | undefined;
  readonly vendorId?: number | undefined;
}

export function isWebSerialSupported(): boolean {
  return typeof navigator !== 'undefined' && 'serial' in navigator;
}

export function isWebUsbSupported(): boolean {
  return typeof navigator !== 'undefined' && 'usb' in navigator;
}

export function bestUsbMethod(): UsbConnectionMethod | null {
  if (isWebSerialSupported()) return 'webserial';
  if (isWebUsbSupported()) return 'webusb';
  return null;
}

/** With several allowed devices the printer cannot be told apart, so the user picks it again. */
function onlyRemembered<T>(devices: readonly T[]): T {
  const [device] = devices;
  if (!device || devices.length > 1) throw new Error('Choose the receipt printer again.');
  return device;
}

export class WebSerialPrinter {
  private port: SerialPortLike | null = null;
  private writer: WritableStreamDefaultWriter<Uint8Array> | null = null;

  async connect(config: UsbPrinterConfig = {}): Promise<void> {
    if (!isWebSerialSupported()) {
      throw new Error('WebSerial is not supported in this browser.');
    }
    const serial = (
      navigator as unknown as {
        serial: {
          requestPort: () => Promise<SerialPortLike>;
          getPorts: () => Promise<SerialPortLike[]>;
        };
      }
    ).serial;
    if (this.port) await this.disconnect();
    const port = config.remembered
      ? onlyRemembered(await serial.getPorts())
      : await serial.requestPort();
    try {
      await port.open({ baudRate: config.baudRate ?? 9600 });
      if (!port.writable) throw new Error('Serial port is not writable.');
      this.writer = port.writable.getWriter();
      this.port = port;
    } catch (err) {
      await port.close().catch(() => undefined);
      throw err;
    }
  }

  async write(data: Uint8Array): Promise<void> {
    if (!this.writer) throw new Error('USB serial printer is not connected.');
    await this.writer.write(data);
  }

  async disconnect(): Promise<void> {
    if (this.writer) {
      this.writer.releaseLock();
      this.writer = null;
    }
    if (this.port) {
      const port = this.port;
      this.port = null;
      await port.close();
    }
  }

  isConnected(): boolean {
    return this.port !== null && this.writer !== null;
  }
}

export class WebUsbPrinter {
  private device: UsbDeviceLike | null = null;
  private interfaceNumber = 0;
  private endpointOut = 1;

  async connect(config: UsbPrinterConfig = {}): Promise<void> {
    if (!isWebUsbSupported()) {
      throw new Error('WebUSB is not supported in this browser.');
    }
    const filters: UsbDeviceFilter[] = config.vendorId
      ? [{ vendorId: config.vendorId }]
      : [{ classCode: 7 }];
    const usb = (
      navigator as unknown as {
        usb: {
          requestDevice: (options: { filters: UsbDeviceFilter[] }) => Promise<UsbDeviceLike>;
          getDevices: () => Promise<UsbDeviceLike[]>;
        };
      }
    ).usb;
    if (this.device) await this.disconnect();
    const device = config.remembered
      ? onlyRemembered(await usb.getDevices())
      : await usb.requestDevice({ filters });
    try {
      await device.open();
      if (device.configuration === null) await device.selectConfiguration(1);
      const iface = device.configuration?.interfaces.find((i) => i.alternate.interfaceClass === 7);
      if (!iface) throw new Error('USB device has no printer interface.');
      const ep = iface.alternate.endpoints.find((e) => e.direction === 'out');
      if (!ep) throw new Error('USB printer has no output endpoint.');
      await device.claimInterface(iface.interfaceNumber);
      this.interfaceNumber = iface.interfaceNumber;
      this.endpointOut = ep.endpointNumber;
      this.device = device;
    } catch (err) {
      await device.close().catch(() => undefined);
      throw err;
    }
  }

  async write(data: Uint8Array): Promise<void> {
    if (!this.device) throw new Error('WebUSB printer is not connected.');
    await this.device.transferOut(this.endpointOut, Uint8Array.from(data).buffer);
  }

  async disconnect(): Promise<void> {
    if (this.device) {
      const device = this.device;
      this.device = null;
      try {
        await device.releaseInterface(this.interfaceNumber);
      } finally {
        await device.close();
      }
    }
  }

  isConnected(): boolean {
    return this.device !== null;
  }
}
