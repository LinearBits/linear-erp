import { cn, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import {
  choosePrinter,
  printerChoice,
  PRINTER_PLACES,
  type PrinterPlace,
} from '../lib/kitchenPrinterRule';
import type { StoreRule } from '../lib/storeRuleTypes';
import { SettingRow } from './SettingRows';

/** Where a kitchen station prints, and the printer's address when it is on the network. */
export function PrinterRuleInput({
  rule,
  value,
  error,
  disabled,
  onChange,
}: {
  readonly rule: StoreRule;
  readonly value: string;
  readonly error: string | undefined;
  readonly disabled: boolean;
  readonly onChange: (value: string) => void;
}) {
  const { place, address } = printerChoice(value);
  return (
    <>
      <SettingRow label={rule.label} hint={rule.hint}>
        {(id) => (
          <select
            id={id}
            name={`${rule.key}_place`}
            className={cn(INPUT_CLS, 'erp-select')}
            disabled={disabled}
            value={place}
            onChange={(e) => onChange(choosePrinter(e.target.value as PrinterPlace))}
          >
            {PRINTER_PLACES.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        )}
      </SettingRow>
      {place === 'network' && (
        <SettingRow label={`${rule.label}: address`} error={error}>
          {(id) => (
            <TextInput
              id={id}
              name={rule.key}
              autoComplete="off"
              spellCheck={false}
              placeholder="192.168.1.60"
              disabled={disabled}
              value={address}
              onChange={(e) => onChange(choosePrinter('network', e.target.value))}
            />
          )}
        </SettingRow>
      )}
    </>
  );
}
