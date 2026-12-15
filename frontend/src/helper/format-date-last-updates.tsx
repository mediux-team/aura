import { makePlural } from "@/helper/make_plural";

import type { DateFormat, TimeFormat } from "@/types/config/config";

export const formatLastUpdatedDate = (lastUpdateString: string, dateCreatedString: string) => {
  try {
    if (!lastUpdateString && !dateCreatedString) {
      return "Invalid Date";
    }
    let useDateString = lastUpdateString;
    if (lastUpdateString === "0001-01-01T00:00:00Z") {
      useDateString = dateCreatedString;
    }
    const date = new Date(useDateString);
    if (isNaN(date.getTime())) throw new Error();

    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffDays = Math.floor(diffMs / (1000 * 60 * 60 * 24));
    const diffWeeks = Math.floor(diffDays / 7);
    const diffMonths = Math.floor(diffDays / 30);
    const diffYears = Math.floor(diffDays / 365);

    if (diffYears >= 1) {
      return `Over ${diffYears} ${makePlural(diffYears, "year")} ago`;
    } else if (diffMonths >= 1) {
      return `${diffMonths} ${makePlural(diffMonths, "month")} ago`;
    } else if (diffWeeks >= 1) {
      return `${diffWeeks} ${makePlural(diffWeeks, "week")} ago`;
    } else if (diffDays >= 1) {
      return `${diffDays} ${makePlural(diffDays, "day")} ago`;
    } else {
      const diffHours = Math.floor(diffMs / (1000 * 60 * 60));
      const diffMinutes = Math.floor(diffMs / (1000 * 60));
      if (diffHours >= 1) {
        return `${diffHours} ${makePlural(diffHours, "hour")} ago`;
      } else if (diffMinutes < 5) {
        return "Just a moment ago";
      } else {
        return `${diffMinutes} ${makePlural(diffMinutes, "minute")} ago`;
      }
    }
  } catch {
    return "Invalid Date";
  }
};

const TIME_ZONE_KEY = "aura-server-time-zone";

// isTimeZone reports whether the browser knows the time zone
const isTimeZone = (timeZone: string) => {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone });
    return true;
  } catch {
    return false;
  }
};

// The last server time zone seen, so dates are right before the config status loads
let serverTimeZone: string | undefined = (() => {
  try {
    const saved = localStorage.getItem(TIME_ZONE_KEY);
    return saved && isTimeZone(saved) ? saved : undefined;
  } catch {
    return undefined;
  }
})();

// setServerTimeZone sets the time zone dates are shown in, the browser's when it's empty
export const setServerTimeZone = (timeZone: string | undefined) => {
  const next = timeZone && isTimeZone(timeZone) ? timeZone : undefined;
  if (next === serverTimeZone) return;
  serverTimeZone = next;
  try {
    if (next) localStorage.setItem(TIME_ZONE_KEY, next);
    else localStorage.removeItem(TIME_ZONE_KEY);
  } catch {
    // Without localStorage, it's set again when the config status loads
  }
};

// How dates and times are shown, from the User Preferences
let dateFormat: DateFormat = "auto";
let timeFormat: TimeFormat = "auto";

// setDateTimeFormats sets how dates and times are shown
export const setDateTimeFormats = (date: DateFormat | undefined, time: TimeFormat | undefined) => {
  dateFormat = date ?? "auto";
  timeFormat = time ?? "auto";
};

// Whether the browser shows 12-hour times
const browserUses12Hours = () => {
  const cycle = new Intl.DateTimeFormat(undefined, { hour: "numeric" }).resolvedOptions().hourCycle;
  return cycle === "h11" || cycle === "h12";
};
const uses12Hours = (time: TimeFormat) => (time === "auto" ? browserUses12Hours() : time === "12h");

