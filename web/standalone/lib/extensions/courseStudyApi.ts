import type { CourseStudyApi } from '@linearbits/sdk';

export const courseStudyApi: CourseStudyApi = Object.freeze({
  kits: Object.freeze([]),
  load: (kitId: string) =>
    Promise.reject(new Error(`Course study kit "${kitId}" is hosted on Linear Learn.`)),
  loadEncyclopediaDeck: async () => [],
  loadEncyclopediaEntries: async () => [],
  itemPath: (itemId: string) => `/learn/studio?item=${encodeURIComponent(itemId)}`,
});
