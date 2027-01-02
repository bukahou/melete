/**
 * 与语言相关的格式化。
 *
 * ⚠️ 这里【不再】导出 MODE_LABEL —— 学习模式的显示名已进 messages（`mode.*`），
 * 由 useTranslations/getTranslations 取。⛔ 别再在代码里放中文常量表：
 * 那正是「加一种语言就要满仓库找字符串」的来源。
 */

/**
 * 相对时间。用 Intl.RelativeTimeFormat，⛔ 不自己拼「分钟前」——
 * 日语的「3分前」没有空格、复数规则也与中文不同，手拼必然出错。
 */
export function timeAgo(iso: string | undefined, locale: string): string {
  if (!iso) return "";
  const sec = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  if (sec < 3600) return rtf.format(-Math.max(1, Math.round(sec / 60)), "minute");
  if (sec < 86400) return rtf.format(-Math.round(sec / 3600), "hour");
  if (sec < 86400 * 7) return rtf.format(-Math.round(sec / 86400), "day");
  return new Date(iso).toLocaleDateString(locale, { month: "numeric", day: "numeric" });
}

/** 绝对日期时间，跟随界面语言。 */
export function dateTime(iso: string | undefined, locale: string): string {
  if (!iso) return "";
  return new Date(iso).toLocaleString(locale, { dateStyle: "medium", timeStyle: "short" });
}

/** 一个日历日（契约里的 date，如 2026-12-03）写成「12月3日」。日期已经按学习用的时区切好，⛔ 不再按浏览器的时区换算。 */
export function dayLabel(date: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { month: "long", day: "numeric", timeZone: "UTC" }).format(new Date(`${date}T00:00:00Z`));
}

/** 带年份的日历日：「2026年12月31日」。 */
export function longDate(date: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: "long", timeZone: "UTC" }).format(new Date(`${date}T00:00:00Z`));
}

const YEAR_AFTER_DAYS = 270;

/** 最近的一个时刻：今天、昨天带上几点几分，再早只写月日，隔了大半年的才带上年份。按运行环境的时区。 */
export function recentTime(at: Date, now: Date, locale: string): string {
  const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((midnight(now) - midnight(at)) / 86_400_000);
  if (days === 0 || days === 1) {
    const day = new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(-days, "day");
    return `${day} ${at.toLocaleTimeString(locale, { hour: "numeric", minute: "2-digit" })}`;
  }
  return at.toLocaleDateString(locale, { year: days < YEAR_AFTER_DAYS ? undefined : "numeric", month: "long", day: "numeric" });
}
