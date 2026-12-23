import {
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type RefObject,
} from 'react';
import { MoreHorizontalIcon } from 'lucide-react';
import { tooltipProps } from '../components/app/useTooltip';

interface MenuItem {
  id: string;
  label: string;
  icon: ReactNode;
  hint?: string | undefined;
  danger?: boolean | undefined;
  onSelect(): void;
}

/** A project card's “More actions” button and the menu it opens. */
export function CardMenu({
  label,
  items,
  triggerRef,
}: {
  label: string;
  items: MenuItem[];
  triggerRef: RefObject<HTMLButtonElement | null>;
}) {
  const [open, setOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();

  const focusItem = (index: number) => {
    const buttons = menuRef.current?.querySelectorAll<HTMLButtonElement>('[role=menuitem]');
    if (!buttons || buttons.length === 0) return;
    const next = (index + buttons.length) % buttons.length;
    buttons[next]?.focus();
  };

  useEffect(() => {
    if (!open) return;
    focusItem(0);
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Node | null;
      if (target && !menuRef.current?.contains(target) && !triggerRef.current?.contains(target)) {
        setOpen(false);
      }
    };
    document.addEventListener('pointerdown', onPointer);
    return () => document.removeEventListener('pointerdown', onPointer);
  }, [open, triggerRef]);

  const close = (restoreFocus: boolean) => {
    setOpen(false);
    if (restoreFocus) triggerRef.current?.focus();
  };

  const onMenuKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const buttons = Array.from(
      menuRef.current?.querySelectorAll<HTMLButtonElement>('[role=menuitem]') ?? [],
    );
    const index = buttons.findIndex((button) => button === document.activeElement);
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      focusItem(index + 1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      focusItem(index - 1);
    } else if (event.key === 'Home') {
      event.preventDefault();
      focusItem(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      focusItem(buttons.length - 1);
    } else if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      close(true);
    } else if (event.key === 'Tab') {
      setOpen(false);
    }
  };

  return (
    <div className="dash-menu">
      <button
        ref={triggerRef}
        type="button"
        className="dash-icon-button dash-menu__trigger"
        aria-label={label}
        tabIndex={0}
        {...tooltipProps('More actions')}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((value) => !value)}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown' && !open) {
            event.preventDefault();
            setOpen(true);
          }
        }}
      >
        <MoreHorizontalIcon size={16} strokeWidth={2} aria-hidden="true" />
      </button>
      {open ? (
        <div
          ref={menuRef}
          id={menuId}
          className="dash-menu__popover"
          role="menu"
          aria-label={label}
          onKeyDown={onMenuKeyDown}
        >
          {items.map((item) => (
            <button
              key={item.id}
              type="button"
              role="menuitem"
              tabIndex={-1}
              className={
                item.danger ? 'dash-menu__item dash-menu__item--danger' : 'dash-menu__item'
              }
              onClick={() => {
                close(false);
                item.onSelect();
              }}
            >
              <span className="dash-menu__icon" aria-hidden="true">
                {item.icon}
              </span>
              <span className="dash-menu__label">{item.label}</span>
              {item.hint ? <kbd className="dash-menu__hint">{item.hint}</kbd> : null}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
