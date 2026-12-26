import { useEffect, useRef, useState } from 'react';
import type { CurrencyCode, LabelNodeShape, Product } from '../../lib/types';
import { findCustomTemplateByName, saveCustomTemplate } from '../../templates/customTemplates';
import type { NoteTone } from './Note';

type Feedback = { tone: NoteTone; text: string };

export function useSaveTemplateForm({
  activeNode,
  products,
  currency,
}: {
  activeNode: LabelNodeShape | null;
  products: Record<string, Product>;
  currency: CurrencyCode;
}) {
  const [templateNameDraft, setTemplateNameDraft] = useState('');
  const [templateFormOpen, setTemplateFormOpen] = useState(false);
  const [templateFeedback, setTemplateFeedback] = useState<Feedback | null>(null);
  const [templateTwin, setTemplateTwin] = useState<{
    id: string;
    name: string;
  } | null>(null);
  // Set as the form closes, so the button that comes back in its place takes
  // focus as it mounts; cleared once it has.
  const [focusSaveTemplate, setFocusSaveTemplate] = useState(false);
  const templateNameInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (focusSaveTemplate) setFocusSaveTemplate(false);
  }, [focusSaveTemplate]);

  const openTemplateForm = () => {
    if (!activeNode) return;
    setTemplateNameDraft(activeNode.data.name);
    setTemplateFeedback(null);
    setTemplateTwin(null);
    setTemplateFormOpen(true);
  };

  /** Closes the form and hands focus back to the button that opened it. */
  const closeTemplateForm = () => {
    setTemplateFormOpen(false);
    setTemplateTwin(null);
    setFocusSaveTemplate(true);
  };

  /** Dismisses the "already exists" note, keeping focus in the form. */
  const dismissTemplateTwin = () => {
    templateNameInput.current?.focus();
    setTemplateTwin(null);
  };

  /**
   * Saves under the drafted name. A name already in My templates asks first;
   * `replaceId` is the answer: the template to replace, or null to keep both.
   */
  const saveAsTemplate = (replaceId?: string | null) => {
    if (!activeNode) return;
    const name = templateNameDraft.trim();
    if (name === '') return;
    if (replaceId === undefined) {
      const twin = findCustomTemplateByName(name);
      if (twin) {
        setTemplateFeedback(null);
        setTemplateTwin({ id: twin.id, name: twin.name });
        return;
      }
    }
    setTemplateTwin(null);
    try {
      const product = activeNode.data.productId ? products[activeNode.data.productId] : undefined;
      const saved = saveCustomTemplate(
        name,
        activeNode.data,
        undefined,
        product ? { product, currency } : null,
        replaceId ?? null,
      );
      const warning = saved.warnings?.[0];
      const done = replaceId
        ? `Replaced “${saved.name}” in My templates.`
        : `Saved “${saved.name}” to My templates.`;
      setTemplateFeedback({
        tone: warning ? 'warning' : 'success',
        text: warning ? `${done} ${warning}` : done,
      });
      closeTemplateForm();
    } catch (saveError) {
      // The form stays open to try again; the note that asked may be gone.
      templateNameInput.current?.focus();
      setTemplateFeedback({
        tone: 'error',
        text: saveError instanceof Error ? saveError.message : 'Could not save that template.',
      });
    }
  };

  return {
    templateNameDraft,
    setTemplateNameDraft,
    templateFormOpen,
    templateFeedback,
    setTemplateFeedback,
    templateTwin,
    setTemplateTwin,
    focusSaveTemplate,
    templateNameInput,
    templateNameEmpty: templateNameDraft.trim() === '',
    openTemplateForm,
    closeTemplateForm,
    dismissTemplateTwin,
    saveAsTemplate,
  };
}
