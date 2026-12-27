import { useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { kindLabel, type TemplateRow } from '../lib/catalog';
import { errorText } from '../lib/requests';
import { starterRecord, type StarterDocumentTemplate } from '../lib/starterDocumentTemplates';

/**
 * Adds starters to the company's templates, one or many. A starter made for
 * its kind becomes the default only while the kind has none: a layout someone
 * chose keeps printing. `complete` is false when `rows` may leave some out, so
 * a missing default proves nothing.
 */
export function useInstallStarters({
  rows,
  complete,
  onInstalled,
}: {
  readonly rows: readonly TemplateRow[];
  readonly complete: boolean;
  readonly onInstalled: () => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState<ReadonlySet<string>>(new Set());
  const [error, setError] = useState<string | null>(null);

  const install = async (starters: readonly StarterDocumentTemplate[]) => {
    if (busy.size > 0 || starters.length === 0) return;
    setBusy(new Set(starters.map((starter) => starter.id)));
    setError(null);
    const kinds = new Set(
      rows.filter((row) => row.isDefault && row.isActive).map((row) => row.category),
    );
    const done: { readonly name: string; readonly nowDefault: string | null }[] = [];
    try {
      for (const starter of starters) {
        const isDefault =
          complete && starter.defaultForKind === true && !kinds.has(starter.category);
        await createEntity('Template', starterRecord(starter, isDefault));
        if (isDefault) kinds.add(starter.category);
        done.push({ name: starter.name, nowDefault: isDefault ? starter.category : null });
      }
      const [first] = done;
      toast.push(
        done.length > 1 || !first
          ? `${countOf(done.length, 'template')} added`
          : first.nowDefault
            ? `${first.name} added. It is now the default ${kindLabel(first.nowDefault).toLowerCase()}`
            : `${first.name} added`,
        'success',
      );
    } catch (err) {
      const failed = starters[done.length];
      setError(errorText(err, `Could not add ${failed?.name ?? 'the template'}.`));
    } finally {
      if (done.length > 0) {
        invalidateErpResources('entity:Template');
        // Not every `templates:` entry: the drawn previews stay as they are.
        invalidateErpResources('templates:catalog');
        invalidateErpResources('templates:designer');
        onInstalled();
      }
      setBusy(new Set());
    }
  };

  return { install, busy, error };
}
