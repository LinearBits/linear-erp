import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import {
  readDocBookmarks,
  subscribeDocBookmarksCloudHydration,
  toggleDocBookmark,
  toKnowledgeDocumentPayload,
} from '../lib/knowledgeBridge';

/** Whether `id` is bookmarked, kept current across doc changes and cloud hydration. */
export function useDocBookmark(id: string): readonly [saved: boolean, toggle: () => void] {
  const [state, setState] = useState(() => ({ id, saved: readDocBookmarks().has(id) }));
  let current = state;
  if (state.id !== id) {
    current = { id, saved: readDocBookmarks().has(id) };
    setState(current);
  }
  useEffect(
    () =>
      subscribeDocBookmarksCloudHydration(() =>
        setState({ id, saved: readDocBookmarks().has(id) }),
      ),
    [id],
  );
  const toggle = useCallback(() => setState({ id, saved: toggleDocBookmark(id) }), [id]);
  return [current.saved, toggle] as const;
}

type KnowledgeDoc = Parameters<typeof toKnowledgeDocumentPayload>[0];

/** Saves a doc as a workspace Knowledge Base article and offers to open it. */
export function useKnowledgePublish(): {
  readonly publishing: boolean;
  readonly publish: (doc: KnowledgeDoc) => Promise<void>;
} {
  const [publishing, setPublishing] = useState(false);
  const inFlight = useRef(false);
  const toast = useToast();
  const navigate = useNavigate();
  const publish = async (doc: KnowledgeDoc) => {
    if (inFlight.current) return;
    inFlight.current = true;
    setPublishing(true);
    try {
      const created = await createEntity('Document', toKnowledgeDocumentPayload(doc));
      invalidateErpResources('entity:Document:');
      const targetPath =
        typeof created.id === 'string' && created.id
          ? `${erpModulePath('knowledge')}?article=${encodeURIComponent(created.id)}`
          : erpModulePath('knowledge');
      toast.push(`Saved "${doc.title}" to workspace Knowledge Base`, 'success', {
        label: 'Open in Knowledge',
        onClick: () => void navigate(targetPath),
      });
    } catch (err: unknown) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'Could not save doc to Knowledge Base.',
        'error',
      );
    } finally {
      inFlight.current = false;
      setPublishing(false);
    }
  };
  return { publishing, publish };
}
