import { useEffect, useRef, useState } from 'react';
import { CopyIcon, PencilIcon, Trash2Icon } from 'lucide-react';
import { formatDateTime } from '@erp/kit/format';
import { countLabel as plural } from '@/lib/utils/plural';
import type { ProjectSummary } from '../../lib/types';
import { relativeTime } from '../../lib/relativeTime';
import { IconButton } from './controls';
import type { JSX } from 'react';

interface ProjectRowProps {
  project: ProjectSummary;
  now: number;
  isCurrent: boolean;
  isFresh: boolean;
  renaming: boolean;
  onOpen(): void;
  onRenameStart(): void;
  onRenameCancel(): void;
  onRename(name: string): void;
  onDuplicate(): void;
  onDelete(): void;
}

/** One saved project in the Project panel's list: open, rename, duplicate or delete it. */
export function ProjectRow({
  project,
  now,
  isCurrent,
  isFresh,
  renaming,
  onOpen,
  onRenameStart,
  onRenameCancel,
  onRename,
  onDuplicate,
  onDelete,
}: ProjectRowProps): JSX.Element {
  const initial = (project.name.trim()[0] ?? 'P').toUpperCase();
  const edited = relativeTime(project.updatedAt, now);
  const editedFull = formatDateTime(project.updatedAt) || undefined;
  const classes = ['project-row'];
  if (isCurrent) classes.push('is-current');
  if (isFresh) classes.push('is-fresh');

  const body = (
    <>
      <span className="project-row__avatar" aria-hidden="true">
        {initial}
      </span>
      <span className="project-row__text">
        <span className="project-row__title">
          <span className="project-row__name" title={project.name}>
            {project.name}
          </span>
          {isCurrent && <span className="project-row__badge">Current</span>}
        </span>
        <span className="project-row__meta">
          {edited && (
            <>
              <time dateTime={project.updatedAt} title={editedFull}>
                {edited}
              </time>
              {' · '}
            </>
          )}
          {plural(project.labelCount, 'design')} · {plural(project.productCount, 'product')}
        </span>
      </span>
    </>
  );

  return (
    <li className={classes.join(' ')} aria-current={isCurrent || undefined}>
      {renaming ? (
        <div className="project-row__main">
          <span className="project-row__avatar" aria-hidden="true">
            {initial}
          </span>
          <RenameInput initial={project.name} onCommit={onRename} onCancel={onRenameCancel} />
        </div>
      ) : isCurrent ? (
        <div
          className="project-row__main"
          onDoubleClick={onRenameStart}
          title="Double-click to rename"
        >
          {body}
        </div>
      ) : (
        <button
          tabIndex={0}
          type="button"
          className="project-row__main"
          onClick={onOpen}
          title={`Open “${project.name}”`}
        >
          {body}
        </button>
      )}
      {!renaming && (
        <div className="project-row__actions">
          <IconButton title="Rename project" onClick={onRenameStart}>
            <PencilIcon size={14} />
          </IconButton>
          <IconButton title="Duplicate project" onClick={onDuplicate}>
            <CopyIcon size={14} />
          </IconButton>
          <IconButton title="Delete project" danger onClick={onDelete}>
            <Trash2Icon size={14} />
          </IconButton>
        </div>
      )}
    </li>
  );
}

function RenameInput({
  initial,
  onCommit,
  onCancel,
}: {
  initial: string;
  onCommit(name: string): void;
  onCancel(): void;
}): JSX.Element {
  const [value, setValue] = useState(initial);
  const inputRef = useRef<HTMLInputElement>(null);
  const settled = useRef(false);

  useEffect(() => {
    inputRef.current?.focus();
    inputRef.current?.select();
  }, []);

  const finish = (commit: boolean) => {
    if (settled.current) return;
    settled.current = true;
    if (commit && value.trim() && value.trim() !== initial) onCommit(value);
    else onCancel();
  };

  return (
    <input
      ref={inputRef}
      className="project-row__rename"
      value={value}
      maxLength={120}
      aria-label="Project name"
      onChange={(event) => setValue(event.target.value)}
      onBlur={() => finish(true)}
      onKeyDown={(event) => {
        if (event.key === 'Enter') {
          event.preventDefault();
          finish(true);
        } else if (event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          finish(false);
        }
      }}
    />
  );
}
