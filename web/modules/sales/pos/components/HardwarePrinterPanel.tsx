import { useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import {
  BarcodeIcon,
  CheckCircle2Icon,
  PlugIcon,
  PrinterIcon,
  SendIcon,
  UnplugIcon,
  VaultIcon,
  WifiIcon,
} from 'lucide-react';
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
  isWebSerialSupported,
  isWebUsbSupported,
  loadSavedPrinterConfig,
  printerManager,
  savePrinterConfig,
  type PrinterConfig,
  type PrinterConnectionType,
  type UsbConnectionMethod,
} from '../lib/hardware/printerManager';
import { useWedgeScanner } from '../lib/useTillDevice';
import { errorText } from '../lib/errors';

/**
 * Connects and tests the receipt printer (USB, serial, or on the shop's
 * network), the cash drawer plugged into it, and a barcode scanner.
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
  const [usbMethod, setUsbMethod] = useState<UsbConnectionMethod>(
    saved?.type === 'usb' ? (saved.usbMethod ?? 'webserial') : 'webusb',
  );
  const [host, setHost] = useState(saved?.host ?? '');
  const [openDrawerOnCash, setOpenDrawerOnCash] = useState(saved?.openDrawerOnCash ?? true);
  const [autoPrintReceipt, setAutoPrintReceipt] = useState(saved?.autoPrintReceipt ?? false);
  const [connected, setConnected] = useState(printerManager.isConnected());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [testingScanner, setTestingScanner] = useState(false);
  const [lastScan, setLastScan] = useState<string | null>(null);

  const { queryClient } = useAppRuntime();
  const reconnectQuery = useQuery(
    {
      queryKey: ['erp', 'pos', 'printer-reconnect', saved?.type ?? '', saved?.host ?? ''],
      queryFn: () => {
        if (saved && !printerManager.getConfig()) printerManager.configure(saved);
        return printerManager.reconnectSaved();
      },
      ...LIVE_QUERY,
    },
    queryClient,
  );

  useEffect(() => {
    if (reconnectQuery.data) setConnected(true);
  }, [reconnectQuery.data]);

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
    usbMethod,
    host: host.trim(),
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
      await printerManager.connect();
      savePrinterConfig(cfg);
      setConnected(printerManager.isConnected());
      toast.push('Printer connected', 'success');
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

  const usbSupported = usbMethod === 'webusb' ? isWebUsbSupported() : isWebSerialSupported();

  return (
    <ErpColumns cols={2}>
      <ErpSection
        id="esc-pos-thermal-receipt-printer"
        title="Receipt printer"
        icon={PrinterIcon}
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
              { value: 'usb', label: 'USB' },
              { value: 'network', label: 'Network' },
            ]}
          />
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Printer label">
              <TextInput
                placeholder="Kitchen printer"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
              />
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
            <div className="flex flex-col gap-3">
              <Segments<UsbConnectionMethod>
                label="Kind of USB printer"
                value={usbMethod}
                onChange={(next) => {
                  setUsbMethod(next);
                  setError(null);
                }}
                options={[
                  { value: 'webusb', label: 'USB printer' },
                  { value: 'webserial', label: 'Serial (COM) port' },
                ]}
              />
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {usbSupported
                  ? 'Most printers are USB printers. If yours is not in the list, try Serial. On Windows, a printer with its own driver installed may not open here: print through the driver instead.'
                  : 'Use Chrome or Edge on a computer to print by USB, or connect the printer to the network.'}
              </p>
              {usbMethod === 'webserial' && (
                <Field label="Baud rate" hint="Usually 9600 or 115200. The printer’s manual says.">
                  <TextInput
                    placeholder="9600"
                    inputMode="numeric"
                    value={baudRate}
                    onChange={(e) => setBaudRate(e.target.value)}
                  />
                </Field>
              )}
            </div>
          ) : (
            <Field
              label="Printer address"
              required
              hint="Its IP address on the shop’s network. Works when LinearBits runs on a computer in the shop."
            >
              <TextInput
                value={host}
                autoComplete="off"
                spellCheck={false}
                placeholder="192.168.1.100"
                onChange={(e) => setHost(e.target.value)}
              />
            </Field>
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
                  icon={<SendIcon className="size-3.5" />}
                  loading={busy}
                  onClick={() => void handleTestPrint()}
                >
                  Print test slip
                </Btn>
                <Btn
                  variant="ghost"
                  icon={<VaultIcon className="size-3.5" />}
                  disabled={busy}
                  onClick={() => void handleOpenDrawer()}
                >
                  Kick cash drawer
                </Btn>
                <Btn
                  variant="danger"
                  icon={<UnplugIcon className="size-3.5" />}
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
                  type === 'usb' ? (
                    <PlugIcon className="size-3.5" />
                  ) : (
                    <WifiIcon className="size-3.5" />
                  )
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
        icon={BarcodeIcon}
        padded
        actions={
          <Chip
            tone={testingScanner ? 'good' : 'default'}
            icon={<BarcodeIcon className="size-3" />}
          >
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
              icon={<BarcodeIcon className="size-3.5" />}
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
              <CheckCircle2Icon aria-hidden="true" className="size-4 text-good" />
              <span className={cn(chromeText.sm, 'font-mono text-good')}>
                Last scanned code: {lastScan}
              </span>
            </div>
          ) : (
            <div className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-3 text-ink3">
              <PrinterIcon aria-hidden="true" className="size-4 shrink-0" />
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
