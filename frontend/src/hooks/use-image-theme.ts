import { earlyColors, rememberColors } from "@/helper/early-colors";
import {
  applyImageColors,
  clearImageColors,
  colorsFromHex,
  devThemeSource,
  pickImageColors,
} from "@/helper/image-colors";

import { useEffect } from "react";

import { afterGlide } from "@/vite/poster-glide";

// useImageTheme colours the app with the first image BEAM finds a colour in, else the first image's smaller colourful
// part, else fallbackColor, while the page using it is open. The theme goes back to its own colours when the page closes.
// With earlyKey, the colours picked before the page opened are used until its images have loaded.
export function useImageTheme(imageURLs: string[], fallbackColor?: string, earlyKey?: string) {
  const key = imageURLs.join("|");

  useEffect(() => {
    if (!key && !fallbackColor) return;
    let cancelled = false;
    let done = false;

    const early = earlyColors(earlyKey);
    if (early?.colors) applyImageColors(early.colors);
    else
      void early?.picked.then((colors) => {
        if (colors && !cancelled && !done) applyImageColors(colors);
      });

    (async () => {
      const colors = await pickImageColors(key ? key.split("|") : [], { waitFor: afterGlide });
      if (cancelled) return;
      done = true;
      if (earlyKey) rememberColors(earlyKey, colors);
      // None of the images has colour, so the fallback colour, else the theme's own colours are used
      const used = colors ?? (devThemeSource() === "default" ? null : colorsFromHex(fallbackColor));
      if (used) applyImageColors(used);
      else clearImageColors();
    })();
    return () => {
      cancelled = true;
    };
  }, [key, fallbackColor, earlyKey]);

  // Only when the page closes, so changing images doesn't flash the default colours
  useEffect(() => () => clearImageColors(), []);
}
