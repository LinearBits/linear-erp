/**
 * Printing a document without the ERP around it: the page is written into a
 * hidden frame and printed from there, so the rail, header, and sheets never
 * reach the paper. The frame loads none of the app's CSS; what prints carries
 * its own styles.
 */

const FRAME_STYLE = 'position:fixed;right:0;bottom:0;width:0;height:0;border:0;opacity:0';

function openFrame(): { frame: HTMLIFrameElement; view: Window } | null {
  if (typeof document === 'undefined') return null;
  const frame = document.createElement('iframe');
  frame.setAttribute('aria-hidden', 'true');
  frame.tabIndex = -1;
  frame.style.cssText = FRAME_STYLE;
  document.body.append(frame);
  const view = frame.contentWindow;
  if (!view) {
    frame.remove();
    return null;
  }
  return { frame, view };
}

/** Opens the print dialog for the frame, then drops it once printing is done. */
function printFrom(frame: HTMLIFrameElement, view: Window, delay: number): void {
  view.addEventListener('afterprint', () => window.setTimeout(() => frame.remove(), 500), {
    once: true,
  });
  window.setTimeout(() => {
    view.focus();
    view.print();
    // Browsers without `afterprint` still drop the frame.
    window.setTimeout(() => {
      if (frame.isConnected) frame.remove();
    }, 60_000);
  }, delay);
}

/** Prints a standalone HTML document; false when no frame could open (offer a download). */
export function printHtml(html: string): boolean {
  const opened = openFrame();
  if (!opened) return false;
  const { frame, view } = opened;
  try {
    view.document.open();
    view.document.write(html);
    view.document.close();
  } catch {
    frame.remove();
    return false;
  }
  printFrom(frame, view, 50);
  return true;
}

/**
 * Prints one element on A4 (a document paper). The element must carry its own
 * inline styles; `[data-paper]` loses its on-screen shadow, border, and padding.
 */
export function printElement(element: HTMLElement, title: string): boolean {
  const opened = openFrame();
  if (!opened) return false;
  const { frame, view } = opened;
  const doc = view.document;
  doc.open();
  doc.write(
    `<!doctype html><html><head><meta charset="utf-8"><title></title>` +
      `<style>@page{size:A4;margin:14mm}html,body{margin:0;background:#fff}` +
      `[data-paper]{box-shadow:none!important;border:0!important;max-width:none!important;` +
      `min-height:0!important;padding:0!important;margin:0!important}</style></head>` +
      `<body></body></html>`,
  );
  doc.close();
  doc.title = title;
  doc.body.appendChild(doc.importNode(element, true));
  // Images (a company logo) load before the print dialog opens.
  printFrom(frame, view, 150);
  return true;
}

/** Saves an HTML document as a file (open it and print or save as PDF). */
export function downloadHtml(html: string, fileName: string): void {
  const url = URL.createObjectURL(new Blob([html], { type: 'text/html;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  document.body.append(link);
  link.click();
  link.remove();
  // Safari reads the blob after the click returns: revoking at once cancels the download.
  window.setTimeout(() => URL.revokeObjectURL(url), 40_000);
}
