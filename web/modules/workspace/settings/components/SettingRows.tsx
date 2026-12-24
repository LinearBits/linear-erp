import { useId, type ReactNode } from 'react';
import { cn, FormCard, FormCardContent, FormItemLayout } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';

/** The one narrow column a settings form's cards, messages and save bar share. */
export const SETTINGS_COLUMN = 'w-full max-w-3xl';

/** A form's cards, one under the other. */
export function SettingCards({ children }: { readonly children: ReactNode }) {
  return <ErpStack className={SETTINGS_COLUMN}>{children}</ErpStack>;
}

/** A card's settings, one per row; inside an `ErpSection` that section is the card's frame. */
export function SettingRows({
  framed = false,
  children,
}: {
  readonly framed?: boolean | undefined;
  readonly children: ReactNode;
}) {
  return (
    <FormCard className={cn(!framed && 'rounded-none border-0 bg-transparent')}>
      <FormCardContent>{children}</FormCardContent>
    </FormCard>
  );
}

/**
 * One setting: its label and help on the left, the control on the right. A
 * control built from the `id` it is given is named by the label.
 */
export function SettingRow({
  label,
  hint,
  error,
  children,
}: {
  readonly label: ReactNode;
  readonly hint?: ReactNode;
  readonly error?: ReactNode;
  readonly children: ReactNode | ((id: string) => ReactNode);
}) {
  const id = useId();
  const labelled = typeof children === 'function';
  return (
    <FormItemLayout
      layout="horizontal"
      className="settings-row"
      label={labelled ? label : <span>{label}</span>}
      description={hint}
      error={error}
      htmlFor={labelled ? id : undefined}
    >
      {labelled ? children(id) : children}
    </FormItemLayout>
  );
}
