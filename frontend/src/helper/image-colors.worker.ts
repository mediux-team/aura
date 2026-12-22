import { imagePalette } from "@/helper/image-palette";

self.onmessage = ({ data }: MessageEvent<{ id: number; sample: ImageData }>) => {
  self.postMessage({ id: data.id, colors: imagePalette(data.sample) });
};
