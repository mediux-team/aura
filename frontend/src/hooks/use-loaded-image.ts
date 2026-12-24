import { useEffect, useState } from "react";

// useLoadedImage is the image's URL once it has loaded, and null before that or when there's no image
export function useLoadedImage(url: string): string | null {
  const [loaded, setLoaded] = useState<string | null>(null);

  useEffect(() => {
    const image = new Image();
    image.onload = () => setLoaded(url);
    image.src = url;
    return () => {
      image.onload = null;
    };
  }, [url]);

  return loaded === url ? url : null;
}
