import { useRef, type ReactElement, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRightIcon, LockIcon, PuzzleIcon, type LucideIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpToolbar } from '@erp/components/PageKit';
import { PendingChangesBar } from '@erp/components/PendingChangesBar';

/** "You can see this; someone else can change it." */
export function ReadOnlyNote({ children }: { readonly children: ReactNode }) {
  return (
    <p
      className={cn(
        chromeText.sm,
        'flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2 text-ink2',
      )}
    >
      <LockIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
      {children}
    </p>
  );
}

/** A settings page whose app is off: says so, with a way into Apps for a viewer who may open it. */
export function AppOffState({
  icon,
  title,
  hint,
}: {
  readonly icon: ReactElement;
  readonly title: string;
  readonly hint: string;
}) {
  const can = useErpCan();
  return (
    <EmptyState
      icon={icon}
      title={title}
      hint={hint}
      action={
        can('plugins:view') ? (
          <ButtonLink
            to={erpModulePath('settings', 'apps')}
            icon={<PuzzleIcon className="size-3.5" />}
          >
            Open Apps
          </ButtonLink>
        ) : undefined
      }
    />
  );
}

/** A hued icon tile, the settings pages' visual anchor. */
function HueIcon({
  icon: Icon,
  className,
}: {
  readonly icon: LucideIcon;
  readonly className?: string;
}) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        'grid size-8 shrink-0 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]',
        className,
      )}
    >
      <Icon className="size-4" />
    </span>
  );
}

export interface SettingsLink {
  readonly to: string;
  readonly label: string;
  readonly description: string;
  readonly icon: LucideIcon;
}

/** Records a settings page depends on, kept on their own screens. */
export function SettingsLinkList({
  label,
  links,
}: {
  readonly label: string;
  readonly links: readonly SettingsLink[];
}) {
  if (links.length === 0) return null;
  return (
    <ul aria-label={label} className="flex flex-col divide-y divide-edge">
      {links.map((link) => (
        <li key={link.to}>
          <Link
            to={link.to}
            className={cn(
              focusRing,
              'group flex min-w-0 items-center gap-3 px-3 py-2 transition-colors hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
            )}
          >
            <HueIcon icon={link.icon} className="size-7" />
            <span className="min-w-0 flex-1">
              <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                {link.label}
              </span>
              <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                {link.description}
              </span>
            </span>
            <ChevronRightIcon
              aria-hidden="true"
              className="size-4 shrink-0 text-ink3 transition-transform group-hover:translate-x-0.5 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
            />
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** A labelled value in a definition list (profile, terminal config). */
export function FactRow({ label, value }: { readonly label: string; readonly value: ReactNode }) {
  return (
    <div className="flex min-w-0 items-baseline justify-between gap-3 py-1.5">
      <dt className={cn(chromeText.xs, 'shrink-0 text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 truncate text-end text-ink tabular-nums')}>
        {value}
      </dd>
    </div>
  );
}

/**
 * A settings form's footer, one for all its cards: Save stays off until
 * something changes and Discard shows only then. It is kept in view at the
 * bottom and paired with a floating PendingChangesBar (⌘S).
 */
export function SaveBar({
  dirty,
  saving,
  saveLabel,
  onDiscard,
}: {
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly saveLabel: string;
  readonly onDiscard: () => void;
}) {
  const anchorRef = useRef<HTMLDivElement>(null);
  return (
    <div ref={anchorRef}>
      <ErpToolbar
        label="Save changes"
        sticky="bottom"
        start={
          dirty ? (
            <span className={cn(chromeText.xs, 'inline-flex items-center gap-1.5 text-ink2')}>
              <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-warn" />
              <span>Unsaved changes</span>
            </span>
          ) : undefined
        }
        end={
          <>
            {dirty && (
              <Btn variant="quiet" disabled={saving} onClick={onDiscard}>
                Discard changes
              </Btn>
            )}
            <Btn type="submit" variant="primary" disabled={!dirty} loading={saving}>
              {saveLabel}
            </Btn>
          </>
        }
      />
      <PendingChangesBar
        count={dirty ? 1 : 0}
        message="You have unsaved settings"
        saveLabel={saveLabel}
        discardLabel="Discard"
        isSaving={saving}
        onDiscard={onDiscard}
        onSave={() => {
          anchorRef.current?.closest('form')?.requestSubmit();
        }}
      />
    </div>
  );
}
