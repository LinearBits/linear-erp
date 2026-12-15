import type { QuickStartArt } from './quickStartData';
import type { JSX } from 'react';

function starPoints(cx: number, cy: number, outer: number, inner: number, points: number): string {
  const out: string[] = [];
  for (let i = 0; i < points * 2; i += 1) {
    const radius = i % 2 === 0 ? outer : inner;
    const angle = (Math.PI * i) / points - Math.PI / 2;
    out.push(
      `${(cx + radius * Math.cos(angle)).toFixed(2)},${(cy + radius * Math.sin(angle)).toFixed(2)}`,
    );
  }
  return out.join(' ');
}

const BURST = starPoints(118, 34, 25, 19, 14);

function Barcode({ x, y, h }: { x: number; y: number; h: number }) {
  const bars = [1, 0.6, 1.4, 0.6, 0.8, 1.6, 0.6, 1, 0.6, 1.4, 0.8];
  let cursor = x;
  return (
    <g className="illo-ink-soft">
      {bars.map((width, index) => {
        const rect = <rect key={index} x={cursor} y={y} width={width} height={h} />;
        cursor += width + 0.9;
        return rect;
      })}
    </g>
  );
}

function ShelfArt() {
  return (
    <>
      <rect className="illo-rail" x="8" y="64" width="144" height="12" rx="2" />
      <rect className="illo-rail-lip" x="8" y="74" width="144" height="3" />
      <g className="illo-float illo-float--a">
        <rect className="illo-paper" x="18" y="30" width="60" height="40" rx="3" />
        <rect className="illo-soft" x="24" y="36" width="32" height="3" rx="1.5" />
        <rect className="illo-soft" x="24" y="42" width="20" height="3" rx="1.5" />
        <text className="illo-price" x="24" y="63" fontSize="16">
          4.99
        </text>
        <Barcode x={60} y={53} h={11} />
      </g>
      <g className="illo-float illo-float--b">
        <rect className="illo-paper" x="84" y="30" width="60" height="40" rx="3" />
        <path className="illo-accent" d="M84 33a3 3 0 0 1 3-3h54a3 3 0 0 1 3 3v8H84z" />
        <rect className="illo-on-accent" x="90" y="34" width="20" height="3" rx="1.5" />
        <text className="illo-price illo-price--accent" x="90" y="63" fontSize="16">
          2.49
        </text>
        <text className="illo-was" x="124" y="54" fontSize="7">
          3.20
        </text>
        <rect className="illo-strike" x="123" y="51.5" width="15" height="0.9" />
      </g>
    </>
  );
}

function HangTagArt() {
  return (
    <>
      <path className="illo-string" d="M60 29 C 58 14, 72 6, 82 6 C 92 6, 104 12, 104 27" />
      <g className="illo-swing illo-swing--a">
        <path
          className="illo-paper"
          d="M42 32 L52 22 H68 L78 32 V88 a3 3 0 0 1 -3 3 H45 a3 3 0 0 1 -3 -3 Z"
          transform="rotate(-9 60 56)"
        />
        <g transform="rotate(-9 60 56)">
          <circle className="illo-hole" cx="60" cy="29" r="2.6" />
          <rect className="illo-soft" x="49" y="42" width="22" height="3" rx="1.5" />
          <rect className="illo-soft" x="49" y="48" width="14" height="3" rx="1.5" />
          <text className="illo-price" x="49" y="70" fontSize="13">
            349
          </text>
          <Barcode x={49} y={76} h={8} />
        </g>
      </g>
      <g className="illo-swing illo-swing--b">
        <g transform="rotate(8 104 58)">
          <path
            className="illo-accent"
            d="M86 30 L96 20 H112 L122 30 V88 a3 3 0 0 1 -3 3 H89 a3 3 0 0 1 -3 -3 Z"
          />
          <circle className="illo-hole illo-hole--on-accent" cx="104" cy="27" r="2.6" />
          <text className="illo-on-accent-text" x="104" y="52" fontSize="12" textAnchor="middle">
            −30%
          </text>
          {['S', 'M', 'L'].map((size, index) => (
            <g key={size}>
              <circle
                className={index === 1 ? 'illo-on-accent' : 'illo-ring'}
                cx={93 + index * 11}
                cy="70"
                r="4.2"
              />
              <text
                className={index === 1 ? 'illo-size is-picked' : 'illo-size'}
                x={93 + index * 11}
                y="72.4"
                fontSize="6"
                textAnchor="middle"
              >
                {size}
              </text>
            </g>
          ))}
        </g>
      </g>
    </>
  );
}

function SaleArt() {
  return (
    <>
      <rect className="illo-paper" x="14" y="26" width="98" height="62" rx="4" />
      <text className="illo-headline" x="24" y="52" fontSize="17">
        SALE
      </text>
      <rect className="illo-soft" x="24" y="60" width="52" height="3" rx="1.5" />
      <rect className="illo-soft" x="24" y="66" width="36" height="3" rx="1.5" />
      <rect className="illo-accent" x="24" y="74" width="30" height="7" rx="3.5" />
      <g className="illo-spin">
        <polygon className="illo-accent" points={BURST} />
        <text className="illo-on-accent-text" x="118" y="37.5" fontSize="11" textAnchor="middle">
          −40%
        </text>
      </g>
    </>
  );
}

