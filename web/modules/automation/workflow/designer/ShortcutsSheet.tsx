import { chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { isApplePlatform, modKeyLabel } from '../components/keys';

interface Shortcut {
  readonly keys: readonly string[];
  readonly does: string;
  readonly editOnly?: boolean | undefined;
}

function groups(): readonly { readonly title: string; readonly rows: readonly Shortcut[] }[] {
  const mod = modKeyLabel();
  return [
    {
      title: 'Keyboard',
      rows: [
        { keys: [mod, 'S'], does: 'Save the workflow', editOnly: true },
        { keys: [mod, 'Z'], does: 'Undo', editOnly: true },
        { keys: ['Shift', mod, 'Z'], does: 'Redo', editOnly: true },
        { keys: ['Delete'], does: 'Remove the selected step or connection', editOnly: true },
        { keys: ['Backspace'], does: 'Remove the selected step or connection', editOnly: true },
        { keys: ['Esc'], does: 'Clear the selection' },
        { keys: ['F'], does: 'Fit the workflow in view' },
        { keys: ['?'], does: 'Show these shortcuts' },
      ],
    },
    {
      title: 'Pointer',
      rows: [
        { keys: ['Drag'], does: 'Move a step', editOnly: true },
        { keys: ['Drag an exit'], does: 'Connect it to the next step', editOnly: true },
        { keys: ['Drag the canvas'], does: 'Pan around' },
        { keys: ['Scroll', 'pinch'], does: 'Zoom in and out' },
        { keys: ['Shift', 'drag'], does: 'Select an area' },
        { keys: [isApplePlatform() ? '⌘' : 'Ctrl', 'click'], does: 'Add to the selection' },
      ],
    },
  ];
}

/** The designer's shortcuts, opened with `?` or the keyboard button. */
export function ShortcutsSheet({
  open,
  editable,
  onClose,
}: {
  readonly open: boolean;
  readonly editable: boolean;
  readonly onClose: () => void;
}) {
  return (
    <Sheet open={open} onClose={onClose} title="Keyboard shortcuts">
      <ErpStack>
        {groups().map((group) => (
          <ErpStack as="section" tight key={group.title} aria-label={group.title}>
            <h3 className={cn(chromeText.xs, 'font-medium tracking-wide text-ink3 uppercase')}>
              {group.title}
            </h3>
            <dl className="flex flex-col gap-1.5">
              {group.rows
                .filter((row) => editable || !row.editOnly)
                .map((row) => (
                  <div
                    key={`${row.keys.join('+')}:${row.does}`}
                    className="flex items-center gap-3"
                  >
                    <dt className="flex shrink-0 items-center gap-1">
                      {row.keys.map((key, index) => (
                        <span key={key} className="flex items-center gap-1">
                          {index > 0 && (
                            <span aria-hidden="true" className={cn(chromeText.xs, 'text-ink3')}>
                              +
                            </span>
                          )}
                          <kbd
                            className={cn(
                              chromeText.xs,
                              RADIUS_CTRL,
                              'border border-edge bg-panel2 px-1.5 py-0.5 font-mono text-ink',
                            )}
                          >
                            {key}
                          </kbd>
                        </span>
                      ))}
                    </dt>
                    <dd className={cn(chromeText.sm, 'min-w-0 text-ink2')}>{row.does}</dd>
                  </div>
                ))}
            </dl>
          </ErpStack>
        ))}
      </ErpStack>
    </Sheet>
  );
}
