import { Background, BackgroundVariant } from '@xyflow/react';

export const WORKFLOW_CANVAS_DOT_GRID = {
  variant: BackgroundVariant.Dots,
  gap: 20,
  size: 1,
} as const;

/** Shared React Flow dot grid background for ERP workflow and org-chart surfaces. */
export function CanvasDotBackground() {
  return <Background {...WORKFLOW_CANVAS_DOT_GRID} />;
}