function PosterArt() {
  return (
    <>
      <g className="illo-float illo-float--a">
        <rect className="illo-paper" x="30" y="8" width="62" height="86" rx="3" />
        <rect className="illo-photo" x="35" y="13" width="52" height="40" rx="2" />
        <circle className="illo-sun" cx="74" cy="25" r="5" />
        <path className="illo-hill" d="M35 53 L52 34 L63 45 L70 39 L87 53 Z" />
        <rect className="illo-ink" x="35" y="59" width="40" height="5" rx="1.5" />
        <rect className="illo-soft" x="35" y="68" width="30" height="3" rx="1.5" />
        <rect className="illo-accent" x="35" y="77" width="30" height="11" rx="5.5" />
        <text className="illo-on-accent-text" x="50" y="85" fontSize="8" textAnchor="middle">
          99.00
        </text>
      </g>
      <g className="illo-float illo-float--b">
        <rect className="illo-paper" x="98" y="36" width="46" height="46" rx="3" />
        <rect className="illo-photo" x="102" y="40" width="38" height="24" rx="2" />
        <path className="illo-hill" d="M102 64 L114 52 L122 58 L128 54 L140 64 Z" />
        <rect className="illo-ink" x="102" y="68" width="24" height="4" rx="1.5" />
        <rect className="illo-accent" x="128" y="68" width="12" height="9" rx="2" />
      </g>
    </>
  );
}

function ArabicArt() {
  return (
    <>
      <rect className="illo-paper" x="14" y="16" width="132" height="70" rx="4" />
      <circle className="illo-accent" cx="36" cy="38" r="11" />
      <circle className="illo-cutout" cx="41" cy="34" r="9.5" />
      <path className="illo-string" d="M58 16 V26" />
      <rect className="illo-accent" x="53" y="26" width="10" height="14" rx="3" />
      <rect className="illo-on-accent" x="56" y="30" width="4" height="6" rx="1" />
      <text
        className="illo-arabic"
        lang="ar"
        x="136"
        y="46"
        fontSize="20"
        textAnchor="start"
        direction="rtl"
      >
        عروض
      </text>
      <rect className="illo-soft" x="84" y="54" width="52" height="3" rx="1.5" />
      <rect className="illo-accent" x="92" y="62" width="44" height="15" rx="7.5" />
      <text
        className="illo-arabic illo-arabic--on-accent"
        lang="ar"
        x="114"
        y="73.5"
        fontSize="10"
        textAnchor="middle"
        direction="rtl"
      >
        خصم ٣٠٪
      </text>
    </>
  );
}

function ListArt() {
  const rows = [0, 1, 2, 3, 4];
  return (
    <>
      <rect className="illo-paper" x="12" y="16" width="64" height="70" rx="3" />
      <path className="illo-accent" d="M12 19a3 3 0 0 1 3-3h58a3 3 0 0 1 3 3v8H12z" />
      {rows.map((row) => (
        <g key={row}>
          <rect
            className="illo-soft"
            x="17"
            y={33 + row * 11}
            width={row % 2 === 0 ? 24 : 18}
            height="3"
            rx="1.5"
          />
          <rect className="illo-ink-soft" x="56" y={33 + row * 11} width="14" height="3" rx="1.5" />
          <rect className="illo-grid" x="12" y={39.5 + row * 11} width="64" height="0.8" />
        </g>
      ))}
      <rect className="illo-grid" x="50" y="27" width="0.8" height="59" />
      <path className="illo-arrow" d="M82 51 H96 M91 46 L96 51 L91 56" />
      {[0, 1, 2].map((index) => (
        <g key={index} className={`illo-deal illo-deal--${index}`}>
          <rect
            className="illo-paper"
            x={102 + index * 7}
            y={22 + index * 16}
            width="38"
            height="24"
            rx="2.5"
          />
          <rect
            className="illo-soft"
            x={106 + index * 7}
            y={27 + index * 16}
            width="18"
            height="2.6"
            rx="1.3"
          />
          <rect
            className="illo-accent"
            x={106 + index * 7}
            y={33 + index * 16}
            width="14"
            height="7"
            rx="1.5"
          />
        </g>
      ))}
    </>
  );
}

const ART: Record<QuickStartArt, () => JSX.Element> = {
  shelf: ShelfArt,
  hangtag: HangTagArt,
  sale: SaleArt,
  poster: PosterArt,
  arabic: ArabicArt,
  list: ListArt,
};

export function QuickStartIllustration({ art }: { art: QuickStartArt }) {
  const Art = ART[art];
  return (
    <svg
      className="illo"
      viewBox="0 0 160 100"
      role="presentation"
      aria-hidden="true"
      focusable="false"
    >
      <Art />
    </svg>
  );
}

export function EmptyProjectsIllustration() {
  return (
    <svg className="illo illo--empty" viewBox="0 0 160 100" aria-hidden="true" focusable="false">
      <rect className="illo-dashed" x="18" y="18" width="56" height="68" rx="4" />
      <rect className="illo-dashed" x="86" y="18" width="56" height="30" rx="4" />
      <rect className="illo-dashed" x="86" y="56" width="56" height="30" rx="4" />
      <g className="illo-float illo-float--a">
        <rect className="illo-paper" x="60" y="34" width="44" height="30" rx="3" />
        <path className="illo-accent" d="M60 37a3 3 0 0 1 3-3h38a3 3 0 0 1 3 3v6H60z" />
        <text className="illo-price" x="66" y="58" fontSize="11">
          4.99
        </text>
      </g>
    </svg>
  );
}
