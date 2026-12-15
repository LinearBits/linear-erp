import type { LabelTemplate } from '../types.js';
import { rel, shape } from '../elements.js';
import { text, price, photo, buildLayout } from './layouts.js';
import { getThemesForFamily } from './themes.js';

export const clothesTemplatesPart4: LabelTemplate[] = [
  {
    id: 'clothes-scarf-79',
    name: 'Silk Satin Square Scarf',
    category: 'clothing',
    description:
      'Fashion retail banner for silk satin square scarf with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & scarf displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'scarf', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Silk Satin Square Scarf',
        brand: 'COUTURE SCARVES',
        sizes: ['90 x 90 CM'],
        price: 3200,
        oldPrice: 4500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 78,
        tagline: 'COUTURE SCARVES',
        subline: 'HAND-ROLLED SILK EDGES',
        badge: 'ART PRINT',
      });
    },
  },
  {
    id: 'clothes-trousers-80',
    name: 'Tailored Wide Pleated Trousers',
    category: 'clothing',
    description:
      'Fashion retail banner for tailored wide pleated trousers with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & trousers displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'trousers', 'tailoring'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('navyTailor'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Tailored Wide Pleated Trousers',
        brand: 'ATELIER FORMA',
        sizes: ['UK 6', '8', '10', '12', '14'],
        price: 7900,
        oldPrice: 10500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 79,
        tagline: 'ATELIER FORMA',
        subline: 'HIGH-WAISTED FLUID DRAPE',
        badge: 'CONTEMPORARY',
      });
    },
  },
  {
    id: 'clothes-windshirt-81',
    name: 'Colorblock Half-Zip Windshirt',
    category: 'clothing',
    description:
      'Fashion retail banner for colorblock half-zip windshirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & windshirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'windshirt', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Colorblock Half-Zip Windshirt',
        brand: 'RETRO ATHLETIC',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 5200,
        oldPrice: 6900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 80,
        tagline: 'RETRO ATHLETIC',
        subline: 'VINTAGE NYLON CRINKLE',
        badge: 'STREET EDIT',
      });
    },
  },
  {
    id: 'clothes-maternity-82',
    name: 'Maternity Ribbed Knit Midi',
    category: 'clothing',
    description:
      'Fashion retail banner for maternity ribbed knit midi with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & maternity displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'maternity', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Maternity Ribbed Knit Midi',
        brand: 'MAMA GLOW',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 5800,
        oldPrice: 7500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 81,
        tagline: 'MAMA GLOW',
        subline: 'ULTRA-FLEXIBLE BELLY BUMP',
        badge: 'COMFORT CARE',
      });
    },
  },
  {
    id: 'clothes-skirt-83',
    name: 'Distressed Raw Edge Denim Skirt',
    category: 'clothing',
    description:
      'Fashion retail banner for distressed raw edge denim skirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & skirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'skirt', 'sportswear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('activeSport'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Distressed Raw Edge Denim Skirt',
        brand: 'INDIGO BLUES',
        sizes: ['24', '26', '28', '30'],
        price: 3600,
        oldPrice: 4800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 82,
        tagline: 'INDIGO BLUES',
        subline: 'BUTTON-FRONT 100% COTTON',
        badge: 'SUMMER STAPLE',
      });
    },
  },
  {
    id: 'clothes-thermal-84',
    name: 'Thermal Heavyweight Base Layer',
    category: 'clothing',
    description:
      'Fashion retail banner for thermal heavyweight base layer with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & thermal displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'thermal', 'streetwear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Thermal Heavyweight Base Layer',
        brand: 'POLAR ARCTIC',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 4400,
        oldPrice: 5800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 83,
        tagline: 'POLAR ARCTIC',
        subline: 'MERINO-POLY BLEND',
        badge: 'SUB ZERO',
      });
    },
  },
  {
    id: 'clothes-blouse-85',
    name: 'Embroidered Peasant Blouse',
    category: 'clothing',
    description:
      'Fashion retail banner for embroidered peasant blouse with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & blouse displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'blouse', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Embroidered Peasant Blouse',
        brand: 'BOHO CHIC',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 4600,
        oldPrice: 6200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 84,
        tagline: 'BOHO CHIC',
        subline: 'TASSEL TIES • BALLOON SLEEVES',
        badge: 'ARTISAN MADE',
      });
    },
  },
  {
    id: 'clothes-bodysuit-86',
    name: 'Seamless Ribbed Gym Bodysuit',
    category: 'clothing',
    description:
      'Fashion retail banner for seamless ribbed gym bodysuit with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & bodysuit displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'bodysuit', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Seamless Ribbed Gym Bodysuit',
        brand: 'SCULPT BODY',
        sizes: ['XS/S', 'M/L'],
        price: 4800,
        oldPrice: 6500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 85,
        tagline: 'SCULPT BODY',
        subline: 'COMPRESSION CONTOUR',
        badge: 'STUDIO DROP',
      });
    },
  },
  {
    id: 'clothes-boots-87',
    name: 'Genuine Leather Chelsea Boots',
    category: 'clothing',
    description:
      'Fashion retail banner for genuine leather chelsea boots with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & boots displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'boots', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Genuine Leather Chelsea Boots',
        brand: 'COBBLER CRAFT',
        sizes: ['EU 40', '41', '42', '43', '44'],
        price: 18500,
        oldPrice: 24500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 86,
        tagline: 'COBBLER CRAFT',
        subline: 'GOODYEAR WELTED SOLE',
        badge: 'HANDCRAFTED',
      });
    },
  },
  {
    id: 'clothes-cuban-shirt-88',
    name: 'Linen Camp Collar Cuban Shirt',
    category: 'clothing',
    description:
      'Fashion retail banner for linen camp collar cuban shirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & cuban-shirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'cuban-shirt', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Linen Camp Collar Cuban Shirt',
        brand: 'HAVANA NIGHTS',
        sizes: ['S', 'M', 'L', 'XL', 'XXL'],
        price: 4200,
        oldPrice: 5600,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 87,
        tagline: 'HAVANA NIGHTS',
        subline: 'AIRY LINEN-COTTON BLEND',
        badge: 'HOLIDAY READY',
      });
    },
  },
  {
    id: 'clothes-aviator-89',
    name: 'Faux Shearling Flight Aviator',
    category: 'clothing',
    description:
      'Fashion retail banner for faux shearling flight aviator with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & aviator displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'aviator', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Faux Shearling Flight Aviator',
        brand: 'BOMBER CO.',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 16500,
        oldPrice: 22000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 88,
        tagline: 'BOMBER CO.',
        subline: 'PLUSH SHEARLING COLLAR',
        badge: 'WINTER HERO',
      });
    },
  },
  {
    id: 'clothes-kids-vest-90',
    name: 'Kids Dino Puffer Winter Vest',
    category: 'clothing',
    description:
      'Fashion retail banner for kids dino puffer winter vest with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & kids-vest displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'kids-vest', 'tailoring'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('navyTailor'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Kids Dino Puffer Winter Vest',
        brand: 'TINY ADVENTURE',
        sizes: ['2Y', '3Y', '4Y', '5Y'],
        price: 2900,
        oldPrice: 3900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 89,
        tagline: 'TINY ADVENTURE',
        subline: 'WARM FLEECE HOOD',
        badge: 'PLAYFUL WARM',
      });
    },
  },
  {
    id: 'clothes-gown-91',
    name: 'Pleated Halter Cocktail Gown',
    category: 'clothing',
    description:
      'Fashion retail banner for pleated halter cocktail gown with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & gown displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'gown', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Pleated Halter Cocktail Gown',
        brand: 'AURORA GALA',
        sizes: ['US 2', '4', '6', '8'],
        price: 19500,
        oldPrice: 26000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 90,
        tagline: 'AURORA GALA',
        subline: 'ACCORDION PLEATED METALLIC',
        badge: 'RED CARPET',
      });
    },
  },
  {
    id: 'clothes-crewneck-92',
    name: 'Heavyweight Graphic Crewneck',
    category: 'clothing',
    description:
      'Fashion retail banner for heavyweight graphic crewneck with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & crewneck displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'crewneck', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Heavyweight Graphic Crewneck',
        brand: 'METROPOLIS LAB',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 5800,
        oldPrice: 7800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 91,
        tagline: 'METROPOLIS LAB',
        subline: 'HIGH-DENSITY SCREENPRINT',
        badge: 'STREET DROP',
      });
    },
  },
  {
    id: 'clothes-bikini-93',
    name: 'High-Waist Bikini Bottoms & Top',
    category: 'clothing',
    description:
      'Fashion retail banner for high-waist bikini bottoms & top with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & bikini displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'bikini', 'sportswear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('activeSport'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'High-Waist Bikini Bottoms & Top',
        brand: 'AZURE RESORT',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 4200,
        oldPrice: 5800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 92,
        tagline: 'AZURE RESORT',
        subline: 'VINTAGE SCALLOPED EDGES',
        badge: 'RETRO SWIM',
      });
    },
  },
  {
    id: 'clothes-scarf-94',
    name: 'Hand-Knitted Chunky Wool Scarf',
    category: 'clothing',
    description:
      'Fashion retail banner for hand-knitted chunky wool scarf with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & scarf displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'scarf', 'streetwear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Hand-Knitted Chunky Wool Scarf',
        brand: 'NORDIC WOOL',
        sizes: ['220 x 40 CM'],
        price: 3800,
        oldPrice: 4900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 93,
        tagline: 'NORDIC WOOL',
        subline: 'EXTRA LONG TASSEL EDGES',
        badge: '100% WOOL',
      });
    },
  },
  {
    id: 'clothes-romper-95',
    name: 'Belted Utility Safari Romper',
    category: 'clothing',
    description:
      'Fashion retail banner for belted utility safari romper with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & romper displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'romper', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Belted Utility Safari Romper',
        brand: 'OUTBACK WEAR',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 5400,
        oldPrice: 7200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 94,
        tagline: 'OUTBACK WEAR',
        subline: 'BREATHABLE TWILL COTTON',
        badge: 'SUMMER EXPLORER',
      });
    },
  },
  {
    id: 'clothes-velvet-blazer-96',
    name: 'Velvet Peak Lapel Blazer',
    category: 'clothing',
    description:
      'Fashion retail banner for velvet peak lapel blazer with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & velvet-blazer displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'velvet-blazer', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Velvet Peak Lapel Blazer',
        brand: 'MIDNIGHT COUTURE',
        sizes: ['38R', '40R', '42R', '44R'],
        price: 21000,
        oldPrice: 28000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 95,
        tagline: 'MIDNIGHT COUTURE',
        subline: 'DEEP RUBY SILK VELVET',
        badge: 'HOLIDAY SOIREE',
      });
    },
  },
  {
    id: 'clothes-denim-sherpa-97',
    name: 'Oversized Denim Sherpa Jacket',
    category: 'clothing',
    description:
      'Fashion retail banner for oversized denim sherpa jacket with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & denim-sherpa displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'denim-sherpa', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Oversized Denim Sherpa Jacket',
        brand: 'DENIM SUPPLY',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 11500,
        oldPrice: 15500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 96,
        tagline: 'DENIM SUPPLY',
        subline: 'VINTAGE STONEWASH DENIM',
        badge: 'WINTER ESSENTIAL',
      });
    },
  },
  {
    id: 'clothes-active-set-98',
    name: 'Seamless Sport Bra & Legging Pack',
    category: 'clothing',
    description:
      'Fashion retail banner for seamless sport bra & legging pack with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & active-set displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'active-set', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Seamless Sport Bra & Legging Pack',
        brand: 'ENDURANCE PRO',
        sizes: ['S', 'M', 'L'],
        price: 6900,
        oldPrice: 9500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 97,
        tagline: 'ENDURANCE PRO',
        subline: 'HIGH SUPPORT • MOISTURE WICK',
        badge: 'PRO DUO PACK',
      });
    },
  },
  {
    id: 'clothes-dress-99',
    name: 'Poplin Tiered Baby Doll Dress',
    category: 'clothing',
    description:
      'Fashion retail banner for poplin tiered baby doll dress with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & dress displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'dress', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Poplin Tiered Baby Doll Dress',
        brand: 'ROSE & SUN',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 5200,
        oldPrice: 6900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 98,
        tagline: 'ROSE & SUN',
        subline: 'PUFF SLEEVES • CRISP POPLIN',
        badge: 'BESTSELLER',
      });
    },
  },
  {
    id: 'clothes-storewide-100',
    name: 'Storewide Mega Fashion Finale',
    category: 'clothing',
    description:
      'Fashion retail banner for storewide mega fashion finale with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & storewide displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'storewide', 'tailoring'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('navyTailor'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Storewide Mega Fashion Finale',
        brand: 'LINEARBITS FASHION',
        sizes: ['STOREWIDE SIZES'],
        price: 2999,
        oldPrice: 9999,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 99,
        tagline: 'LINEARBITS FASHION',
        subline: 'ALL CLOTHING & SHOES ON SALE',
        badge: 'UP TO 70%',
      });
    },
  },
  {
    id: 'clothes-photo-lookbook',
    name: 'Lookbook Photo Tag',
    category: 'clothing',
    description:
      'A premium clothing tag with a prominent product photo space and an SVG ribbon badge.',
    bestFor: 'Exclusive drops and visual storytelling',
    tags: ['clothing', 'photo', 'image', 'lookbook', 'svg', 'badge', 'fashion'],
    defaultSizeId: 'hangtag-70x70',
    minSizeMm: { widthMm: 45, heightMm: 70 },
    suitedSizes: ['clothing', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Lookbook Collection',
        brand: 'URBAN WEAR',
        price: 8900,
        oldPrice: 12900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return {
        background: { fill: t.paper },
        elements: [
          photo('product-photo', rel(size, 0.05, 0.05, 0.9, 0.55)),
          shape('badge-bg', rel(size, 0.7, 0, 0.25, 0.25), t.accent, 'path', {
            vertices: [
              { x: 0, y: 0 },
              { x: 1, y: 0 },
              { x: 1, y: 1 },
              { x: 0.5, y: 0.7 },
              { x: 0, y: 1 },
            ],
          }),
          text('badge-text', rel(size, 0.7, 0.02, 0.25, 0.15), 'NEW', {
            color: t.paper,
            align: 'center',
            weight: 700,
          }),
          text('brand', rel(size, 0.1, 0.65, 0.8, 0.1), '{brand}', {
            color: t.muted,
            uppercase: true,
            letterSpacing: 200,
            align: 'center',
          }),
          text('name', rel(size, 0.05, 0.75, 0.9, 0.12), '{name}', {
            color: t.ink,
            weight: 700,
            align: 'center',
          }),
          price('price', rel(size, 0.1, 0.88, 0.8, 0.1), 'price', {
            color: t.accent,
            align: 'center',
          }),
        ],
      };
    },
  },
];
