// The color as hex, since iOS doesn't read every CSS color
const toHex = (color: string) => {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 1;
  const context = canvas.getContext("2d");
  if (!context) return "";
  context.fillStyle = color;
  context.fillRect(0, 0, 1, 1);
  const [r, g, b] = context.getImageData(0, 0, 1, 1).data;
  return `#${[r, g, b].map((v) => v.toString(16).padStart(2, "0")).join("")}`;
};

// syncThemeColor sets the browser's theme color, which colors the top bar on an iPhone, to the page background.
// The tag is replaced, not changed, as iOS can miss a change to it.
const syncThemeColor = () => {
  const hex = toHex(getComputedStyle(document.body).backgroundColor);
  const current = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (!hex || current?.content === hex) return;
  const tag = document.createElement("meta");
  tag.name = "theme-color";
  tag.content = hex;
  current?.remove();
  document.head.appendChild(tag);
};

// watchThemeColor keeps the theme color in step with the page background, which changes with the theme colors.
// The background fades, so it's read again when data-theme-fade goes.
export function watchThemeColor() {
  syncThemeColor();
  new MutationObserver(syncThemeColor).observe(document.documentElement, {
    attributes: true,
    attributeFilter: ["style", "data-theme-fade"],
  });
}
