import { afterEach, expect, it, vi } from 'vitest';
import { privacyCopyLink } from './privacy';
import { workspaceCopyLink } from './workspaceCopy';

const call = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));
vi.mock('@linearbits/shared/api/request', async (original) => ({
  ...(await original<Record<string, unknown>>()),
  apiUrl: (path: string) => `https://api.example.test${path}`,
}));

afterEach(() => call.mockReset());

it('opens a copy where the API is, not on the web app’s own address', async () => {
  call.mockResolvedValueOnce({ url: '/api/v1/public/system/workspace-exports/1?sig=x' });
  expect(await workspaceCopyLink('1')).toBe(
    'https://api.example.test/api/v1/public/system/workspace-exports/1?sig=x',
  );
  call.mockResolvedValueOnce({ url: '/api/v1/public/system/privacy-copies/t/c/1?sig=x' });
  expect(await privacyCopyLink('1')).toBe(
    'https://api.example.test/api/v1/public/system/privacy-copies/t/c/1?sig=x',
  );
});

it('says so when the server gave no link', async () => {
  call.mockResolvedValue(null);
  await expect(workspaceCopyLink('1')).rejects.toThrow('no download link');
  await expect(privacyCopyLink('1')).rejects.toThrow('no download link');
});
