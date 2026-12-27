import { useState } from 'react';
import { Accordion, AccordionItem, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ConfirmDialog } from '@erp/components/Sheet';
import type { LogicTemplate } from '../lib/logicCatalog';

/** Ready-made versions of a rule. Taking one replaces what is written; publishing it is another step. */
export function LogicExamples({
  templates,
  busy,
  another,
  replaces,
  onInstall,
}: {
  readonly templates: readonly LogicTemplate[];
  readonly busy: boolean;
  /** The page shows an example already: the one the rule comes with. */
  readonly another: boolean;
  /** There is something written that the example takes the place of. */
  readonly replaces: boolean;
  readonly onInstall: (template: LogicTemplate) => Promise<boolean>;
}) {
  const [chosen, setChosen] = useState<LogicTemplate | null>(null);
  const ready = templates.filter((template) => template.installable);
  if (ready.length === 0) return null;
  return (
    <>
      <Accordion>
        <AccordionItem title={another ? 'Start from another example' : 'Start from an example'}>
          <ul aria-label="Examples" className="m-0 grid list-none gap-2 p-0">
            {ready.map((template) => (
              <li key={template.id} className="flex items-center justify-between gap-3">
                <span className="min-w-0">
                  <span className={cn(chromeText.sm, 'block font-medium text-ink')}>
                    {template.name}
                  </span>
                  {template.description && (
                    <span className={cn(chromeText.xs, 'block text-ink3')}>
                      {template.description}
                    </span>
                  )}
                </span>
                <Btn
                  size="xs"
                  variant="ghost"
                  disabled={busy}
                  aria-label={`Use ${template.name}`}
                  onClick={() => setChosen(template)}
                >
                  Use it
                </Btn>
              </li>
            ))}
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
    </>
  );
}
