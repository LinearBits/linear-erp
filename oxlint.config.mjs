import { createOxlintConfig } from '../linear-bits/packages/oxlint-config/shared.mjs';

export default createOxlintConfig({
  extraIgnores: ['backend/**', 'ml/**', 'addons/*/preview/**'],
});
