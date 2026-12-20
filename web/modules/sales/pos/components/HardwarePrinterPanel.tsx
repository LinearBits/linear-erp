import { useEffect, useState } from 'react';
import { Barcode, CheckCircle2, Plug, Printer, Send, Unplug, Usb, Vault, Wifi } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ErpColumns, ErpSection, ErpSwitch } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  bestUsbMethod,
  isWebSerialSupported,
  isWebUsbSupported,
  loadSavedPrinterConfig,
  printerManager,
  savePrinterConfig,
  type PrinterConfig,
  type PrinterConnectionType,
} from '../lib/hardware/printerManager';
import { useWedgeScanner } from '../lib/useTillDevice';
import { errorText } from '../lib/errors';

/**
 * Configures and tests ESC/POS thermal receipt printers (WebSerial, WebUSB,
 * HTTP CloudPRNT/ePOS, or WebSocket TCP bridge), cash drawer kick pulses, and
 * keyboard-wedge barcode scanners.
 */
export function HardwarePrinterPanel({
  onScannerTest,
}: {
  /** The scanner test is listening: page shortcuts stand down so a scanned code cannot fire them. */
  readonly onScannerTest?: ((listening: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const [saved] = useState(loadSavedPrinterConfig);
  const [type, setType] = useState<PrinterConnectionType>(saved?.type ?? 'usb');
  const [label, setLabel] = useState(saved?.label ?? 'Front counter printer');
  const [paperWidth, setPaperWidth] = useState<58 | 80>(saved?.paperWidth ?? 80);
  const [baudRate, setBaudRate] = useState(String(saved?.baudRate ?? 9600));
  const [networkProtocol, setNetworkProtocol] = useState<'http' | 'raw'>(
    saved?.networkProtocol ?? 'http',
  );
  const [host, setHost] = useState(saved?.host ?? '192.168.1.100');
  const [port, setPort] = useState(
    String(saved?.port ?? (saved?.networkProtocol === 'raw' ? 9100 : 80)),
  );
  const [httpPath, setHttpPath] = useState(saved?.httpPath ?? '/print');
  const [wsBridgeUrl, setWsBridgeUrl] = useState(saved?.wsBridgeUrl ?? 'ws://localhost:9101');
  const [openDrawerOnCash, setOpenDrawerOnCash] = useState(saved?.openDrawerOnCash ?? true);
  const [autoPrintReceipt, setAutoPrintReceipt] = useState(saved?.autoPrintReceipt ?? false);
  const [connected, setConnected] = useState(printerManager.isConnected());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [testingScanner, setTestingScanner] = useState(false);
  const [lastScan, setLastScan] = useState<string | null>(null);

  useEffect(() => {
    if (saved && !printerManager.getConfig()) printerManager.configure(saved);
    let live = true;
    void printerManager.reconnectSaved().then((ok) => {
      if (live && ok) setConnected(true);
    });
    return () => {
      live = false;
    };
  }, [saved]);

  // A switch changed while connected applies at once: there is no Save to press.
  const keepOption = (option: Partial<PrinterConfig>) => {
    const current = printerManager.getConfig();
    if (!current || !printerManager.isConnected()) return;
    const next = { ...current, ...option };
    printerManager.configure(next);
    savePrinterConfig(next);
  };

  useWedgeScanner((code) => {
    setLastScan(code);
    toast.push(`Scanner read: ${code}`, 'success');
  }, testingScanner);

  const buildConfig = (): PrinterConfig => ({
    type,
    label: label.trim() || 'Receipt printer',
    paperWidth,
    baudRate: Number(baudRate) || 9600,
    networkProtocol,
    host: host.trim(),
    port: Number(port) || (networkProtocol === 'raw' ? 9100 : 80),
    httpPath: httpPath.trim() || '/print',
    wsBridgeUrl: wsBridgeUrl.trim() || 'ws://localhost:9101',
    openDrawerOnCash,
    autoPrintReceipt,
    autoConnect: true,
  });

  const handleConnect = async () => {
    setBusy(true);
    setError(null);
    try {
      const cfg = buildConfig();
      printerManager.configure(cfg);
      savePrinterConfig(cfg);
      await printerManager.connect();
      setConnected(printerManager.isConnected());
      toast.push('Thermal printer connected', 'success');
    } catch (err) {
      setConnected(false);
      setError(errorText(err, 'Could not connect to the printer.'));
    } finally {
      setBusy(false);
    }
  };

  const handleDisconnect = async () => {
    setBusy(true);
    try {
      const config = printerManager.getConfig();
      if (config) savePrinterConfig({ ...config, autoConnect: false });
      await printerManager.disconnect();
      setConnected(false);
      toast.push('Printer disconnected', 'info');
    } finally {
      setBusy(false);
    }
  };

  const handleTestPrint = async () => {
    setBusy(true);
    setError(null);
    try {
      await printerManager.printTestSlip();
      toast.push('Test slip sent to printer', 'success');
    } catch (err) {
      setError(errorText(err, 'Test print failed.'));
    } finally {
      setBusy(false);
    }
  };

  const handleOpenDrawer = async () => {
    setBusy(true);
    setError(null);
    try {
      await printerManager.openDrawer('pin2');
      toast.push('Cash drawer pulse sent', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not pulse the cash drawer.'));
    } finally {
      setBusy(false);
    }
  };

  const usbSupport = bestUsbMethod();

  return (
    <ErpColumns cols={2}>
      <ErpSection
        id="esc-pos-thermal-receipt-printer"
        title="ESC/POS thermal receipt printer"
        icon={Printer}
        padded
        actions={
          <Chip tone={connected ? 'good' : 'default'} icon={null}>
            {connected ? 'Connected' : 'Disconnected'}
          </Chip>
        }
      >
        <div className="flex flex-col gap-3">
          {error && (
            <Notice
              badge="Hardware"
              badgeTone="warning"
              title="Printer error"
              description={error}
            />
          )}
          <Segments<PrinterConnectionType>
            label="Connection"
            value={type}
            onChange={(next) => {
              setType(next);
              setError(null);
            }}
            options={[
              { value: 'usb', label: 'USB (WebSerial / WebUSB)' },
              { value: 'network', label: 'Network (HTTP / TCP Bridge)' },
            ]}
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Printer label">
              <TextInput value={label} onChange={(e) => setLabel(e.target.value)} />
            </Field>
            <Field label="Paper width">
              <select
                className={INPUT_CLS}
                value={String(paperWidth)}
                onChange={(e) => setPaperWidth(e.target.value === '58' ? 58 : 80)}
              >
                <option value="80">80 mm (48 columns)</option>
                <option value="58">58 mm (32 columns)</option>
              </select>
            </Field>
          </div>
          {type === 'usb' ? (
            <div className="flex flex-col gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <Chip
                  tone={isWebSerialSupported() ? 'good' : 'default'}
                  icon={<Usb className="size-3" />}
                >
                  WebSerial {isWebSerialSupported() ? 'available' : 'unavailable'}
                </Chip>
                <Chip
                  tone={isWebUsbSupported() ? 'good' : 'default'}
                  icon={<Usb className="size-3" />}
                >
                  WebUSB {isWebUsbSupported() ? 'available' : 'unavailable'}
                </Chip>
              </div>
              {!usbSupport && (
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  Use Chrome or Edge on desktop for direct USB thermal printing, or switch to
                  Network mode.
                </p>
              )}
              <Field
                label="Serial baud rate"
                hint="Used by WebSerial adapters (usually 9600 or 115200)."
              >
                <TextInput
                  inputMode="numeric"
                  value={baudRate}
                  onChange={(e) => setBaudRate(e.target.value)}
                />
              </Field>
            </div>
          ) : (
            <div className="flex flex-col gap-3">
              <Segments<'http' | 'raw'>
                label="Network protocol"
                value={networkProtocol}
                onChange={(next) => {
                  setNetworkProtocol(next);
                  setPort(next === 'raw' ? '9100' : '80');
                }}
                options={[
                  { value: 'http', label: 'HTTP POST (CloudPRNT / ePOS)' },
                  { value: 'raw', label: 'Raw TCP 9100 (WS bridge)' },
                ]}
              />
              <div className="grid gap-3 sm:grid-cols-2">
                <Field
                  label="Printer host / LAN IP"
                  required
                  hint="A port typed after the host (192.168.1.100:9100) is used instead of the Port box."
                >
                  <TextInput
                    value={host}
                    autoComplete="off"
                    spellCheck={false}
                    placeholder="192.168.1.100"
                    onChange={(e) => setHost(e.target.value)}
                  />
                </Field>
                <Field label="Port">
                  <TextInput
                    inputMode="numeric"
                    autoComplete="off"
                    value={port}
                    onChange={(e) => setPort(e.target.value)}
                  />
                </Field>
              </div>
              {networkProtocol === 'http' ? (
                <Field label="HTTP print path">
                  <TextInput
                    value={httpPath}
                    placeholder="/print"
                    onChange={(e) => setHttpPath(e.target.value)}
                  />
                </Field>
              ) : (
                <Field label="Local WebSocket bridge URL">
                  <TextInput
                    type="url"
                    autoComplete="off"
                    value={wsBridgeUrl}
                    placeholder="ws://localhost:9101"
                    onChange={(e) => setWsBridgeUrl(e.target.value)}
                  />
                </Field>
              )}
            </div>
          )}
          <ErpSwitch
            checked={openDrawerOnCash}
            onChange={(next) => {
              setOpenDrawerOnCash(next);
              keepOption({ openDrawerOnCash: next });
            }}
            label="Open the cash drawer on cash sales"
            hint="Saved on this till. The printer connects again by itself when the till opens."
          />
          <ErpSwitch
            checked={autoPrintReceipt}
            onChange={(next) => {
              setAutoPrintReceipt(next);
              keepOption({ autoPrintReceipt: next });
            }}
            label="Print the receipt after every sale"
            hint="Off: the cashier presses Print receipt when the shopper wants one."
          />
          <div className="flex flex-wrap gap-2 pt-1">
            {connected ? (
              <>
                <Btn
                  variant="ghost"
                  icon={<Send className="size-3.5" />}
                  loading={busy}
                  onClick={() => void handleTestPrint()}
                >
                  Print test slip
                </Btn>
                <Btn
                  variant="ghost"
                  icon={<Vault className="size-3.5" />}
                  disabled={busy}
                  onClick={() => void handleOpenDrawer()}
                >
                  Kick cash drawer
                </Btn>
                <Btn
                  variant="danger"
                  icon={<Unplug className="size-3.5" />}
                  disabled={busy}
                  onClick={() => void handleDisconnect()}
                >
                  Disconnect
                </Btn>
              </>
            ) : (
              <Btn
                variant="primary"
                icon={
                  type === 'usb' ? <Plug className="size-3.5" /> : <Wifi className="size-3.5" />
                }
                loading={busy}
                onClick={() => void handleConnect()}
              >
                {busy ? 'Connecting…' : 'Save & connect printer'}
              </Btn>
            )}
          </div>
        </div>
      </ErpSection>

      <ErpSection
        id="barcode-scanner-peripherals-diagnostics"
        title="Barcode scanner & peripherals diagnostics"
        icon={Barcode}
        padded
        actions={
          <Chip tone={testingScanner ? 'good' : 'default'} icon={<Barcode className="size-3" />}>
            {testingScanner ? 'Listening' : 'Idle'}
          </Chip>
        }
      >
        <div className="flex flex-col gap-3">
          <p className={cn(chromeText.sm, 'text-ink2')}>
            Keyboard-wedge USB and Bluetooth barcode scanners work automatically on the Sell screen
            whenever no text input is focused. Enable the diagnostic listener below and scan any
            product barcode, loyalty card, or receipt number to verify rapid keystroke capture.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <Btn
              variant={testingScanner ? 'danger' : 'primary'}
              icon={<Barcode className="size-3.5" />}
              onClick={() => {
                onScannerTest?.(!testingScanner);
                setTestingScanner(!testingScanner);
              }}
            >
              {testingScanner ? 'Stop scanner test' : 'Start scanner test'}
            </Btn>
            {lastScan && (
              <Btn variant="quiet" onClick={() => setLastScan(null)}>
                Clear
              </Btn>
            )}
          </div>
          {lastScan ? (
            <div className="flex items-center gap-2 rounded-[var(--radius)] border border-good/40 bg-goodbg px-3 py-2">
              <CheckCircle2 aria-hidden="true" className="size-4 text-good" />
              <span className={cn(chromeText.sm, 'font-mono text-good')}>
                Last scanned code: {lastScan}
              </span>
            </div>
          ) : (
            <div className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-3 text-ink3">
              <Printer aria-hidden="true" className="size-4 shrink-0" />
              <span className={chromeText.xs}>
                {testingScanner
                  ? 'Scan a barcode now — characters followed by Enter will appear here.'
                  : 'Click "Start scanner test" to verify your USB or Bluetooth scanner.'}
              </span>
            </div>
          )}
        </div>
      </ErpSection>
    </ErpColumns>
  );
}
