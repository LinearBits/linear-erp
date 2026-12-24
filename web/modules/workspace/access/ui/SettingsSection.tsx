import { useId, type FormHTMLAttributes, type ReactNode, type Ref } from 'react';
import type { LucideIcon } from 'lucide-react';
import {
  Btn,
  FormCard,
  FormCardContent,
  FormCardFooter,
  FormItemLayout,
  Skeleton,
} from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';

/** A settings section is the card's frame, so the card inside it draws none. */
const IN_SECTION = 'rounded-none rounded-b-[var(--erp-section-radius)] border-0 bg-transparent';

/**
 * A titled, foldable settings block: icon, a status chip beside the title, and
 * a padded body. `rows` gives the body to `SettingRows` or a `SettingForm`,
 * which run edge to edge.
 */
export function SettingsSection({
  title,
  icon,
  description,
  badge,
  rows = false,
  children,
}: {
  readonly title: string;
  readonly icon: LucideIcon;
  readonly description?: ReactNode;
  readonly badge?: ReactNode;
  readonly rows?: boolean | undefined;
  readonly children: ReactNode;
}) {
  return (
    <ErpSection
      title={title}
      icon={icon}
      description={description}
      actions={badge || undefined}
      padded={!rows}
      landmark
      stack={rows ? undefined : 'tight'}
    >
      {children}
    </ErpSection>
  );
}

/** Settings that save as they change, one per row. */
export function SettingRows({ children }: { readonly children: ReactNode }) {
  return (
    <FormCard className={IN_SECTION}>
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
      label={labelled ? label : <span>{label}</span>}
      description={hint}
      error={error}
      htmlFor={labelled ? id : undefined}
    >
      {labelled ? children(id) : children}
    </FormItemLayout>
  );
}

/**
 * Settings that save together, one per row, with Save in the card's footer.
 * Save waits for a change; Cancel, which puts the saved values back, shows
 * only then. A viewer who may not change them gets no footer.
 */
export function SettingForm({
  error,
  dirty,
  saving,
  saveLabel,
  canEdit,
  onCancel,
  actions,
  children,
  ...form
}: Omit<FormHTMLAttributes<HTMLFormElement>, 'children'> & {
  readonly ref?: Ref<HTMLFormElement> | undefined;
  /** What went wrong with the last save. */
  readonly error?: string | null | undefined;
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly saveLabel: string;
  readonly canEdit: boolean;
  readonly onCancel: () => void;
  /** Other actions on the whole card, before Cancel and Save. */
  readonly actions?: ReactNode;
  readonly children: ReactNode;
}) {
  return (
    <FormCard className={IN_SECTION}>
      <form {...form}>
        {error && <ErpFormError className="m-3">{error}</ErpFormError>}
        <FormCardContent>{children}</FormCardContent>
        {canEdit && (
          <FormCardFooter dirty={dirty}>
            {actions}
            {dirty && (
              <Btn variant="quiet" disabled={saving} onClick={onCancel}>
                Cancel
              </Btn>
            )}
            <Btn type="submit" variant="primary" disabled={!dirty} loading={saving}>
              {saveLabel}
            </Btn>
          </FormCardFooter>
        )}
      </form>
    </FormCard>
  );
}

/** The placeholder a settings block shows while its saved values load. */
export function SettingsSkeleton() {
  return (
    <div className="flex flex-col gap-2" role="status" aria-label="Loading saved settings">
      <Skeleton className="h-14 w-full" />
      <Skeleton className="h-8 w-40" />
    </div>
  );
}
