// The page background with the default theme color, the same as in index.html and site.webmanifest
const LAUNCH_COLOR = "#060313";

// addLaunchImage makes aura open dark from the Home Screen of an iPhone or iPad in light mode.
// iOS ignores the manifest's color and shows white, unless the page has an image of the screen's exact size.
export function addLaunchImage() {
  if (!("standalone" in navigator) || navigator.standalone || navigator.maxTouchPoints === 0) return;
  // Drawn once the page has settled, it's only read when aura is added to the Home Screen
  setTimeout(() => {
    // iOS gives the size in portrait, whichever way it's held
    const width = screen.width * devicePixelRatio;
    const height = screen.height * devicePixelRatio;
    addImage("portrait", width, height);
    addImage("landscape", height, width);
  }, 2000);
}

const addImage = (orientation: string, width: number, height: number) => {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext("2d");
  if (!context) return;
  context.fillStyle = LAUNCH_COLOR;
  context.fillRect(0, 0, width, height);
  const link = document.createElement("link");
  link.rel = "apple-touch-startup-image";
  link.media = `(orientation: ${orientation})`;
  link.href = canvas.toDataURL();
  document.head.appendChild(link);
};
