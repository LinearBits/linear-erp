import type { TemplateTheme } from '../types.js';
import { defineThemes } from '../elements.js';

export const CLOTHES_THEMES = defineThemes({
  streetwear: ['Streetwear Carbon', '#e2fd52', '#111315', '#ffffff', '#9ba3af', '#111315'],
  streetwearWhite: ['Streetwear Clean', '#ff4800', '#ffffff', '#111315', '#6b7280', '#ffffff'],
  summerCoral: ['Summer Coral', '#ff5964', '#ffffff', '#1b2a4a', '#627d98', '#fff8f5'],
  summerCyan: ['Coastal Cyan', '#0ea5e9', '#ffffff', '#0f172a', '#475569', '#f0f9ff'],
  linenWarm: ['Natural Linen', '#b88746', '#ffffff', '#2d241e', '#7c6f64', '#faf6ee'],
  linenSage: ['Organic Sage', '#4d7c5f', '#ffffff', '#1a2e22', '#597564', '#f4f8f5'],
  denimIndigo: ['Raw Indigo', '#1e3a8a', '#ffffff', '#172554', '#64748b', '#f8fafc'],
  denimAmber: ['Denim Stitch', '#d97706', '#ffffff', '#1e293b', '#64748b', '#fffbeb'],
  saleRed: ['Clearance Crimson', '#e11d48', '#ffffff', '#18181b', '#71717a', '#ffffff'],
  saleYellow: ['Deal Gold', '#facc15', '#18181b', '#18181b', '#52525b', '#ffffff'],
  warmEarthy: ['Terracotta Earth', '#c2410c', '#ffffff', '#33180c', '#785444', '#fef6ee'],
  warmForest: ['Nordic Pine', '#1e3a29', '#ffffff', '#122319', '#4d6355', '#f2f7f4'],
  activeSport: ['Electric Cobalt', '#2563eb', '#ffffff', '#0f172a', '#475569', '#ffffff'],
  activeHyper: ['Hyper Speed', '#10b981', '#ffffff', '#111827', '#6b7280', '#0f172a'],
  luxuryGold: ['Haute Gold', '#c59b27', '#ffffff', '#1a160d', '#7a6e56', '#fdfbf7'],
  luxuryNoir: ['Couture Noir', '#d4af37', '#121212', '#ffffff', '#a3a3a3', '#121212'],
  playfulPastel: ['Bubblegum Pink', '#ec4899', '#ffffff', '#3b0764', '#86198f', '#fdf2f8'],
  playfulMint: ['Sweet Mint', '#14b8a6', '#ffffff', '#134e4a', '#2dd4bf', '#f0fdfa'],
  navyTailor: ['Savile Navy', '#1e293b', '#ffffff', '#0f172a', '#475569', '#ffffff'],
  silkBlush: ['Silk Blush', '#db2777', '#ffffff', '#4a044e', '#9d174d', '#fff1f2'],
});

const {
  streetwear,
  streetwearWhite,
  summerCoral,
  summerCyan,
  linenWarm,
  linenSage,
  denimIndigo,
  denimAmber,
  saleRed,
  saleYellow,
  warmEarthy,
  warmForest,
  activeSport,
  activeHyper,
  luxuryGold,
  luxuryNoir,
  playfulPastel,
  playfulMint,
  navyTailor,
  silkBlush,
} = CLOTHES_THEMES;

export function getThemesForFamily(family: string): readonly [TemplateTheme, TemplateTheme] {
  switch (family) {
    case 'streetwear':
    case 'neon':
      return [streetwear, streetwearWhite];
    case 'summer':
      return [summerCoral, summerCyan];
    case 'linen':
      return [linenWarm, linenSage];
    case 'denim':
      return [denimIndigo, denimAmber];
    case 'saleRed':
      return [saleRed, saleYellow];
    case 'warmEarthy':
      return [warmEarthy, warmForest];
    case 'activeSport':
      return [activeSport, activeHyper];
    case 'luxuryGold':
      return [luxuryGold, luxuryNoir];
    case 'playfulPastel':
      return [playfulPastel, playfulMint];
    case 'navyTailor':
      return [navyTailor, luxuryGold];
    case 'silkBlush':
      return [silkBlush, luxuryGold];
    case 'leatherBlack':
      return [streetwear, luxuryNoir];
    case 'retroVarsity':
      return [warmEarthy, denimAmber];
    case 'terracottaBoho':
      return [warmEarthy, summerCoral];
    default:
      return [streetwear, streetwearWhite];
  }
}
