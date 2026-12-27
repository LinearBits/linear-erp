import { Notice } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { JsonBlock } from '../components/JsonBlock';
import type { LockedTable } from './useTableDraft';

/**
 * A stored table neither the grid nor the tree has a way to show: the document
 * as it is stored, and why. Nothing here edits it.
 */
export function StoredTableView({ locked }: { readonly locked: LockedTable }) {
  return (
    <ErpStack tight>
      <Notice
        badge="Read only"
        badgeTone="warning"
        title="This table cannot be changed here"
        description={`It works as it is stored, but this page has no way to show it: ${locked.reason}.`}
      />
      <JsonBlock label="Stored document" value={locked.content} />
    </ErpStack>
  );
}
