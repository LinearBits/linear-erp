// Loaded first by every page entry, as the standalone app's main.tsx did:
// the faces tag designs draw with (every subset, split by unicode-range, so
// the canvas measures the glyphs the exports embed; the interface uses
// Learn's own type), then the studio's base stylesheet, ahead of the
// component sheets that refine it.
import '../styles/fontFaces.css';
import '@fontsource/oswald/400.css';
import '@fontsource/oswald/700.css';
import '@fontsource/cairo/400.css';
import '@fontsource/cairo/500.css';
import '@fontsource/cairo/600.css';
import '@fontsource/cairo/700.css';
import '../styles/styles.css';
import './frame.css';
