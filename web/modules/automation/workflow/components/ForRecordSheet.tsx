import { useEffect, useRef, useState } from 'react';
import { PlayIcon } from 'lucide-react';
import { Btn, Field, Hint } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { entityNoun, humanize } from '@erp/kit/entity';
import { aRecord } from '../lib/recordFields';

/** Asks which record a run is for before it starts. */
export function ForRecordSheet({
  open,
  title,
  explains,
  entity,
  unlisted = false,
  startLabel,
  busy,
  onStart,
  onWithout,
  onClose,
}: {
  readonly open: boolean;
  readonly title: string;
  readonly explains: string;
  readonly entity: string;
  /** None can be chosen: the start is always without one. */
  readonly unlisted?: boolean | undefined;
  readonly startLabel: string;
  readonly busy: boolean;
  readonly onStart: (recordId: string) => void;
  /** Starts it with no record; absent when it makes no sense without one. */
  readonly onWithout?: (() => void) | undefined;
  readonly onClose: () => void;
}) {
  const [recordId, setRecordId] = useState('');
  const search = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (open) search.current?.focus();
  }, [open]);
  const noun = entityNoun(entity);
  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={title}
      busy={busy}
      footer={
        <>
          <SheetCancel />
          {onWithout && !unlisted && (
            <Btn variant="ghost" disabled={busy} onClick={onWithout}>
              Without {aRecord(entity)}
            </Btn>
          )}
          <Btn
            variant="primary"
            loading={busy}
            disabled={!recordId && !unlisted}
            icon={<PlayIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => (unlisted ? onWithout?.() : onStart(recordId))}
          >
            {startLabel}
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <Hint>{explains}</Hint>
        {!unlisted && (
          <Field label={humanize(noun)} required>
            <RefPicker
              entity={entity}
              name="run-for"
              inputRef={search}
              label={humanize(noun)}
              value={recordId}
              required
              allowCreate={false}
              onChange={setRecordId}
            />
          </Field>
        )}
      </div>
    </Sheet>
  );
}
