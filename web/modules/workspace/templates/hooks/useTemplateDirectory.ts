import { useContext, useMemo } from 'react';
import { areBackendCodesEnabled, moduleBackendCodes, type PlatformModule } from '@linearbits/sdk';
import { useSavedTemplates } from '@/lib/templates';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpRegistryContext } from '@erp/components/registryContext';
import type { ErpEntitySurface, ErpFormPreset } from '@erp/kit/entity';
import { recordTemplateSurface } from '@erp/kit/templateLinks';
import { erpModulePath } from '@erp/erpPaths';

/** One kind of record that can start from a template. */
export interface TemplateKind {
  /** `<module>.<surface>`, as the address names it. */
  readonly key: string;
  readonly module: PlatformModule;
  readonly surface: ErpEntitySurface;
  /** Its empty form. */
  readonly createHref: string;
}

export interface ListedTemplate {
  readonly id: string;
  readonly title: string;
  readonly description?: string | undefined;
  readonly category?: string | undefined;
  readonly own: boolean;
}

export interface ListedKind extends TemplateKind {
  readonly templates: readonly ListedTemplate[];
}

type PresetLists = Readonly<Record<string, readonly ErpFormPreset[]>>;

function useTemplateKinds(): readonly TemplateKind[] {
  const { modules, enabledModules, can } = useContext(ErpRegistryContext);
  return useMemo(
    () =>
      modules.flatMap((module) =>
        areBackendCodesEnabled(moduleBackendCodes(module), enabledModules)
          ? (module.entities ?? []).flatMap((surface) =>
              surface.allowCreate === true &&
              (surface.presets?.length || surface.loadPresets) &&
              areBackendCodesEnabled(surface.backendModules, enabledModules) &&
              can(`${surface.resource}:create`)
                ? {
                    key: `${module.id}.${surface.id}`,
                    module,
                    surface,
                    createHref: `${erpModulePath(module.id, surface.id)}?new=1`,
                  }
                : [],
            )
          : [],
      ),
    [can, enabledModules, modules],
  );
}

/** A list that does not load leaves its kind with the few the form has at once. */
async function presetsOf({ surface }: TemplateKind): Promise<readonly ErpFormPreset[]> {
  const more = await surface.loadPresets?.().catch(() => []);
  return [...(surface.presets ?? []), ...(more ?? [])];
}

/** Every template the viewer could start a record from, by kind of record. */
export function useTemplateDirectory(): {
  readonly kinds: readonly ListedKind[];
  readonly loading: boolean;
  /** Look again, after the first template of a kind was saved here. */
  readonly refresh: () => Promise<void>;
} {
  const kinds = useTemplateKinds();
  const lists = useErpResource<PresetLists>(
    kinds.length ? `template-directory:${kinds.map((kind) => kind.key).join()}` : null,
    async () =>
      Object.fromEntries(
        await Promise.all(kinds.map(async (kind) => [kind.key, await presetsOf(kind)] as const)),
      ),
    { unscoped: true },
  );
  const { saved, refresh } = useSavedTemplates('erp');
  return useMemo(
    () => ({
      refresh,
      loading: !lists.data && kinds.length > 0,
      kinds: kinds.map((kind) => {
        const place = recordTemplateSurface(kind.surface);
        return {
          ...kind,
          templates: [
            ...(saved ?? [])
              .filter(({ library }) => library.surface === place)
              .map(({ template }) => ({
                id: template.id,
                title: template.title,
                description: template.description,
                own: true,
              })),
            ...(lists.data?.[kind.key] ?? []).map((preset) => ({
              id: preset.id,
              title: preset.label,
              description: preset.description,
              category: preset.category,
              own: false,
            })),
          ],
        };
      }),
    }),
    [kinds, lists.data, refresh, saved],
  );
}
