import {
  type ImageColorChoices,
  type ImageColors,
  NO_COLORS,
  type RGB,
  SURFACES,
  TARGET,
  imagePalette,
  isGrey,
  rgbToHsl,
} from "@/helper/image-palette";

import { fromHex, normaliseAccent, vibrantAccent } from "@/lib/beam/accent/index.ts";
import { usePageBackdropStore } from "@/lib/stores/global-store-page-backdrop";

export type { ImageColors } from "@/helper/image-palette";

// Images are read at most this many pixels across, like MediUX does
const SAMPLE_SIZE = 96;

const hslToRgb = ([h, s, l]: [number, number, number]): RGB => {
  if (s === 0) return [l * 255, l * 255, l * 255];
  const hue = (p: number, q: number, t: number) => {
    if (t < 0) t += 1;
    if (t > 1) t -= 1;
    if (t < 1 / 6) return p + (q - p) * 6 * t;
    if (t < 1 / 2) return q;
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
    return p;
  };
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
  const p = 2 * l - q;
  return [hue(p, q, h + 1 / 3) * 255, hue(p, q, h) * 255, hue(p, q, h - 1 / 3) * 255];
};

const loadImage = (url: string) =>
  new Promise<HTMLImageElement>((resolve, reject) => {
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error(`Couldn't load ${url}`));
    img.src = url;
  });

// Hover and page loads share a worker. A blocked worker falls back to the same calculation here.
let worker: Worker | null | undefined;
let nextID = 0;
const pending = new Map<number, (colors: ImageColorChoices | null) => void>();

function stopWorker() {
  worker?.terminate();
  worker = null;
  for (const finish of pending.values()) finish(null);
  pending.clear();
}

async function analyze(sample: ImageData): Promise<ImageColorChoices> {
  if (worker === null) return imagePalette(sample);
  try {
    if (!worker) {
      worker = new Worker(new URL("./image-colors.worker.ts", import.meta.url), { type: "module" });
      worker.onmessage = ({ data }: MessageEvent<{ id: number; colors: ImageColorChoices }>) => {
        pending.get(data.id)?.(data.colors);
        pending.delete(data.id);
      };
      worker.onerror = stopWorker;
      worker.onmessageerror = stopWorker;
    }
    const id = nextID++;
    const result = new Promise<ImageColorChoices | null>((resolve) => pending.set(id, resolve));
    worker.postMessage({ id, sample });
    const colors = await result;
    if (colors) return colors;
  } catch {
    stopWorker();
  }
  return imagePalette(sample);
}

const imageColors = async (img: HTMLImageElement): Promise<ImageColorChoices> => {
  const scale = Math.min(1, SAMPLE_SIZE / Math.max(img.naturalWidth, img.naturalHeight));
  const width = Math.max(1, Math.round(img.naturalWidth * scale));
  const height = Math.max(1, Math.round(img.naturalHeight * scale));
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx) return NO_COLORS;
  try {
    ctx.drawImage(img, 0, 0, width, height);
    return await analyze(ctx.getImageData(0, 0, width, height));
  } catch {
    return NO_COLORS;
  }
};

// Dev builds only: localStorage "themeSource" set to "small" skips BEAM's picks, "mediux" skips the images too,
// "default" skips MediUX's colour too
export const devThemeSource = () => (import.meta.env.DEV ? localStorage.getItem("themeSource") : null);

interface PickOptions {
  poster?: HTMLImageElement; // The first image, when it has loaded already
  waitFor?: <T>(loading: Promise<T>) => Promise<T>; // Holds the pick back, like until the poster has landed
  onPicked?: (colors: ImageColors | null) => void; // Called at once when the poster has a colour
}

// pickImageColors is the first image BEAM finds a colour in, else the first image's smaller colourful part.
// It's null when none of them has colour.
export const pickImageColors = async (
  urls: string[],
  { poster, waitFor = (loading) => loading, onPicked }: PickOptions = {}
): Promise<ImageColors | null> => {
  const picked = (colors: ImageColors | null) => {
    onPicked?.(colors);
    return colors;
  };
  const source = devThemeSource();
  if (source === "mediux" || source === "default") return picked(null);
  let small: ImageColors | null = null;
  for (const [index, url] of urls.entries()) {
    const image = index === 0 && poster ? poster : await waitFor(loadImage(url)).catch(() => null);
    if (!image) continue;
    const choices = await imageColors(image);
    if (choices.main && source !== "small") return picked(choices.main);
    small ??= choices.small;
  }
  return picked(small);
};

// colorsFromHex themes with one colour, like MediUX's accent for an item. It's null for a grey, like an image with no colour.
export const colorsFromHex = (hex: string | undefined): ImageColors | null => {
  if (!hex || !/^#[0-9a-f]{6}$/i.test(hex) || isGrey(hex)) return null;
  return { accent: hex.toLowerCase(), darkMuted: fromHex(hex) as RGB };
};

// mediuxPrimary is the page's main colour from a source colour, made like MediUX's: readable on its surfaces,
// a little more vivid, then readable again, so the dark text on primary buttons stays readable too
const mediuxPrimary = (source: string) => {
  const legible = normaliseAccent(source, TARGET, SURFACES[2]).color;
  return normaliseAccent(vibrantAccent(legible), TARGET, SURFACES[2]).color;
};

const css = ([r, g, b]: RGB) => `rgb(${Math.round(r)} ${Math.round(g)} ${Math.round(b)})`;

// The theme variables the colours change, put back to the defaults when they're cleared
const THEME_VARIABLES = ["--primary", "--primary-dynamic", "--ring", "--logo-accent"] as const;

// The primary colour fades to the new one, in step with the backdrop. The elements using it each fade themselves, as
// changing the theme on every frame is slow. See data-theme-fade in globals.css.
const THEME_FADE = 600;
let fadeTimer: ReturnType<typeof setTimeout> | undefined;
const fadeTheme = () => {
  const root = document.documentElement;
  root.dataset.themeFade = "";
  clearTimeout(fadeTimer);
  fadeTimer = setTimeout(() => delete root.dataset.themeFade, THEME_FADE + 50);
};

// applyImageColors themes the app with the colours, the glow and dark tint following the main colour's hue
export const applyImageColors = (colors: ImageColors) => {
  const root = document.documentElement;
  const primary = mediuxPrimary(colors.accent);
  const [h, s] = rgbToHsl(fromHex(primary) as RGB);
  const glow = hslToRgb([h, Math.min(Math.max(s, 0.55), 0.9) * 0.8, 0.28]);
  const [mh, ms] = rgbToHsl(colors.darkMuted);
  const muted = hslToRgb([mh, Math.min(ms, 0.35), 0.16]);

  if (root.style.getPropertyValue("--primary") !== primary) fadeTheme();
  root.style.setProperty("--primary", primary);
  root.style.setProperty("--primary-dynamic", primary);
  root.style.setProperty("--ring", primary);
  root.style.setProperty("--logo-accent", primary);

  // The glow keeps its own copy of the colours, so it can fade from the last ones
  usePageBackdropStore.setState({
    glow: {
      background: `color-mix(in oklab, ${primary} 18%, black)`,
      left: css(glow),
      bottom: css(muted),
      darkMuted: css(muted),
    },
  });
};

// clearImageColors puts the theme back to its own colours
export const clearImageColors = () => {
  if (document.documentElement.style.getPropertyValue("--primary")) fadeTheme();
  for (const variable of THEME_VARIABLES) document.documentElement.style.removeProperty(variable);
  usePageBackdropStore.setState({ glow: null });
};
