// @ts-check
import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";

// The site is served from https://mediux-team.github.io/aura
export default defineConfig({
  site: "https://mediux-team.github.io",
  base: "/aura",
  integrations: [
    starlight({
      title: "aura",
      description: "Browse, preview and apply MediUX image sets to your Plex, Emby, Jellyfin, Silo and Tofa libraries.",
      logo: {
        light: "./src/assets/aura-logo-light.svg",
        dark: "./src/assets/aura-logo-dark.svg",
        replacesTitle: true,
      },
      favicon: "/favicon.svg",
      social: [
        { icon: "github", label: "GitHub", href: "https://github.com/mediux-team/aura" },
        { icon: "discord", label: "Discord", href: "https://discord.gg/YAKzwKPwyw" },
      ],
      editLink: { baseUrl: "https://github.com/mediux-team/aura/edit/master/docs/" },
      customCss: ["./src/styles/aura.css"],
      // Each group lists the pages in its folder, ordered by sidebar.order in each page
      sidebar: [
        { label: "Overview", link: "/" },
        { label: "Installation", items: [{ autogenerate: { directory: "installation" } }] },
        { label: "How to Use", items: [{ autogenerate: { directory: "how-to-use" } }] },
        { label: "Settings", items: [{ autogenerate: { directory: "settings" } }] },
        {
          label: "Reference",
          items: [
            { label: "Config File & Environment Variables", link: "/config/" },
            { label: "Using aura with Kometa", link: "/kometa/" },
            { label: "Sonarr Webhook Integration", link: "/sonarr-webhook-integration/" },
            { label: "Radarr Webhook Integration", link: "/radarr-webhook-integration/" },
          ],
        },
        {
          // Newest release first
          label: "API Changes",
          items: [
            { label: "Overview", link: "/api-changes/" },
            { label: "v1.4.7", link: "/api-changes/v1-4-7/" },
            { label: "v1.4.6", link: "/api-changes/v1-4-6/" },
            { label: "v1.4.5", link: "/api-changes/v1-4-5/" },
            { label: "v1.4.4", link: "/api-changes/v1-4-4/" },
            { label: "v1.4.0", link: "/api-changes/v1-4-0/" },
            { label: "v1.3.2", link: "/api-changes/v1-3-2/" },
            { label: "v1.3.1", link: "/api-changes/v1-3-1/" },
            { label: "v1.3.0", link: "/api-changes/v1-3-0/" },
          ],
        },
      ],
    }),
  ],
});
