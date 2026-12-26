import { useEffect, useId, useRef, useState } from 'react';
import { CopyIcon, DownloadIcon, FolderOpenIcon, PencilIcon, Trash2Icon } from 'lucide-react';
import { formatDateTime } from '@erp/kit/format';
import type { ProjectDoc, ProjectSummary } from '../lib/types';
import { listProjects } from '../store/persistence';
import {
  cleanProjectName,
  deleteConfirmCopy,
  projectMetaLine,
  relativeTime,
} from './dashboardData';
import { ProjectThumbnail } from './ProjectThumbnail';
import { CardBoundary } from '../components/app/RegionBoundary';
import { CardMenu } from './CardMenu';

interface ProjectCardProps {
  summary: ProjectSummary;
  isCurrent: boolean;
  liveDoc: ProjectDoc | null;
  now: number;
  highlight: boolean;
  /** Receives the title button, which the list focuses after an action. */
  registerOpen?: ((element: HTMLButtonElement | null) => void) | undefined;
  onOpen(id: string): void;
  onDuplicate(id: string): void;
  onExport(id: string): void;
  onRename(id: string, name: string): void;
  onDelete(id: string): void;
}

export function ProjectCard({
  summary,
  isCurrent,
  liveDoc,
  now,
  highlight,
  registerOpen,
  onOpen,
  onDuplicate,
  onExport,
  onRename,
  onDelete,
}: ProjectCardProps) {
  const [renaming, setRenaming] = useState(false);
  const [draft, setDraft] = useState(summary.name);
  const [confirming, setConfirming] = useState(false);
  const openRef = useRef<HTMLButtonElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const renameRef = useRef<HTMLInputElement>(null);
  const titleId = useId();
  const confirmTitleId = useId();

  useEffect(() => {
    if (!renaming) return;
    renameRef.current?.focus();
    renameRef.current?.select();
  }, [renaming]);

  useEffect(() => {
    if (confirming) cancelRef.current?.focus();
  }, [confirming]);

  const startRename = () => {
    setDraft(summary.name);
    setRenaming(true);
  };

  /** Enter and Escape hand focus back to the title; a click elsewhere keeps it. */
  const finishRename = (commit: boolean, refocus: boolean) => {
    if (!renaming) return;
    setRenaming(false);
    if (commit) {
      const name = cleanProjectName(draft, summary.name);
      if (name !== summary.name) onRename(summary.id, name);
    }
    if (refocus) requestAnimationFrame(() => openRef.current?.focus());
  };

  const cancelDelete = () => {
    setConfirming(false);
    requestAnimationFrame(() => triggerRef.current?.focus());
  };

  // A download or a failed copy moves focus nowhere, and the closing menu
  // takes the focused item with it, so focus goes back to the menu button
  // first. A copy that works then moves it on to its own card.
  const fromMenuButton = (action: (id: string) => void) => () => {
    triggerRef.current?.focus();
    action(summary.id);
  };

  const relative = relativeTime(summary.updatedAt, now);

  return (
    <article
      className={[
        'dash-project',
        isCurrent ? 'is-current' : '',
        highlight ? 'is-new' : '',
        renaming ? 'is-renaming' : '',
      ]
        .filter(Boolean)
        .join(' ')}
      aria-labelledby={titleId}
    >
      <CardBoundary name="preview" resetKey={summary.updatedAt}>
        <ProjectThumbnail
          projectId={summary.id}
          stamp={summary.updatedAt}
          designCount={summary.labelCount}
          liveDoc={isCurrent ? liveDoc : undefined}
        />
      </CardBoundary>
      {isCurrent ? (
        <span className="dash-project__badge">
          <span className="dash-project__badge-dot" aria-hidden="true" />
          Current
        </span>
      ) : null}
      <div className="dash-project__body">
        <div className="dash-project__heading">
          {renaming ? (
            <input
              ref={renameRef}
              className="dash-project__rename"
              dir="auto"
              value={draft}
              maxLength={120}
              aria-label={`Rename ${summary.name}`}
              onChange={(event) => setDraft(event.target.value)}
              onBlur={() => finishRename(true, false)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  finishRename(true, true);
                } else if (event.key === 'Escape') {
                  event.preventDefault();
                  event.stopPropagation();
                  finishRename(false, true);
                }
              }}
            />
          ) : (
            <h3 className="dash-project__title" id={titleId} dir="auto">
              <button
                tabIndex={0}
                ref={(element) => {
                  openRef.current = element;
                  registerOpen?.(element);
                }}
                type="button"
                className="dash-project__open"
                title={`Open “${summary.name}” in the studio · F2 to rename`}
                onClick={() => onOpen(summary.id)}
                onKeyDown={(event) => {
                  if (event.key === 'F2') {
                    event.preventDefault();
                    startRename();
                  }
                }}
              >
                {summary.name}
              </button>
            </h3>
          )}
          <CardMenu
            label={`Actions for ${summary.name}`}
            triggerRef={triggerRef}
            items={[
              {
                id: 'open',
                label: 'Open in studio',
                icon: <FolderOpenIcon size={15} strokeWidth={1.9} />,
                onSelect: () => onOpen(summary.id),
              },
              {
                id: 'duplicate',
                label: 'Duplicate',
                icon: <CopyIcon size={15} strokeWidth={1.9} />,
                onSelect: fromMenuButton(onDuplicate),
              },
              {
                id: 'rename',
                label: 'Rename',
                icon: <PencilIcon size={15} strokeWidth={1.9} />,
                hint: 'F2',
                onSelect: startRename,
              },
              {
                id: 'export',
                label: 'Export project file',
                icon: <DownloadIcon size={15} strokeWidth={1.9} />,
                onSelect: fromMenuButton(onExport),
              },
              {
                id: 'delete',
                label: 'Delete…',
                icon: <Trash2Icon size={15} strokeWidth={1.9} />,
                danger: true,
                onSelect: () => setConfirming(true),
              },
            ]}
          />
        </div>
        <p className="dash-project__meta">
          {relative ? (
            <time dateTime={summary.updatedAt} title={formatDateTime(summary.updatedAt)}>
              Edited {relative}
            </time>
          ) : null}
          <span>{projectMetaLine(summary)}</span>
        </p>
      </div>
      {confirming ? (
        <div
          className="dash-project__confirm"
          role="alertdialog"
          aria-modal="false"
          aria-labelledby={confirmTitleId}
          onKeyDown={(event) => {
            if (event.key === 'Escape') {
              event.preventDefault();
              event.stopPropagation();
              cancelDelete();
            }
          }}
        >
          <span className="dash-project__confirm-icon" aria-hidden="true">
            <Trash2Icon size={18} strokeWidth={1.9} />
          </span>
          <p className="dash-project__confirm-title" id={confirmTitleId}>
            Delete “<bdi>{summary.name}</bdi>”?
          </p>
          <p className="dash-project__confirm-copy">
            {deleteConfirmCopy(
              summary,
              isCurrent,
              isCurrent && listProjects().some((entry) => entry.id !== summary.id),
            )}
          </p>
          <div className="dash-project__confirm-actions">
            <button
              tabIndex={0}
              ref={cancelRef}
              type="button"
              className="button button--small"
              onClick={cancelDelete}
            >
              Cancel
            </button>
            <button
              tabIndex={0}
              type="button"
              className="button button--small button--primary button--danger"
              onClick={() => {
                setConfirming(false);
                onDelete(summary.id);
              }}
            >
              Delete
            </button>
          </div>
        </div>
      ) : null}
    </article>
  );
}
