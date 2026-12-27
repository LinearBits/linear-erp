import { useState, type ReactNode } from 'react';
import type {
  TemplateDefinition,
  TemplateValues,
  TemplateVariable,
} from '@linearbits/shared/templates';
import {
  TemplateEditorDialog,
  type TemplateGalleryCategory,
  type TemplateTextPart,
  type TextTemplatePayload,
} from '@linearbits/shared/templates/ui';
import { useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import { useToast } from '@linearbits/sdk/ui';

export type TextTemplate = TemplateDefinition<TextTemplatePayload>;

export interface TextTemplatesOptions {
  /** The library's name, such as `support-reply`. Never change one: saved templates live under it. */
  readonly surface: string;
  /** A stable list, declared outside the component. */
  readonly builtIn: readonly TextTemplate[];
  readonly parts: readonly TemplateTextPart[];
  readonly categories?: readonly TemplateGalleryCategory[] | undefined;
  /** What the open record knows; those words are offered as variables when text is saved. */
  readonly known?: TemplateValues | undefined;
  readonly variables?: readonly TemplateVariable[] | undefined;
}

type Seed = Partial<Omit<TextTemplate, 'id'>> & { readonly basedOn?: string | undefined };
type Draft = (Seed & { readonly id?: string }) | null;

/**
 * One surface's text templates: the built-in ones, the person's own, and the
 * dialog that writes them. Render `editor` once; spread `gallery` on the gallery.
 */
export function useTextTemplates({
  surface,
  builtIn,
  parts,
  categories,
  known,
  variables,
}: TextTemplatesOptions) {
  const toast = useToast();
  const view = useTemplateLibrary<TextTemplatePayload>('erp', surface, builtIn);
  const actions = useTemplateGalleryActions(view);
  const [draft, setDraft] = useState<Draft>(null);

  const editor: ReactNode = (
    <TemplateEditorDialog
      open={draft !== null}
      onClose={() => setDraft(null)}
      parts={parts}
      initial={draft ?? undefined}
      known={known}
      suggestedVariables={variables}
      categories={categories}
      heading={draft?.id ? 'Edit template' : draft?.payload ? 'Save as template' : 'New template'}
      onSave={(result) => {
        const saved = view.library.save({
          title: result.title,
          description: result.description,
          category: result.category,
          payload: result.payload,
          variables: result.variables,
          ...(draft?.id ? { id: draft.id } : {}),
          ...(draft?.basedOn ? { basedOn: draft.basedOn } : {}),
        });
        toast.push(
          draft?.id ? `Changed “${saved.title}”` : `Saved “${saved.title}” to your templates`,
          'success',
        );
      }}
    />
  );

  return {
    view,
    editor,
    gallery: {
      ...actions,
      categories,
      onCreate: () => setDraft({}),
      onEdit: (template: TextTemplate) => setDraft(template),
    },
    /** Opens the dialog on finished text, to keep it as a template. */
    saveAs: (payload: TextTemplatePayload, seed?: Seed) => setDraft({ ...seed, payload }),
    /** Counts one use. Only answers a variable asks to keep are remembered. */
    markUsed: (template: TextTemplate, values: Readonly<Record<string, string>>) => {
      const kept = Object.fromEntries(
        (template.variables ?? [])
          .filter((variable) => variable.remember)
          .map((variable) => [variable.key, values[variable.key] ?? '']),
      );
      view.library.markUsed(template.id, kept);
    },
  };
}

export type TextTemplates = ReturnType<typeof useTextTemplates>;
