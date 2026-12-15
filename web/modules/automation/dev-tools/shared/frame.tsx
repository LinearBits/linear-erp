import type { ComponentType, ReactNode } from 'react';

export interface ToolFrameProps {
  /** The tool's own controls (selects, toggles, copy buttons). */
  readonly actions: ReactNode;
  readonly children: ReactNode;
}

/** Where a tool draws its controls and body; the ERP page passes its header. */
export type ToolFrame = ComponentType<ToolFrameProps>;

/** A frame without the ERP shell (tests, previews): controls above the body. */
export function BareFrame({ actions, children }: ToolFrameProps) {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div
        role="toolbar"
        aria-label="Tool controls"
        className="flex flex-wrap items-center gap-1.5 p-2"
      >
        {actions}
      </div>
      {children}
    </div>
  );
}
