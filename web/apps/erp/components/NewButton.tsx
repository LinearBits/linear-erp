import { PlusIcon } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { Btn } from '@linearbits/sdk/ui';
import { ButtonLink } from './ButtonLink';
import { usePageKeys } from './pageKeys';

type NewTarget =
  | { readonly onClick: () => void; readonly to?: undefined }
  | { readonly to: string; readonly onClick?: undefined };

type NewText =
  | {
      /** What is created, as it reads in a sentence: "invoice" → "New invoice". */
      readonly noun: string;
      readonly label?: string | undefined;
    }
  | {
      /** The action's established wording instead of "New <noun>" ("Issue gift card"). */
      readonly label: string;
      readonly noun?: string | undefined;
    };

/**
 * The page's one "New <noun>" action: primary, a plus icon, and the `n`
 * shortcut (announced through `aria-keyshortcuts`; never while typing, behind
 * a dialog, disabled, or loading; listed in the `?` sheet under its own
 * wording). `onClick` opens a create sheet, `to` goes
 * to a create page. `label` replaces the "New <noun>" wording; `loading`
 * shows a spinner while a create call runs. Turn `shortcut` off for every
 * other create button on the same page.
 */
export function NewButton({
  noun,
  label,
  shortcut = true,
  disabled = false,
  loading = false,
  className,
  ...target
}: NewTarget &
  NewText & {
    readonly shortcut?: boolean | undefined;
    readonly disabled?: boolean | undefined;
    readonly loading?: boolean | undefined;
    readonly className?: string | undefined;
  }) {
  const navigate = useNavigate();
  const text = label ?? `New ${noun ?? ''}`;
  const inert = disabled || loading;
  const keys = shortcut && !inert ? 'n' : undefined;
  usePageKeys(
    {
      n: {
        run: () => {
          if (target.to !== undefined) void navigate(target.to);
          else target.onClick();
        },
        label: text,
      },
    },
    keys !== undefined,
  );
  const icon = <PlusIcon aria-hidden="true" className="size-3.5" />;
  if (target.to !== undefined && !inert) {
    return (
      <ButtonLink
        to={target.to}
        variant="primary"
        icon={icon}
        aria-keyshortcuts={keys}
        className={className}
      >
        {text}
      </ButtonLink>
    );
  }
  return (
    <Btn
      variant="primary"
      icon={icon}
      disabled={disabled}
      loading={loading}
      aria-keyshortcuts={keys}
      onClick={target.onClick}
      className={className}
    >
      {text}
    </Btn>
  );
}
