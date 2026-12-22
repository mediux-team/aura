import { extractAccessibleAccent, fromHex, selectAccentCandidate } from "@/lib/beam/accent/index.ts";

// The colours to theme a page with: a source colour, from an image or MediUX, and a dark shade
export interface ImageColors {
  accent: string; // The source colour as #rrggbb, made readable before it's used
  darkMuted: [number, number, number]; // A dark, less colourful shade, as RGB
}

export type RGB = [number, number, number];

// MediUX's page surfaces, the primary is made readable on the lightest
export const SURFACES = ["#000000", "#0e0e0e", "#1e1e1e"];
export const TARGET = 4.5;

export const rgbToHsl = ([r, g, b]: RGB): [number, number, number] => {
  r /= 255;
  g /= 255;
  b /= 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const l = (max + min) / 2;
  if (max === min) return [0, 0, l];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  let h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  h /= 6;
  return [h, s, l];
};

// OKLCH chroma, how colourful a colour looks
const toLinear = (c: number) => {
  c /= 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
};
const oklchChroma = (rgb: RGB) => {
  const [r, g, b] = rgb.map(toLinear);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const a = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const bb = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return Math.hypot(a, bb);
};

// A grey says nothing about the image, so the next colour is used instead. Muted colours like taupe still count.
export const isGrey = (hex: string) => oklchChroma(fromHex(hex) as RGB) < 0.03;

// A small colour has to cover this share of the image, so a speck of colour isn't used
const SMALL_COLOR_COVERAGE = 0.05;

// An image's colours: BEAM's pick, and a smaller colourful part for when BEAM's pick is grey. Each is null without one.
export interface ImageColorChoices {
  main: ImageColors | null;
  small: ImageColors | null;
}

export const NO_COLORS: ImageColorChoices = { main: null, small: null };

// Pick the dominant accent, a smaller colourful part and the dark tint from the same sample.
export function imagePalette({ data, width, height }: ImageData): ImageColorChoices {
  const analysis = extractAccessibleAccent(data, width, height, {
    count: 5,
    selection: "dominant",
    mutedRescue: true,
    target: TARGET,
  });
  if (analysis.status !== "image-derived" || !analysis.verified || analysis.palette.length === 0) return NO_COLORS;
  const { candidate } = selectAccentCandidate(analysis.palette, analysis.options.selection, true, {
    target: TARGET,
    surfaces: SURFACES,
  });
  const main = candidate && !isGrey(candidate.color) ? candidate.color : null;
  // BEAM's palette is sorted biggest first
  const small =
    analysis.palette.find((entry) => entry.coverage >= SMALL_COLOR_COVERAGE && !isGrey(entry.color))?.color ?? null;
  if (!main && !small) return NO_COLORS;

  // The image's dark colours, for the page's dark tint
  const dark = { weight: 0, r: 0, g: 0, b: 0 };
  for (let i = 0; i < data.length; i += 4) {
    if (data[i + 3] < 128) continue;
    const rgb: RGB = [data[i], data[i + 1], data[i + 2]];
    const [, , l] = rgbToHsl(rgb);
    if (l < 0.35 && l > 0.04) {
      dark.weight++;
      dark.r += rgb[0];
      dark.g += rgb[1];
      dark.b += rgb[2];
    }
  }
  const darkMuted: RGB =
    dark.weight > 0 ? [dark.r / dark.weight, dark.g / dark.weight, dark.b / dark.weight] : [20, 20, 30];
  const colors = (accent: string | null) => (accent ? { accent: accent.toLowerCase(), darkMuted } : null);
  return { main: colors(main), small: colors(small) };
}
