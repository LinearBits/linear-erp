/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { ErpRegistryContext, useModuleTitle } from './registryContext';

const app = (id: string, title: string): PlatformModule =>
  ({ id, title, suite: 'operations', entities: [] }) as unknown as PlatformModule;

describe('useModuleTitle', () => {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ErpRegistryContext.Provider
      value={{
        modules: [app('hr', 'Employees'), app('edge-functions', 'Functions')],
        enabledModules: undefined,
        can: () => true,
      }}
    >
      {children}
    </ErpRegistryContext.Provider>
  );
  const titleOf = () => renderHook(() => useModuleTitle(), { wrapper }).result.current;

  it('names the app a part of the server belongs to', () => {
    expect(titleOf()('hr')).toBe('Employees');
    expect(titleOf()('edge_functions')).toBe('Functions');
  });

  it('says where a part without an app of its own is found', () => {
    expect(titleOf()('auth')).toBe('People and access');
    expect(titleOf()('apikeys')).toBe('People and access');
    expect(titleOf()('attachments')).toBe('Files on records');
    expect(titleOf()('something_new')).toBe('Something new');
  });
});