// The day of a date, like 12/31/2026, 31/12/2026 or 2026-12-31, in the server's time zone
const formatDay = (date: Date, format: DateFormat, timeZone = serverTimeZone) => {
  if (format === "ymd") {
    const parts = new Intl.DateTimeFormat("en-US", {
      timeZone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).formatToParts(date);
    const part = (type: string) => parts.find((p) => p.type === type)?.value ?? "";
    return `${part("year")}-${part("month")}-${part("day")}`;
  }
  const locale = format === "mdy" ? "en-US" : format === "dmy" ? "en-GB" : undefined;
  return date.toLocaleDateString(locale, { timeZone });
};

// The time of a date, like 1:00:07 PM or 13:00:07, in the server's time zone
const formatTime = (date: Date, time: TimeFormat, options: Intl.DateTimeFormatOptions, timeZone = serverTimeZone) =>
  uses12Hours(time)
    ? date.toLocaleTimeString("en-US", { timeZone, hour12: true, ...options })
    : date.toLocaleTimeString("en-GB", { timeZone, hourCycle: "h23", ...options });

// The locale for dates with the month's name, like Dec 31, 2026 or 31 Dec 2026
export const monthNameLocale = () => (dateFormat === "mdy" ? "en-US" : dateFormat === "dmy" ? "en-GB" : undefined);

// A date like 12/31/2026 at 1:00:07 PM in the server's time zone, empty when there's no date.
// date and time are the formats to use, the User Preferences' when they aren't given.
export const formatDateAndTime = (
  value: string | number | Date | undefined | null,
  date: DateFormat = dateFormat,
  time: TimeFormat = timeFormat
) => {
  if (!value) return "";
  const when = new Date(value);
  if (isNaN(when.getTime()) || when.getTime() <= 0) return "";
  return `${formatDay(when, date)} at ${formatTime(when, time, { hour: "numeric", minute: "2-digit", second: "2-digit" })}`;
};

// A date without the seconds, like 12/31/2026 1:00 PM, or 12/31/2026 at 1:00 PM with " at " between them
export const formatShortDateAndTime = (value: string | number | Date | undefined | null, between = " ") => {
  if (!value) return "";
  const when = new Date(value);
  if (isNaN(when.getTime()) || when.getTime() <= 0) return "";
  return `${formatDay(when, dateFormat)}${between}${formatTime(when, timeFormat, { hour: "numeric", minute: "2-digit" })}`;
};

// The server's dates in text, like 2026-12-31 13:00:07 in Auto Download reasons
const SERVER_DATE = /\b(\d{4})-(\d{2})-(\d{2}) (\d{2}):(\d{2}):(\d{2})\b/g;

// localizeServerDates shows the server's dates in text in your date and time format. They're already in the server's time zone.
export const localizeServerDates = (text: string) =>
  text.replace(SERVER_DATE, (_match, year, month, day, hour, minute, second) => {
    const when = new Date(Date.UTC(+year, +month - 1, +day, +hour, +minute, +second));
    const time = formatTime(when, timeFormat, { hour: "numeric", minute: "2-digit", second: "2-digit" }, "UTC");
    return `${formatDay(when, dateFormat, "UTC")} at ${time}`;
  });

// A short time since the date, like "just now", "5m ago", "3h ago" or "2d ago"
export const formatTimeAgo = (value: string | number | Date, now = Date.now()) => {
  const seconds = Math.max(0, Math.round((now - new Date(value).getTime()) / 1000));
  if (seconds < 45) return "just now";
  if (seconds < 3600) return `${Math.max(1, Math.round(seconds / 60))}m ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h ago`;
  return `${Math.floor(seconds / 86400)}d ago`;
};

// The day of a date in the server's time zone, to compare days
const serverDay = (date: Date) => date.toLocaleDateString("en-US", { timeZone: serverTimeZone });

// The hour a date is in, like "Today · 11 PM", "Yesterday · 15:00" or "12/11/2026 · 9 AM", in the server's time zone
export const formatHourHeading = (value: string | number | Date, now = new Date()) => {
  const date = new Date(value);
  const hour = uses12Hours(timeFormat)
    ? date.toLocaleTimeString("en-US", { timeZone: serverTimeZone, hour: "numeric", hour12: true })
    : date.toLocaleTimeString("en-GB", {
        timeZone: serverTimeZone,
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      });
  const day = serverDay(date);
  const yesterday = new Date(now.getTime() - 86_400_000);
  const dayLabel =
    day === serverDay(now) ? "Today" : day === serverDay(yesterday) ? "Yesterday" : formatDay(date, dateFormat);
  return `${dayLabel} · ${hour}`;
};
