/** Template screens that open on a click or on an empty list, so the forms and lists do not wait for them. */
import { lazy } from 'react';

export const EntityStarterGrid = lazy(() =>
  import('./EntityStarterGrid').then((module) => ({ default: module.EntityStarterGrid })),
);
export const RecordTemplateGallery = lazy(() =>
  import('./RecordTemplateGallery').then((module) => ({ default: module.RecordTemplateGallery })),
);
export const RecordTemplateSave = lazy(() =>
  import('./RecordTemplateSave').then((module) => ({ default: module.RecordTemplateSave })),
);
