import { copyFileSync } from 'node:fs';

export function copyPreviewNotices(output) {
  for (const name of ['LICENSE', 'NOTICE']) {
    copyFileSync(new URL(`../${name}`, output), new URL(`${name}.txt`, output));
  }
}

export function previewLinks(root = '') {
  return `<a href="${root}LICENSE.txt">AGPL-3.0-or-later</a> <a href="${root}NOTICE.txt">Attribution</a>`;
}
