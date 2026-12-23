import { createRoot } from "react-dom/client";
import { RouterProvider, createBrowserRouter } from "react-router";

import { addLaunchImage } from "@/vite/launch-image";
import { glidePosters, pickColorsOnHover } from "@/vite/poster-glide";
import { preloadPages } from "@/vite/preload-pages";
import { routes } from "@/vite/routes";
import { rememberScroll } from "@/vite/scroll-memory";
import { tiltCards } from "@/vite/tilt-cards";

import { watchThemeColor } from "@/lib/theme-color";

import "../app/globals.css";
import "./fonts.css";

// The web UI, served by aura with the API
const router = createBrowserRouter(routes);
rememberScroll(router);
glidePosters(router);
pickColorsOnHover();
tiltCards();
preloadPages(router);
watchThemeColor();
addLaunchImage();

const root = document.getElementById("root");
if (root) {
  createRoot(root).render(<RouterProvider router={router} />);
}
