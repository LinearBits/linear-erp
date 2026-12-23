import { describe, expect, it, vi } from 'vitest';
import { ESCPOS, EscPosBuilder, encodeZatcaTlvBase64 } from './escpos';
import { parsePrinterAddress } from './network';
import { callErpFunction } from '@erp-platform/api/client';
import { buildEscPosReceipt, createPrinterManager } from './printerManager';
import { canvasRasterRenderer, type RasterRenderer, type RasterStrip } from './raster';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(async () => ({ sent: 0 })) }));

function indexOfBytes(haystack: Uint8Array, needle: readonly number[]): number {
  for (let at = 0; at + needle.length <= haystack.length; at += 1) {
    if (needle.every((byte, i) => haystack[at + i] === byte)) return at;
  }
  return -1;
}

describe('POS ESC/POS hardware drivers', () => {
  it('builds ESC/POS init, formatted lines, barcode, drawer kick, and paper cut', () => {
    const bytes = new EscPosBuilder()
      .align('center')
      .bold(true)
      .size('double')
      .line('LINEARBITS')
      .bold(false)
      .size('normal')
      .twoColumns('Item', '$12.50', 32)
      .barcode('SALE-001')
      .openDrawer('pin2')
      .cut()
      .build();

    expect(bytes[0]).toBe(ESCPOS.INIT[0]);
    expect(bytes[1]).toBe(ESCPOS.INIT[1]);
    const text = new TextDecoder().decode(bytes);
    expect(text).toContain('LINEARBITS');
    expect(text).toContain('Item');
    expect(text).toContain('$12.50');
    expect(text).toContain('{BSALE-001');
  });

  it('prints what weighed goods weigh and cost per unit', () => {
    const bytes = buildEscPosReceipt(
      {
        store: { name: 'Noor Spices' },
        receipt: { number: 'INV-1', date: '2026-12-20', time: '09:30' },
        items: [
          { name: 'Cumin', quantity: 1, unit: 'kg', unitPrice: 300, total: 300 },
          { name: 'Saffron', quantity: 2.5, unit: 'g', unitPrice: 3, total: 7.5 },
        ],
        totals: { subtotal: 307.5, tax: 0, total: 307.5 },
        payments: [{ method: 'cash', amount: 307.5 }],
      },
      { width: 48, currency: 'EGP', decimals: 2 },
    );
    const text = new TextDecoder().decode(bytes);
    expect(text).toMatch(/Cumin\n {2}1 kg @ EGP 300\.00\/kg +EGP 300\.00\n/);
    expect(text).toMatch(/Saffron\n {2}2\.5 g @ EGP 3\.00\/g +EGP 7\.50\n/);
  });

  it('prints the order type and names the service charge in the receipt’s language', () => {
    const data = {
      store: { name: 'Cafe' },
      receipt: {
        number: 'INV-1',
        date: '2026-12-22',
        time: '20:30',
        orderType: 'dine_in' as const,
      },
      items: [
        { name: 'Soup', quantity: 1, unitPrice: 20, total: 20 },
        {
          name: 'Service charge 10%',
          quantity: 1,
          unitPrice: 2,
          total: 2,
          serviceCharge: true,
        },
      ],
      totals: { subtotal: 22, tax: 0, total: 22 },
      payments: [{ method: 'cash', amount: 22 }],
    };
    const english = new TextDecoder().decode(buildEscPosReceipt(data, { width: 48 }));
    expect(english).toContain('Order: Dine in\n');
    expect(english).toMatch(/Service charge 10% +\$2\.00\n/);
    const drawn: string[] = [];
    buildEscPosReceipt(data, {
      width: 48,
      language: 'ar',
      raster: (strip) => {
        drawn.push(strip.text);
        return null;
      },
    });
    expect(drawn).toContain('نوع الطلب: داخل المطعم');
    expect(drawn).toContain('رسوم الخدمة 10%');
  });

  it('formats 58mm and 80mm ESC/POS receipts cleanly', () => {
    const buf = buildEscPosReceipt(
      {
        store: { name: 'Linear Store', address: '100 Main St', phone: '555-0100' },
        receipt: { number: 'INV-42', date: '2026-11-29', time: '09:30', cashier: 'Sam' },
        items: [
          { name: 'Espresso', quantity: 2, unitPrice: 3.5, total: 7 },
          {
            name: 'Single Origin Pour Over Decaf Specialty Coffee',
            quantity: 1,
            unitPrice: 5,
            total: 5,
            discount: 0.5,
          },
        ],
        totals: { subtotal: 12, discount: 0.5, tax: 0.92, total: 12.42 },
        payments: [{ method: 'cash', amount: 20 }],
        change: 7.58,
        barcode: 'INV-42',
      },
      { width: 32, currency: '$', decimals: 2, openDrawer: true, cut: true },
    );

    const decoded = new TextDecoder().decode(buf);
    expect(decoded).toContain('Linear Store');
    expect(decoded).toContain('INV-42');
    expect(decoded).toContain('TOTAL');
    expect(decoded).toContain('$12.42');
    expect(decoded).toContain('Change');
  });

  it('prints to a network printer through the server, and connects only when it answers', async () => {
    const call = vi.mocked(callErpFunction);
    call.mockClear();
    const mgr = createPrinterManager();
    mgr.configure({ type: 'network', host: '192.168.1.88', paperWidth: 58 });
    await mgr.connect();
    expect(call.mock.calls[0]).toEqual([
      'printToShopPrinter',
      { host: '192.168.1.88', port: 9100 },
    ]);
    expect(mgr.paperColumns()).toBe(32);

    await mgr.openDrawer();
    const sent = call.mock.calls[1]?.[1] as { data: string };
    expect(Uint8Array.from(atob(sent.data), (c) => c.charCodeAt(0))).toEqual(
      new EscPosBuilder().openDrawer('pin2').build(),
    );

    call.mockRejectedValueOnce(new Error('The printer does not answer.'));
    const off = createPrinterManager();
    off.configure({ type: 'network', host: '192.168.1.89:9101' });
    await expect(off.connect()).rejects.toThrow('does not answer');
    expect(off.isConnected()).toBe(false);
  });

  it('opens a USB printer as one even where the browser also has serial ports', async () => {
    const transferOut = vi.fn(async () => undefined);
    const device = () => ({
      open: vi.fn(async () => undefined),
      close: vi.fn(async () => undefined),
      claimInterface: vi.fn(async () => undefined),
      releaseInterface: vi.fn(async () => undefined),
      transferOut,
      configuration: {
        interfaces: [
          {
            interfaceNumber: 0,
            alternate: {
              interfaceClass: 7,
              endpoints: [
                { direction: 'in', endpointNumber: 1 },
                { direction: 'out', endpointNumber: 2 },
              ],
            },
          },
        ],
      },
    });
    const requestPort = vi.fn();
    const requestDevice = vi.fn(async () => device());
    const getDevices = vi.fn(async () => [device()]);
    vi.stubGlobal('navigator', {
      serial: { requestPort, getPorts: vi.fn() },
      usb: { requestDevice, getDevices },
    });
    try {
      const mgr = createPrinterManager();
      mgr.configure({ type: 'usb', usbMethod: 'webusb' });
      await mgr.connect();
      expect(requestDevice).toHaveBeenCalledWith({ filters: [{ classCode: 7 }] });
      expect(requestPort).not.toHaveBeenCalled();
      await mgr.printTestSlip();
      expect(transferOut).toHaveBeenLastCalledWith(2, expect.anything());

      // Switched off and on again: the browser hands out a new device for it.
      transferOut.mockClear();
      transferOut.mockRejectedValueOnce(new Error('The device was disconnected.'));
      await mgr.openDrawer();
      expect(getDevices).toHaveBeenCalledTimes(1);
      expect(transferOut).toHaveBeenCalledTimes(2);

      transferOut.mockRejectedValueOnce(new Error('The device was disconnected.'));
      getDevices.mockResolvedValueOnce([]);
      await expect(mgr.openDrawer()).rejects.toThrow('Choose the receipt printer again');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('connects the saved USB printer again after a page load, without asking', async () => {
    const saved = (config: object) =>
      vi.stubGlobal('window', { localStorage: { getItem: () => JSON.stringify(config) } });
    const write = vi.fn(async () => undefined);
    const port = {
      open: vi.fn(async () => undefined),
      close: vi.fn(async () => undefined),
      writable: { getWriter: () => ({ write, releaseLock: vi.fn() }) },
    };
    const requestPort = vi.fn();
    const getPorts = vi.fn(async () => [port]);
    vi.stubGlobal('navigator', { serial: { requestPort, getPorts } });
    try {
      saved({ type: 'usb', baudRate: 115200, autoPrintReceipt: true });
      const mgr = createPrinterManager();
      const both = await Promise.all([mgr.reconnectSaved(), mgr.reconnectSaved()]);
      expect(both).toEqual([true, true]);
      expect(port.open).toHaveBeenCalledTimes(1);
      expect(port.open).toHaveBeenCalledWith({ baudRate: 115200 });
      expect(requestPort).not.toHaveBeenCalled();
      expect(mgr.getConfig()?.autoPrintReceipt).toBe(true);
      await mgr.openDrawer();
      expect(write).toHaveBeenCalledTimes(1);

      getPorts.mockResolvedValueOnce([port, port]);
      expect(await createPrinterManager().reconnectSaved()).toBe(false);
      getPorts.mockResolvedValueOnce([]);
      expect(await createPrinterManager().reconnectSaved()).toBe(false);

      saved({ type: 'usb', autoConnect: false });
      getPorts.mockClear();
      expect(await createPrinterManager().reconnectSaved()).toBe(false);
      expect(getPorts).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('encodes ZATCA TLV Base64 and supports bilingual EN/AR receipts with 3-decimal currency, tips, and QR', () => {
    const tlv = encodeZatcaTlvBase64({
      sellerName: 'Al Noor Cafe',
      taxNumber: '310123456700003',
      timestampIso: '2026-12-05T10:00:00Z',
      totalWithVat: '15.500',
      vatTotal: '2.000',
    });
    // The server prints the same on the A4 invoice (documents/qr_test.go).
    expect(tlv).toBe(
      'AQxBbCBOb29yIENhZmUCDzMxMDEyMzQ1NjcwMDAwMwMUMjAyNi0xMi0wNVQxMDowMDowMFoEBjE1LjUwMAUFMi4wMDA=',
    );
    const rawTlv = atob(tlv);
    expect(rawTlv.charCodeAt(0)).toBe(1);
    expect(rawTlv).toContain('310123456700003');

    const cpBytes = new EscPosBuilder().codePage(22).qrCode(tlv).build();
    expect(cpBytes).toContain(0x1b);
    expect(cpBytes).toContain(22);

    const strips: RasterStrip[] = [];
    const raster: RasterRenderer = (strip, dots) => {
      strips.push(strip);
      return { width: dots, height: 1, data: new Uint8Array(dots / 8).fill(0x55) };
    };
    const receiptBytes = buildEscPosReceipt(
      {
        store: { name: 'Al Noor Cafe', taxId: '310123456700003' },
        receipt: {
          number: 'INV-99',
          date: '2026-12-05',
          time: '10:00',
          cashier: 'Omar',
        },
        items: [{ name: 'Arabic Coffee', quantity: 1, unitPrice: 13.5, total: 13.5 }],
        totals: { subtotal: 13.5, tax: 2.0, tip: 1.5, total: 15.5, taxIncluded: true },
        payments: [{ method: 'cash', amount: 20 }],
        change: 3.0,
      },
      { width: 48, currency: 'KWD', decimals: 3, language: 'bilingual', cut: true, raster },
    );
    const decoded = new TextDecoder().decode(receiptBytes);
    expect(decoded).toContain('Al Noor Cafe');
    expect(strips).toContainEqual(
      expect.objectContaining({
        text: 'VAT / الرقم الضريبي: 310123456700003',
        align: 'center',
        size: 'normal',
      }),
    );
    expect(strips).toContainEqual(
      expect.objectContaining({
        text: 'TOTAL / الإجمالي',
        facing: 'KWD 15.500',
        bold: true,
        size: 'double-height',
      }),
    );
    expect(strips).toContainEqual(
      expect.objectContaining({ text: 'Tip / الإكرامية', facing: 'KWD 1.500' }),
    );
    // 576 dots across 80 mm paper: 72 bytes a row, one row from the stub.
    expect(indexOfBytes(receiptBytes, [0x1d, 0x76, 0x30, 0x00, 72, 0, 1, 0])).toBeGreaterThan(-1);
    // No Arabic leaves as raw UTF-8 for the printer to read as stray glyphs.
    expect(Array.from(receiptBytes).every((byte) => byte < 0x80)).toBe(true);
  });

  it('keeps a receipt the printer has characters for in plain text', () => {
    const raster = vi.fn<RasterRenderer>(() => null);
    const buf = buildEscPosReceipt(
      {
        store: { name: 'Linear Store' },
        receipt: { number: 'INV-43', date: '2026-11-29', time: '09:30' },
        items: [{ name: 'Espresso', quantity: 2, unitPrice: 3.5, total: 7 }],
        totals: { subtotal: 7, tax: 0, total: 7 },
        payments: [{ method: 'cash', amount: 7 }],
      },
      { width: 32, currency: 'EGP', raster },
    );
    expect(raster).not.toHaveBeenCalled();
    expect(new TextDecoder().decode(buf)).toContain('EGP 7.00');
  });

  it('prints ? for what it cannot draw, and a plain space for a no-break one', () => {
    const bytes = new EscPosBuilder({ raster: null })
      .line('شكراً Thanks')
      .twoColumns('Total\u00a0due', '€5', 32)
      .build();
    const text = new TextDecoder().decode(bytes);
    expect(text).toMatch(/\?+ Thanks/);
    expect(text).toContain('Total due');
    expect(text).toContain('?5');
    expect(Array.from(bytes).every((byte) => byte < 0x80)).toBe(true);
  });

  it('draws a two-column row on a canvas and packs its dark pixels into raster bits', () => {
    const strip: RasterStrip = {
      text: 'الإجمالي',
      facing: 'KWD 15.500',
      align: 'left',
      bold: true,
      size: 'double-height',
    };
    expect(canvasRasterRenderer(strip, 384)).toBeNull();

    const drawn: unknown[] = [];
    const ctx = {
      font: '',
      fillStyle: '',
      textBaseline: '',
      textAlign: 'left',
      direction: 'ltr',
      measureText: (text: string) => ({ width: text.length * 10 }),
      fillRect: vi.fn(),
      setTransform: vi.fn(),
      fillText(text: string, x: number, y: number) {
        drawn.push({ text, x, y, align: this.textAlign, direction: this.direction });
      },
      getImageData: (_x: number, _y: number, width: number, height: number) => {
        const data = new Uint8ClampedArray(width * height * 4).fill(255);
        data.fill(0, 0, 4);
        data.fill(0, 9 * 4, 10 * 4);
        return { data };
      },
    };
    vi.stubGlobal('document', {
      createElement: () => ({ width: 0, height: 0, getContext: () => ctx }),
    });
    try {
      const image = canvasRasterRenderer(strip, 384);
      expect(image).toMatchObject({ width: 384, height: 60 });
      expect(image?.data).toHaveLength(48 * 60);
      expect(image?.data[0]).toBe(0x80);
      expect(image?.data[1]).toBe(0x40);
      expect(ctx.setTransform).toHaveBeenCalledWith(1, 0, 0, 2, 0, 0);
      expect(drawn).toEqual([
        { text: 'الإجمالي', x: 0, y: 15, align: 'left', direction: 'rtl' },
        { text: 'KWD 15.500', x: 384, y: 15, align: 'right', direction: 'ltr' },
      ]);

      const crowded = canvasRasterRenderer({ ...strip, text: 'ا'.repeat(30), size: 'normal' }, 384);
      expect(crowded?.height).toBe(60);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('refuses a barcode longer than Code 128 carries instead of wrapping its length byte', () => {
    const longest = new EscPosBuilder().barcode('A'.repeat(253)).build();
    expect(indexOfBytes(longest, [0x1d, 0x6b, 73, 255])).toBeGreaterThan(-1);
    expect(() => new EscPosBuilder().barcode('A'.repeat(254))).toThrow(/too long to print/);
  });

  it('takes a printer address with or without its port', () => {
    expect(parsePrinterAddress('192.168.1.50:9101')).toEqual({ host: '192.168.1.50', port: 9101 });
    expect(parsePrinterAddress(' printer.local ')).toEqual({
      host: 'printer.local',
      port: undefined,
    });
    expect(() => parsePrinterAddress('')).toThrow('Enter the printer');
    expect(() => parsePrinterAddress('192.168.1.50:80')).toThrow('between 9100 and 9109');
    expect(() => parsePrinterAddress('printer.local:abc')).toThrow('hostname or IP address');
    expect(() => parsePrinterAddress('192.168.1.50/admin')).toThrow('hostname or IP address');
    expect(() => parsePrinterAddress('http://printer.local')).toThrow('without http://');
  });
});
