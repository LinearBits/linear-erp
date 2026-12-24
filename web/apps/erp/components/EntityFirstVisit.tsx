import type { LucideIcon } from 'lucide-react';
import { EmptyStatePresentational } from '@linearbits/sdk/ui';
import { nounInSentence, type ErpEntitySurface } from '@erp/kit/entity';
import { EntityStarterEmptyBanner } from './EntityStarterGallery';
import { NewButton } from './NewButton';

/** A list with no records at all: the first step, instead of an empty table. It takes over the toolbar's New. */
export function EntityFirstVisit({
  surface,
  icon,
  onCreate,
  onReload,
}: {
  readonly surface: ErpEntitySurface;
  readonly icon: LucideIcon;
  /** Absent when the viewer may not create here. */
  readonly onCreate?: (() => void) | undefined;
  readonly onReload: () => void;
}) {
  const noun = nounInSentence(surface.noun);
  return (
    <>
      <EmptyStatePresentational
        icon={icon}
        title={onCreate ? `Create your first ${noun}` : `No ${surface.title.toLowerCase()} yet`}
        description={
          onCreate
            ? `Your ${surface.title.toLowerCase()} show here once added.`
            : 'They show here once added.'
        }
      >
        {onCreate && <NewButton noun={noun} onClick={onCreate} />}
      </EmptyStatePresentational>
      {onCreate && (
        <EntityStarterEmptyBanner surface={surface} existingRows={[]} onReload={onReload} />
      )}
    </>
  );
}
