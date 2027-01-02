"use client";

import { useState } from "react";
import { Contrast, Moon, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import { THEMES, themeCookieString, type Theme } from "@/lib/theme";

const ICONS: Record<Theme, typeof Sun> = { system: Contrast, light: Sun, dark: Moon };

/**
 * 外观开关：点了当场换，选择写进 cookie，之后由服务端直接画对。侧栏里只有图标，「我的」里带字（named）。
 * 颜色全由 <html data-theme> 定，所以不用重新取页面。
 */
export function ThemeSwitch({ theme, named = false }: { theme: Theme; named?: boolean }) {
  const t = useTranslations("me");
  const [chosen, setChosen] = useState(theme);

  const choose = (next: Theme) => {
    document.cookie = themeCookieString(next, location.protocol === "https:");
    document.documentElement.dataset.theme = next;
    setChosen(next);
  };

  return (
    <div className="segments" role="group" aria-label={t("themeTitle")}>
      {THEMES.map((option) => {
        const Icon = ICONS[option];
        const name = t(`theme_${option}`);
        return (
          <button key={option} type="button" title={named ? undefined : name} aria-label={named ? undefined : name} aria-pressed={chosen === option} onClick={() => choose(option)}>
            <Icon size={16} strokeWidth={1.8} aria-hidden />{named && name}
          </button>
        );
      })}
    </div>
  );
}
