/**
 * Letters, digits and the marks that build them are kept in any script, so an
 * Arabic name stays readable; everything else \u2014 punctuation, whitespace, path
 * separators, bidi controls \u2014 becomes a hyphen, which is what keeps the result
 * usable as a filename and as a ZIP entry name on Windows and macOS. The cap
 * counts code points so an astral letter is never cut into a lone surrogate.
 */
export function slugify(input: string, fallback = 'label'): string {
  const cleaned = input
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/[^\p{L}\p{N}\p{M}]+/gu, '-')
    .replace(/^-|-$/g, '')
    .toLowerCase()
    .normalize('NFC');
  const slug = [...cleaned].slice(0, 56).join('').replace(/-$/, '');
  return slug === '' ? fallback : slug;
}

function clickAnchor(href: string, filename: string): HTMLAnchorElement {
  const anchor = document.createElement('a');
  anchor.href = href;
  anchor.download = filename;
  anchor.rel = 'noopener';
  anchor.style.display = 'none';
  document.body.appendChild(anchor);
  try {
    anchor.click();
  } finally {
    anchor.remove();
  }
  return anchor;
}

export function downloadBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  try {
    clickAnchor(url, filename);
  } finally {
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
}

export function downloadText(
  text: string,
  filename: string,
  mediaType = 'text/plain;charset=utf-8',
): void {
  downloadBlob(new Blob([text], { type: mediaType }), filename);
}

export function openPrintWindow(): Window | null {
  const printWindow = window.open('', '_blank');
  if (!printWindow) return null;

  try {
    printWindow.opener = null;
    printWindow.document.title = 'Preparing print preview';
    printWindow.document.body.replaceChildren();
    const status = printWindow.document.createElement('p');
    status.textContent = 'Preparing print preview…';
    status.style.cssText = 'font: 16px system-ui, sans-serif; color: #344054; padding: 32px;';
    printWindow.document.body.appendChild(status);
    return printWindow;
  } catch {
    printWindow.close();
    return null;
  }
}

export function printPdfBlob(printWindow: Window, blob: Blob): Promise<void> {
  const url = URL.createObjectURL(blob);

  return new Promise((resolve, reject) => {
    let settled = false;
    let urlActive = true;
    let loadTimer: ReturnType<typeof setTimeout> | undefined;
    let revokeTimer: ReturnType<typeof setTimeout> | undefined;

    const revokeUrl = () => {
      if (!urlActive) return;
      urlActive = false;
      URL.revokeObjectURL(url);
    };
    const fail = (cause: unknown) => {
      if (settled) return;
      settled = true;
      if (loadTimer) clearTimeout(loadTimer);
      if (revokeTimer) clearTimeout(revokeTimer);
      revokeUrl();
      reject(
        cause instanceof Error ? cause : new Error('The PDF print preview could not be opened.'),
      );
    };

    try {
      if (printWindow.closed)
        throw new Error('The print window was closed before the PDF was ready.');

      const body = printWindow.document.body;
      body.replaceChildren();
      body.style.cssText = 'margin: 0; width: 100vw; height: 100vh;';
      printWindow.document.title = 'Print PDF';

      const frame = printWindow.document.createElement('iframe');
      frame.title = 'PDF print preview';
      frame.style.cssText = 'display: block; width: 100%; height: 100%; border: 0;';

      frame.addEventListener(
        'load',
        () => {
          if (settled) return;
          if (loadTimer) clearTimeout(loadTimer);

          try {
            const frameWindow = frame.contentWindow;
            if (!frameWindow) throw new Error('The PDF print preview did not load.');

            const finish = () => {
              if (revokeTimer) clearTimeout(revokeTimer);
              revokeUrl();
              if (!printWindow.closed) printWindow.close();
            };
            frameWindow.addEventListener('afterprint', finish, { once: true });
            printWindow.addEventListener('beforeunload', revokeUrl, {
              once: true,
            });
            frameWindow.focus();
            frameWindow.print();
            settled = true;
            revokeTimer = setTimeout(revokeUrl, 5 * 60 * 1000);
            resolve();
          } catch (cause) {
            fail(cause);
          }
        },
        { once: true },
      );
      frame.addEventListener(
        'error',
        () => fail(new Error('The PDF print preview did not load.')),
        { once: true },
      );
      frame.src = url;
      loadTimer = setTimeout(() => fail(new Error('The PDF print preview timed out.')), 30_000);
      body.appendChild(frame);
    } catch (cause) {
      fail(cause);
    }
  });
}

export function timestampSuffix(date = new Date()): string {
  const pad = (n: number): string => String(n).padStart(2, '0');
  const yyyy = date.getFullYear();
  const mm = pad(date.getMonth() + 1);
  const dd = pad(date.getDate());
  const hh = pad(date.getHours());
  const mi = pad(date.getMinutes());
  return `${yyyy}${mm}${dd}-${hh}${mi}`;
}
