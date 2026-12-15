import type { LabelTemplate } from '../types.js';
import { buildLayout } from './layouts.js';
import { getThemesForFamily } from './themes.js';

export const clothesTemplatesPart3: LabelTemplate[] = [
  {
    id: 'clothes-bikini-53',
    name: 'Ruched Bikini Two-Piece Set',
    category: 'clothing',
    description:
      'Fashion retail banner for ruched bikini two-piece set with high-impact sale and collection branding.',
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
        name: 'Ruched Bikini Two-Piece Set',
        brand: 'COSTA BRAVA',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 3600,
        oldPrice: 4800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 52,
        tagline: 'COSTA BRAVA',
        subline: 'CHLORINE-RESISTANT FABRIC',
        badge: 'UPF 50+',
      });
    },
  },
  {
    id: 'clothes-scarf-54',
    name: 'Cashmere Wrap Scarf & Shawl',
    category: 'clothing',
    description:
      'Fashion retail banner for cashmere wrap scarf & shawl with high-impact sale and collection branding.',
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
        name: 'Cashmere Wrap Scarf & Shawl',
        brand: 'HIMALAYA PURE',
        sizes: ['200 x 70 CM'],
        price: 9800,
        oldPrice: 13500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 53,
        tagline: 'HIMALAYA PURE',
        subline: '100% GRADE-A CASHMERE',
        badge: 'LUXURY GIFT',
      });
    },
  },
  {
    id: 'clothes-skirt-55',
    name: 'Y2K Low-Rise Cargo Skirt',
    category: 'clothing',
    description:
      'Fashion retail banner for y2k low-rise cargo skirt with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & skirt displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'skirt', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Y2K Low-Rise Cargo Skirt',
        brand: 'CYBER BABE',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 4500,
        oldPrice: 6000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 54,
        tagline: 'CYBER BABE',
        subline: 'BUCKLE STRAPS & POCKETS',
        badge: 'Y2K ARCHIVE',
      });
    },
  },
  {
    id: 'clothes-overcoat-56',
    name: 'Double-Breasted Wool Overcoat',
    category: 'clothing',
    description:
      'Fashion retail banner for double-breasted wool overcoat with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & overcoat displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'overcoat', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Double-Breasted Wool Overcoat',
        brand: 'MAYFAIR ATELIER',
        sizes: ['38R', '40R', '42R', '44R'],
        price: 27500,
        oldPrice: 36000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 55,
        tagline: 'MAYFAIR ATELIER',
        subline: 'ITALIAN MELTON WOOL',
        badge: 'TAILORED ICON',
      });
    },
  },
  {
    id: 'clothes-tiedye-57',
    name: 'Retro Psychedelic Tie-Dye Tee',
    category: 'clothing',
    description:
      'Fashion retail banner for retro psychedelic tie-dye tee with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & tiedye displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'tiedye', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Retro Psychedelic Tie-Dye Tee',
        brand: 'WOODSTOCK 69',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 2600,
        oldPrice: 3400,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 56,
        tagline: 'WOODSTOCK 69',
        subline: 'HAND-DYED SPIRAL COTTON',
        badge: 'FESTIVAL FIT',
      });
    },
  },
  {
    id: 'clothes-cardigan-58',
    name: 'Slouchy Knit Chunky Cardigan',
    category: 'clothing',
    description:
      'Fashion retail banner for slouchy knit chunky cardigan with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & cardigan displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'cardigan', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Slouchy Knit Chunky Cardigan',
        brand: 'HYGGE KNITS',
        sizes: ['S/M', 'L/XL'],
        price: 6900,
        oldPrice: 9200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 57,
        tagline: 'HYGGE KNITS',
        subline: 'OVERSIZED TORTOISE BUTTONS',
        badge: 'BESTSELLER',
      });
    },
  },
  {
    id: 'clothes-windbreaker-59',
    name: 'Tactical Techwear Windbreaker',
    category: 'clothing',
    description:
      'Fashion retail banner for tactical techwear windbreaker with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & windbreaker displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'windbreaker', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Tactical Techwear Windbreaker',
        brand: 'NEO TOKYO',
        sizes: ['M', 'L', 'XL'],
        price: 11000,
        oldPrice: 15000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 58,
        tagline: 'NEO TOKYO',
        subline: 'WATERPROOF TAPED SEAMS',
        badge: 'LIMITED DROP',
      });
    },
  },
  {
    id: 'clothes-dress-60',
    name: 'Cowl-Neck Cocktail Velvet Dress',
    category: 'clothing',
    description:
      'Fashion retail banner for cowl-neck cocktail velvet dress with high-impact sale and collection branding.',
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
        name: 'Cowl-Neck Cocktail Velvet Dress',
        brand: 'NOCTURNE',
        sizes: ['US 2', '4', '6', '8', '10'],
        price: 8200,
        oldPrice: 11500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 59,
        tagline: 'NOCTURNE',
        subline: 'DEEP EMERALD STRETCH VELVET',
        badge: 'PARTY GLAM',
      });
    },
  },
  {
    id: 'clothes-safari-61',
    name: 'Safari Utility Field Jacket',
    category: 'clothing',
    description:
      'Fashion retail banner for safari utility field jacket with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & safari displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'safari', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Safari Utility Field Jacket',
        brand: 'SERENGETI EXP',
        sizes: ['S', 'M', 'L', 'XL', 'XXL'],
        price: 13500,
        oldPrice: 18000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 60,
        tagline: 'SERENGETI EXP',
        subline: 'WAXED COTTON 4-POCKET',
        badge: 'HERITAGE GEAR',
      });
    },
  },
  {
    id: 'clothes-eyewear-62',
    name: 'Polarized Sunglasses & Case',
    category: 'clothing',
    description:
      'Fashion retail banner for polarized sunglasses & case with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & eyewear displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'eyewear', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Polarized Sunglasses & Case',
        brand: 'SOLARIS EYEWEAR',
        sizes: ['ONE SIZE'],
        price: 5900,
        oldPrice: 7900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 61,
        tagline: 'SOLARIS EYEWEAR',
        subline: 'UV400 PROTECTION • HANDMADE',
        badge: '2 PAIRS $99',
      });
    },
  },
  {
    id: 'clothes-beanie-63',
    name: 'Merino Wool Beanie & Gloves Set',
    category: 'clothing',
    description:
      'Fashion retail banner for merino wool beanie & gloves set with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & beanie displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'beanie', 'sportswear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('activeSport'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Merino Wool Beanie & Gloves Set',
        brand: 'OSLO CRAFT',
        sizes: ['UNISEX ONE SIZE'],
        price: 3400,
        oldPrice: 4800,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 62,
        tagline: 'OSLO CRAFT',
        subline: 'SEAMLESS 3D KNIT',
        badge: 'WINTER BUNDLE',
      });
    },
  },
  {
    id: 'clothes-shorts-64',
    name: 'Speed Running Split Shorts',
    category: 'clothing',
    description:
      'Fashion retail banner for speed running split shorts with high-impact sale and collection branding.',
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
        name: 'Speed Running Split Shorts',
        brand: 'VELOCITY RUN',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 3200,
        oldPrice: 4200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 63,
        tagline: 'VELOCITY RUN',
        subline: 'ULTRALIGHT 3" INSEAM',
        badge: 'RACE READY',
      });
    },
  },
  {
    id: 'clothes-bag-65',
    name: 'Leather Tote & Shoulder Bag',
    category: 'clothing',
    description:
      'Fashion retail banner for leather tote & shoulder bag with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & bag displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'bag', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Leather Tote & Shoulder Bag',
        brand: 'TUSCAN LEATHER',
        sizes: ['MEDIUM TOTE'],
        price: 16500,
        oldPrice: 22000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 64,
        tagline: 'TUSCAN LEATHER',
        subline: 'VEGETABLE TANNED COWHIDE',
        badge: 'HANDMADE ITALY',
      });
    },
  },
  {
    id: 'clothes-dress-66',
    name: 'Geometric Print Wrap Dress',
    category: 'clothing',
    description:
      'Fashion retail banner for geometric print wrap dress with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & dress displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'dress', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Geometric Print Wrap Dress',
        brand: 'STUDIO DIANE',
        sizes: ['XS', 'S', 'M', 'L', 'XL'],
        price: 6400,
        oldPrice: 8500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 65,
        tagline: 'STUDIO DIANE',
        subline: 'WRINKLE-RESISTANT JERSEY',
        badge: 'DESK TO DINNER',
      });
    },
  },
  {
    id: 'clothes-joggers-67',
    name: 'Heavy Fleece Jogger Sweatpants',
    category: 'clothing',
    description:
      'Fashion retail banner for heavy fleece jogger sweatpants with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & joggers displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'joggers', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Heavy Fleece Jogger Sweatpants',
        brand: 'URBAN REPOSE',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 4900,
        oldPrice: 6500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 66,
        tagline: 'URBAN REPOSE',
        subline: '500 GSM BRUSHED INTERIOR',
        badge: 'COMFORT FIT',
      });
    },
  },
  {
    id: 'clothes-halter-68',
    name: 'Backless Halter Neck Summer Top',
    category: 'clothing',
    description:
      'Fashion retail banner for backless halter neck summer top with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & halter displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'halter', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Backless Halter Neck Summer Top',
        brand: 'IBIZA SUN',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 2900,
        oldPrice: 3900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 67,
        tagline: 'IBIZA SUN',
        subline: 'TIED SILKY CHIFFON',
        badge: 'SUMMER CRUSH',
      });
    },
  },
  {
    id: 'clothes-trucker-69',
    name: 'Denim Trucker Sherpa Jacket',
    category: 'clothing',
    description:
      'Fashion retail banner for denim trucker sherpa jacket with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & trucker displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'trucker', 'minimal'],
    defaultSizeId: 'leaderboard-5x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('linen'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Denim Trucker Sherpa Jacket',
        brand: 'ROADSIDE 66',
        sizes: ['S', 'M', 'L', 'XL', 'XXL'],
        price: 9800,
        oldPrice: 13000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('editorial-center', size, t, {
        idx: 68,
        tagline: 'ROADSIDE 66',
        subline: 'WARM PLUSH FAUX SHEARLING',
        badge: 'WINTER DENIM',
      });
    },
  },
  {
    id: 'clothes-rainwear-70',
    name: 'Kids Rain Boots & Poncho',
    category: 'clothing',
    description:
      'Fashion retail banner for kids rain boots & poncho with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & rainwear displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'rainwear', 'tailoring'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('navyTailor'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Kids Rain Boots & Poncho',
        brand: 'PUDDLE JUMPER',
        sizes: ['EU 24', '26', '28', '30'],
        price: 2500,
        oldPrice: 3500,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('tailor-heritage', size, t, {
        idx: 69,
        tagline: 'PUDDLE JUMPER',
        subline: 'NATURAL WATERPROOF RUBBER',
        badge: 'SPLASH PROOF',
      });
    },
  },
  {
    id: 'clothes-tuxedo-71',
    name: 'Black Tie Gala Silk Tuxedo',
    category: 'clothing',
    description:
      'Fashion retail banner for black tie gala silk tuxedo with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & tuxedo displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'tuxedo', 'swimwear'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('summer'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Black Tie Gala Silk Tuxedo',
        brand: 'MAYFAIR BLACK',
        sizes: ['38R', '40R', '42R', '44R'],
        price: 39500,
        oldPrice: 52000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('split-badge-right', size, t, {
        idx: 70,
        tagline: 'MAYFAIR BLACK',
        subline: 'GROSGRAIN SATIN LAPELS',
        badge: 'FORMAL GALA',
      });
    },
  },
  {
    id: 'clothes-boardshorts-72',
    name: 'Surfing 4-Way Boardshorts',
    category: 'clothing',
    description:
      'Fashion retail banner for surfing 4-way boardshorts with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & boardshorts displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'boardshorts', 'denim'],
    defaultSizeId: 'sign-a4-land',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('denim'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Surfing 4-Way Boardshorts',
        brand: 'WAVE RIDER',
        sizes: ['30', '32', '34', '36'],
        price: 3800,
        oldPrice: 5000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('heritage-grid', size, t, {
        idx: 71,
        tagline: 'WAVE RIDER',
        subline: 'QUICK DRY • ZERO CHAFE',
        badge: 'SURF PRO',
      });
    },
  },
  {
    id: 'clothes-dress-73',
    name: 'Cashmere Turtleneck Dress',
    category: 'clothing',
    description:
      'Fashion retail banner for cashmere turtleneck dress with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & dress displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'dress', 'sportswear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('activeSport'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Cashmere Turtleneck Dress',
        brand: 'NORDIC SOFT',
        sizes: ['XS', 'S', 'M', 'L'],
        price: 14900,
        oldPrice: 19900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('active-speed', size, t, {
        idx: 72,
        tagline: 'NORDIC SOFT',
        subline: 'RIBBED HEM • PURE CASHMERE',
        badge: 'WINTER CHIC',
      });
    },
  },
  {
    id: 'clothes-bomber-74',
    name: 'Aviator MA-1 Flight Jacket',
    category: 'clothing',
    description:
      'Fashion retail banner for aviator ma-1 flight jacket with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & bomber displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'bomber', 'streetwear'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('streetwear'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Aviator MA-1 Flight Jacket',
        brand: 'SQUADRON CO.',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 10500,
        oldPrice: 14000,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('hero-left-photo', size, t, {
        idx: 73,
        tagline: 'SQUADRON CO.',
        subline: 'SAFETY ORANGE LINING',
        badge: 'MILITARY SPEC',
      });
    },
  },
  {
    id: 'clothes-vest-75',
    name: 'Cropped Moto Denim Vest',
    category: 'clothing',
    description:
      'Fashion retail banner for cropped moto denim vest with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & vest displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'vest', 'boutique'],
    defaultSizeId: 'sign-a4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('luxuryGold'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Cropped Moto Denim Vest',
        brand: 'REBEL THREADS',
        sizes: ['S', 'M', 'L'],
        price: 3900,
        oldPrice: 5200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('luxury-gold', size, t, {
        idx: 74,
        tagline: 'REBEL THREADS',
        subline: 'RAW FRAYED EDGES',
        badge: 'FESTIVAL VIBE',
      });
    },
  },
  {
    id: 'clothes-blouse-76',
    name: 'Floral Chiffon Tiered Blouse',
    category: 'clothing',
    description:
      'Fashion retail banner for floral chiffon tiered blouse with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & blouse displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'blouse', 'knitwear'],
    defaultSizeId: 'sign-3x4',
    minSizeMm: { widthMm: 80, heightMm: 70 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('warmEarthy'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Floral Chiffon Tiered Blouse',
        brand: 'FLEUR DE LYS',
        sizes: ['XS', 'S', 'M', 'L', 'XL'],
        price: 3800,
        oldPrice: 4900,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('cozy-lookbook', size, t, {
        idx: 75,
        tagline: 'FLEUR DE LYS',
        subline: 'RUFFLE COLLAR • SHEER SLEEVES',
        badge: 'SPRING EDIT',
      });
    },
  },
  {
    id: 'clothes-vest-77',
    name: 'Puffer Down Sleeveless Vest',
    category: 'clothing',
    description:
      'Fashion retail banner for puffer down sleeveless vest with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & vest displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'vest', 'sale'],
    defaultSizeId: 'banner-3x1',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('saleRed'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Puffer Down Sleeveless Vest',
        brand: 'ALPINE PEAK',
        sizes: ['S', 'M', 'L', 'XL'],
        price: 6900,
        oldPrice: 9200,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('loud-clearance', size, t, {
        idx: 76,
        tagline: 'ALPINE PEAK',
        subline: 'WATER-RESISTANT RIPSTOP',
        badge: 'LIGHT & WARM',
      });
    },
  },
  {
    id: 'clothes-baby-78',
    name: 'Organic Muslin Baby Romper',
    category: 'clothing',
    description:
      'Fashion retail banner for organic muslin baby romper with high-impact sale and collection branding.',
    bestFor: 'Clothing banners, fashion lookbooks & baby displays',
    tags: ['clothing', 'banner', 'fashion', 'clothes', 'baby', 'kids'],
    defaultSizeId: 'banner-5x2',
    minSizeMm: { widthMm: 150, heightMm: 45 },
    suitedSizes: ['clothing', 'sign', 'social', 'custom'],
    themes: getThemesForFamily('playfulPastel'),
    defaults: {
      locale: 'en-US',
      currency: 'USD',
      product: {
        name: 'Organic Muslin Baby Romper',
        brand: 'NATURE BABY',
        sizes: ['0-3M', '3-6M', '6-12M'],
        price: 1900,
        oldPrice: 2600,
      },
    },
    seedProduct: true,
    build(size, t) {
      return buildLayout('playful-badge', size, t, {
        idx: 77,
        tagline: 'NATURE BABY',
        subline: '4-LAYER BREATHABLE MUSLIN',
        badge: 'NEWBORN CARE',
      });
    },
  },
];
