import { useState, type FormEvent } from 'react';
import { PencilIcon, Trash2Icon } from 'lucide-react';
import {
  Accordion,
  AccordionItem,
  Btn,
  chromeText,
  cn,
  DialogFooter,
  DialogHeader,
  SectionedDialog,
  TextInput,
} from '@linearbits/sdk/ui';
import { ConfirmDialog } from '@erp/components/Sheet';
import type { LogicTemplate } from '../lib/logicCatalog';

/** Ready-made versions of a rule. Taking one replaces what is written; publishing it is another step. */
export function LogicExamples({
  templates,
  busy,
  another,
  replaces,
  onInstall,
  onRename,
  onDelete,
}: {
  readonly templates: readonly LogicTemplate[];
  readonly busy: boolean;
  /** The page shows an example already: the one the rule comes with. */
  readonly another: boolean;
  /** There is something written that the example takes the place of. */
  readonly replaces: boolean;
  readonly onInstall: (template: LogicTemplate) => Promise<boolean>;
  readonly onRename?: ((template: LogicTemplate, name: string) => Promise<boolean>) | undefined;
  readonly onDelete?: ((template: LogicTemplate) => Promise<boolean>) | undefined;
}) {
  const [chosen, setChosen] = useState<LogicTemplate | null>(null);
  const [renaming, setRenaming] = useState<LogicTemplate | null>(null);
  const [draftName, setDraftName] = useState('');
  const [deleting, setDeleting] = useState<LogicTemplate | null>(null);
  const ready = templates.filter((template) => template.installable);
  if (ready.length === 0) return null;

  const submitRename = (event?: FormEvent) => {
    event?.preventDefault();
    if (!renaming || !onRename || !draftName.trim()) return;
    void onRename(renaming, draftName).then((done) => {
      if (done) setRenaming(null);
    });
  };

  return (
    <>
      <Accordion>
        <AccordionItem title={another ? 'Start from another example' : 'Start from an example'}>
          <ul aria-label="Examples" className="m-0 grid list-none gap-2 p-0">
            {ready.map((template) => {
              const own = template.id.startsWith('tenant:');
              return (
                <li key={template.id} className="flex items-center justify-between gap-3">
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                      {template.name}
                    </span>
                    {template.description && (
                      <span className={cn(chromeText.xs, 'block text-ink3')}>
                        {template.description}
                      </span>
                    )}
                  </span>
                  <span className="flex shrink-0 items-center gap-1">
                    {own && onRename && (
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={busy}
                        aria-label={`Rename ${template.name}`}
                        icon={<PencilIcon className="size-3" />}
                        onClick={() => {
                          setDraftName(template.name);
                          setRenaming(template);
                        }}
                      />
                    )}
                    {own && onDelete && (
                      <Btn
                        size="xs"
                        variant="ghost"
                        disabled={busy}
                        aria-label={`Delete ${template.name}`}
                        icon={<Trash2Icon className="size-3" />}
                        onClick={() => setDeleting(template)}
                      />
                    )}
                    <Btn
                      size="xs"
                      variant="ghost"
                      disabled={busy}
                      aria-label={`Use ${template.name}`}
                      onClick={() => setChosen(template)}
                    >
                      Use it
                    </Btn>
                  </span>
                </li>
              );
            })}
          </ul>
        </AccordionItem>
      </Accordion>
      <ConfirmDialog
        open={chosen !== null}
        title={`Use ${chosen?.name ?? 'this example'}?`}
        body={`${
          replaces
            ? 'It takes the place of what you wrote for this rule, saved or not. '
            : 'It is copied into the editor. '
        }Nothing decides differently until you publish it.`}
        confirmLabel="Use it"
        busyLabel="Copying it…"
        tone={replaces ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => chosen && void onInstall(chosen).then((done) => done && setChosen(null))}
        onClose={() => setChosen(null)}
      />
      <SectionedDialog
        open={renaming !== null}
        onClose={() => setRenaming(null)}
        size="small"
        labelledBy="rename-rule-template-title"
      >
        <DialogHeader
          id="rename-rule-template-title"
          title="Rename saved example"
          onClose={() => setRenaming(null)}
        />
        <form onSubmit={submitRename}>
          <div className="p-4">
            <label className="block">
              <span className={cn(chromeText.sm, 'mb-1 block font-medium text-ink')}>Name</span>
              <TextInput
                value={draftName}
                onChange={(event) => setDraftName(event.target.value)}
                autoFocus
                required
              />
            </label>
          </div>
          <DialogFooter>
            <Btn variant="ghost" onClick={() => setRenaming(null)}>
              Cancel
            </Btn>
            <Btn
              type="submit"
              variant="primary"
              disabled={busy || !draftName.trim()}
              loading={busy}
            >
              Save name
            </Btn>
          </DialogFooter>
        </form>
      </SectionedDialog>
      <ConfirmDialog
        open={deleting !== null}
        title={`Delete ${deleting?.name ?? 'this example'}?`}
        body="Removes this saved example from your company. Rules already using a copy are not changed."
        confirmLabel="Delete"
        busyLabel="Deleting…"
        tone="danger"
        busy={busy}
        onConfirm={() =>
          deleting && void onDelete?.(deleting).then((done) => done && setDeleting(null))
        }
        onClose={() => setDeleting(null)}
      />
    </>
  );
}
