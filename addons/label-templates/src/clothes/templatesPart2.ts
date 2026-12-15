import type { LabelTemplate } from '../types.js';
import { buildLayout } from './layouts.js';
import { getThemesForFamily } from './themes.js';

export const clothesTemplatesPart2: LabelTemplate[] = [
  {
    id: 'clothes-cargo-pants-tactical',
    name: 'Utility Cargo Pants',
    category: 'clothing',
    description: 'Rugged tactical cargo pants banner with technical feature callouts.',
    bestFor: 'Cargo pants, techwear & streetwear apparel',
    tags: ['cargo', 'pants', 'tactical', 'utility', 'banner'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Heavy Duty Multi-Pocket Cargo',
        brand: 'GRID FORCE',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 5999,
        oldPrice: 7999,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 26,
        tagline: 'TACTICAL UTILITY',
        subline: '6 POCKETS • REINFORCED KNEES',
        badge: 'WATER RESISTANT',
      });
    },
  },
  {
    id: 'clothes-hoodie-heavyweight-blank',
    name: 'Heavyweight Studio Hoodie',
    category: 'clothing',
    description: 'Minimalist heavyweight hoodie poster highlighting luxury GSM fabric density.',
    bestFor: 'Premium blank apparel, hoodies & street collections',
    tags: ['hoodie', 'fleece', 'heavyweight', 'streetwear', 'clothing'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('leatherBlack'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Double-Fleece Boxy Pullover',
        brand: 'BLANK LAB',
        sizes: ['XS', 'S', 'M', 'L', 'XL'],
        price: 7200,
        oldPrice: 9000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-right-photo', size, t, {
        idx: 27,
        tagline: '450 GSM COTTON',
        subline: 'PRE-SHRUNK • OVERSIZED FIT',
        badge: 'BESTSELLER',
      });
    },
  },
  {
    id: 'clothes-hawaiian-aloha-beach',
    name: 'Tropical Aloha Shirts',
    category: 'clothing',
    description: 'Sun-drenched tropical shirt banner with vibrant florals and camp collar vibes.',
    bestFor: 'Hawaiian shirts, holiday vacation & summer sales',
    tags: ['hawaiian', 'aloha', 'shirt', 'summer', 'tropical', 'banner'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Hibiscus Camp Collar Aloha Shirt',
        brand: 'TIKI SHORE',
        sizes: ['M', 'L', 'XL', 'XXL'],
        price: 3499,
        oldPrice: 4999,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 28,
        tagline: 'ALOHA SUMMER',
        subline: 'VINTAGE RAYON TROPICAL PRINTS',
        badge: 'HAWAII VIBES',
      });
    },
  },
  {
    id: 'clothes-slip-dress-satin',
    name: '90s Satin Slip Dress',
    category: 'clothing',
    description: 'Chic 90s slip dress poster with lustrous satin gradient frames.',
    bestFor: 'Cocktail slips, party dresses & boutique lookbooks',
    tags: ['slip-dress', 'satin', 'dress', 'evening', 'party', 'clothing'],
    defaultSizeId: 'social-4x5',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('silkBlush'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Cowl-Neck Midi Satin Slip Dress',
        brand: 'STUDIO SILK',
        sizes: ['US 2', '4', '6', '8', '10'],
        price: 7800,
        oldPrice: 10500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 29,
        tagline: 'EVENING GLOW',
        subline: 'BIAS-CUT GLOSSY LIQUID SATIN',
        badge: 'TRENDING',
      });
    },
  },
  {
    id: 'clothes-varsity-31',
    name: 'Varsity Letterman Bomber',
    category: 'clothing',
    description:
      'Fashion retail banner for varsity letterman bomber with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & varsity displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'varsity', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Varsity Letterman Bomber',
        brand: 'CAMPUS 88',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 12900,
        oldPrice: 17900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 30,
        tagline: 'CAMPUS 88',
        subline: 'WOOL BODY • LEATHER SLEEVES',
        badge: 'VARSITY EDIT',
      });
    },
  },
  {
    id: 'clothes-skirt-32',
    name: 'Pleated Chiffon Midi Skirt',
    category: 'clothing',
    description:
      'Fashion retail banner for pleated chiffon midi skirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & skirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'skirt', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Pleated Chiffon Midi Skirt',
        brand: 'PARISIAN AIR',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 4200,
        oldPrice: 5800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 31,
        tagline: 'PARISIAN AIR',
        subline: 'METALLIC GLOSS ACCENTS',
        badge: 'ELEGANT FIT',
      });
    },
  },
  {
    id: 'clothes-fleece-33',
    name: 'Fleece Snap-Neck Pullover',
    category: 'clothing',
    description:
      'Fashion retail banner for fleece snap-neck pullover with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & fleece displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'fleece', 'sportswear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('activeSport'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Fleece Snap-Neck Pullover',
        brand: 'ALPINE RIDGE',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 6500,
        oldPrice: 8500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 32,
        tagline: 'ALPINE RIDGE',
        subline: 'RETRO SHERPA FLEECE',
        badge: 'EXTRA WARM',
      });
    },
  },
  {
    id: 'clothes-shorts-34',
    name: 'Distressed Denim Cutoff Shorts',
    category: 'clothing',
    description:
      'Fashion retail banner for distressed denim cutoff shorts with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & shorts displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'shorts', 'streetwear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Distressed Denim Cutoff Shorts',
        brand: 'PACIFIC BLUE',
        sizes: ['24', '26', '28', '30', '32'],
        price: 3200,
        oldPrice: 4500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 33,
        tagline: 'PACIFIC BLUE',
        subline: 'HIGH-RISE VINTAGE WASH',
        badge: 'SUMMER STAPLE',
      });
    },
  },
  {
    id: 'clothes-tank-35',
    name: 'Cropped Ribbed Tank Bar',
    category: 'clothing',
    description:
      'Fashion retail banner for cropped ribbed tank bar with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & tank displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'tank', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Cropped Ribbed Tank Bar',
        brand: 'BASIC CO.',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 1500,
        oldPrice: 2000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 34,
        tagline: 'BASIC CO.',
        subline: 'ORGANIC COTTON STRETCH',
        badge: 'BUY 3 FOR $39',
      });
    },
  },
  {
    id: 'clothes-anorak-36',
    name: 'Packable Rain Anorak',
    category: 'clothing',
    description:
      'Fashion retail banner for packable rain anorak with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & anorak displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'anorak', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Packable Rain Anorak',
        brand: 'NORDIC STORM',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 5400,
        oldPrice: 7200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 35,
        tagline: 'NORDIC STORM',
        subline: 'WINDPROOF & WATER RESISTANT',
        badge: 'LIGHTWEIGHT',
      });
    },
  },
  {
    id: 'clothes-turtleneck-37',
    name: 'Merino Wool Turtleneck',
    category: 'clothing',
    description:
      'Fashion retail banner for merino wool turtleneck with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & turtleneck displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'turtleneck', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Merino Wool Turtleneck',
        brand: 'LUXE KNIT',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 7900,
        oldPrice: 10500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 36,
        tagline: 'LUXE KNIT',
        subline: '100% ITALIAN MERINO',
        badge: 'ESSENTIAL LAYER',
      });
    },
  },
  {
    id: 'clothes-tracksuit-38',
    name: 'Velour 90s Tracksuit Set',
    category: 'clothing',
    description:
      'Fashion retail banner for velour 90s tracksuit set with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & tracksuit displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'tracksuit', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Velour 90s Tracksuit Set',
        brand: 'GLAM RETRO',
        sizes: ['S', 'M', 'L'],
        price: 9500,
        oldPrice: 13500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 37,
        tagline: 'GLAM RETRO',
        subline: 'EMBROIDERED ZIP JACKET & PANT',
        badge: 'ICONIC THROWBACK',
      });
    },
  },
  {
    id: 'clothes-shirt-39',
    name: 'Oversized Boyfriend Poplin Shirt',
    category: 'clothing',
    description:
      'Fashion retail banner for oversized boyfriend poplin shirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & shirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'shirt', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Oversized Boyfriend Poplin Shirt',
        brand: 'STUDIO MINIMAL',
        sizes: ['ONE SIZE / RELAXED'],
        price: 4800,
        oldPrice: 6200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 38,
        tagline: 'STUDIO MINIMAL',
        subline: '100% CRISP POPLIN COTTON',
        badge: 'EFFORTLESS',
      });
    },
  },
  {
    id: 'clothes-dress-40',
    name: 'Bodycon Cutout Party Dress',
    category: 'clothing',
    description:
      'Fashion retail banner for bodycon cutout party dress with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & dress displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'dress', 'tailoring'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('navyTailor'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Bodycon Cutout Party Dress',
        brand: 'NIGHT FEVER',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 5900,
        oldPrice: 8900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 39,
        tagline: 'NIGHT FEVER',
        subline: 'SCULPTING STRETCH FABRIC',
        badge: 'HOT DROP',
      });
    },
  },
  {
    id: 'clothes-corduroy-41',
    name: 'Corduroy Worker Overshirt',
    category: 'clothing',
    description:
      'Fashion retail banner for corduroy worker overshirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & corduroy displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'corduroy', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Corduroy Worker Overshirt',
        brand: 'CRAFT & OAK',
        sizes: ['M', 'L', 'XL', 'XXL'],
        price: 6800,
        oldPrice: 8900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 40,
        tagline: 'CRAFT & OAK',
        subline: 'CHUNKY 8-WALE CORDS',
        badge: 'HEAVY DUTY',
      });
    },
  },
  {
    id: 'clothes-shorts-42',
    name: 'High-Waist Compression Shorts',
    category: 'clothing',
    description:
      'Fashion retail banner for high-waist compression shorts with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & shorts displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'shorts', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'High-Waist Compression Shorts',
        brand: 'CORE ATHLETIC',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 2800,
        oldPrice: 3800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 41,
        tagline: 'CORE ATHLETIC',
        subline: 'SQUAT-PROOF FABRIC',
        badge: 'BESTSELLER',
      });
    },
  },
  {
    id: 'clothes-kimono-43',
    name: 'Silk Satin Kimono Robe',
    category: 'clothing',
    description:
      'Fashion retail banner for silk satin kimono robe with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & kimono displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'kimono', 'sportswear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('activeSport'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Silk Satin Kimono Robe',
        brand: 'LOTUS LUXE',
        sizes: ['S/M', 'L/XL'],
        price: 8900,
        oldPrice: 11900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 42,
        tagline: 'LOTUS LUXE',
        subline: 'PRINTED FLORAL BORDER',
        badge: 'RESORT WEAR',
      });
    },
  },
  {
    id: 'clothes-jumpsuit-44',
    name: 'Wide-Leg Linen Jumpsuit',
    category: 'clothing',
    description:
      'Fashion retail banner for wide-leg linen jumpsuit with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & jumpsuit displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'jumpsuit', 'streetwear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Wide-Leg Linen Jumpsuit',
        brand: 'TERRA VITA',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 7400,
        oldPrice: 9800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 43,
        tagline: 'TERRA VITA',
        subline: 'BELTED WAIST • NATURAL DYES',
        badge: 'ORGANIC',
      });
    },
  },
  {
    id: 'clothes-caps-45',
    name: 'Snapback & Trucker Cap Bar',
    category: 'clothing',
    description:
      'Fashion retail banner for snapback & trucker cap bar with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & caps displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'caps', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Snapback & Trucker Cap Bar',
        brand: 'HEADWEAR CO.',
        sizes: ['ADJUSTABLE SNAP'],
        price: 2200,
        oldPrice: 2800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 44,
        tagline: 'HEADWEAR CO.',
        subline: '3D EMBROIDERED PATCHES',
        badge: '2 FOR $35',
      });
    },
  },
  {
    id: 'clothes-oxford-46',
    name: 'Oxford Button-Down Pinpoint',
    category: 'clothing',
    description:
      'Fashion retail banner for oxford button-down pinpoint with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & oxford displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'oxford', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Oxford Button-Down Pinpoint',
        brand: 'CAMBRIDGE CLOTH',
        sizes: ['15', '15.5', '16', '16.5', '17'],
        price: 5500,
        oldPrice: 7200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 45,
        tagline: 'CAMBRIDGE CLOTH',
        subline: '100% EGYPTIAN COTTON',
        badge: 'CLASSIC FIT',
      });
    },
  },
  {
    id: 'clothes-coat-47',
    name: 'Wool Duffle Coat with Toggles',
    category: 'clothing',
    description:
      'Fashion retail banner for wool duffle coat with toggles with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & coat displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'coat', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Wool Duffle Coat with Toggles',
        brand: 'HIGHLAND CO.',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 21000,
        oldPrice: 28000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 46,
        tagline: 'HIGHLAND CO.',
        subline: 'GENUINE WOOD TOGGLES & HOOD',
        badge: 'WINTER SHIELD',
      });
    },
  },
  {
    id: 'clothes-romper-48',
    name: 'Sweetheart Playsuit Romper',
    category: 'clothing',
    description:
      'Fashion retail banner for sweetheart playsuit romper with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & romper displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'romper', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Sweetheart Playsuit Romper',
        brand: 'BLOSSOM BAY',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 3800,
        oldPrice: 5000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 47,
        tagline: 'BLOSSOM BAY',
        subline: 'VINTAGE DAISY PRINT',
        badge: 'SUMMER DROP',
      });
    },
  },
  {
    id: 'clothes-henley-49',
    name: 'Waffle Knit Thermal Henley',
    category: 'clothing',
    description:
      'Fashion retail banner for waffle knit thermal henley with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & henley displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'henley', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Waffle Knit Thermal Henley',
        brand: 'RUGGED TRAIL',
        sizes: ['S', 'M', 'L', 'XL', 'XXL'],
        price: 3600,
        oldPrice: 4800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 48,
        tagline: 'RUGGED TRAIL',
        subline: 'HEAVYWEIGHT 3-BUTTON PLACKET',
        badge: 'BASE LAYER',
      });
    },
  },
  {
    id: 'clothes-skirt-50',
    name: 'Tiered Tulle Party Skirt',
    category: 'clothing',
    description:
      'Fashion retail banner for tiered tulle party skirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & skirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'skirt', 'tailoring'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('navyTailor'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Tiered Tulle Party Skirt',
        brand: 'ETOILE BALLET',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 4900,
        oldPrice: 6500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 49,
        tagline: 'ETOILE BALLET',
        subline: 'LAYERED MICRO-TULLE MESH',
        badge: 'SPECIAL OCCASION',
      });
    },
  },
  {
    id: 'clothes-shorts-51',
    name: 'Bermuda Tailored Linen Shorts',
    category: 'clothing',
    description:
      'Fashion retail banner for bermuda tailored linen shorts with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & shorts displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'shorts', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Bermuda Tailored Linen Shorts',
        brand: 'RIVIERA CLUB',
        sizes: ['W30', 'W32', 'W34', 'W36'],
        price: 4400,
        oldPrice: 5900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 50,
        tagline: 'RIVIERA CLUB',
        subline: 'PLEATED FRONT • HORN BUTTONS',
        badge: 'RESORT CHIC',
      });
    },
  },
  {
    id: 'clothes-parka-52',
    name: 'Faux Fur Trim Expedition Parka',
    category: 'clothing',
    description:
      'Fashion retail banner for faux fur trim expedition parka with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & parka displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'parka', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Faux Fur Trim Expedition Parka',
        brand: 'GLACIER PEAK',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 23500,
        oldPrice: 32000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 51,
        tagline: 'GLACIER PEAK',
        subline: 'ARCTIC THERMAL LINING',
        badge: 'EXTREME COLD',
      });
    },
  },
];
