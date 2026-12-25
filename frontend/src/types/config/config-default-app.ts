import type { AppConfig } from "@/types/config/config";
import { DOWNLOAD_DEFAULT_TYPE_OPTIONS } from "@/types/ui-options";

// Central default
export const defaultAppConfig = (): AppConfig =>
  ({
    auth: {
      enabled: false,
      password_enabled: true,
      password: "",
      oidc: {
        enabled: false,
        issuer_url: "",
        client_id: "",
        client_secret: "",
        redirect_urls: [],
        allowed_emails: [],
        allowed_domains: [],
      },
      session_cookie_secure: "auto",
      trust_proxy_for_cookie_secure: false,
      allowed_origins: [],
    },
    logging: {
      level: "",
      file: "",
      keep_days: 7,
      keep_files: 7,
    },
    media_server: {
      type: "",
      url: "",
      api_token: "",
      libraries: [],
      user_id: "",
    },
    mediux: {
      download_quality: "",
    },
    jobs: {
      auto_download: { enabled: false, cron: "0 0 * * *" },
      refresh_media_items_and_collections: { enabled: true, cron: "0 4 * * *" },
      check_for_media_item_changes: { enabled: true, cron: "0 */6 * * *" },
      handle_temp_ignored_items: { enabled: true, cron: "0 */6 * * *" },
      refresh_mediux_creators: { enabled: true, cron: "0 23 * * *" },
      backup_database: { enabled: true, cron: "0 3 * * *" },
      upgrade_saved_sets: { enabled: true, cron: "0 4 * * *" },
      check_mediux_for_updated_sets: { enabled: true, cron: "0 * * * *" },
      keep_mediux_signed_in: { enabled: true, cron: "0 * * * *" },
      check_for_changed_images: { enabled: true, cron: "0 3 * * *" },
    },
    backups: {
      keep: 7,
    },
    images: {
      cache_images: { enabled: false },
      save_images_locally: {
        enabled: false,
        path: "",
      },
    },
    tmdb: {
      api_token: "",
    },
    labels_and_tags: {
      applications: [],
    },
    notifications: {
      enabled: false,
      providers: [],
      // The built-in templates come from aura's backend
      templates: {},
      footer: "{{AppName}} {{AppVersion}} • {{Library}} | {{DateTime}}",
    },
    sonarr_radarr: {
      applications: [{ type: "", library: "", url: "", api_token: "" }],
    },
    user_preferences: {
      download_defaults: DOWNLOAD_DEFAULT_TYPE_OPTIONS.map((option) => option.value),
      show_only_download_defaults: false,
      show_date_modified: false,
      show_image_name: false,
      rotate_search_hints: true,
      default_auto_add_new_collection_items: false,
      default_auto_upgrade: true,
      default_collection_auto_download: true,
      default_add_to_db_only: false,
      auto_download_new_items: false,
      auto_upgrade_sets: false,
      upgrade_adds_download_defaults: true,
      favorite_creators: [],
      page_views: {},
      simultaneous_downloads: 3,
      home_page: "dashboard",
      date_format: "auto",
      time_format: "auto",
      apply_images: true,
      strip_collection_suffix: false,
      remove_missing_saved_items_after_days: 0,
    },
  }) satisfies AppConfig;
