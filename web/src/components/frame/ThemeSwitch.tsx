"use client";

import { useState } from "react";
import { Contrast, Moon, Sun } from "lucide-react";
import { useTranslations } from "next-intl";
import { THEMES, themeCookieString, type Theme } from "@/lib/theme";

const ICONS: Record<Theme, typeof Sun> = { system: Contrast, light: Sun, dark: Moon };

/**
 * 侧栏里的外观开关：点了当场换，选择写进 cookie，之后由服务端直接画对。
 * 颜色全由 <html data-theme> 定，所以不用重新取页面。手机上在设置里换。
 */
export function ThemeSwitch({ theme }: { theme: Theme }) {
  const t = useTranslations("settings");
  const [chosen, setChosen] = useState(theme);

  const choose = (next: Theme) => {
    document.cookie = themeCookieString(next, location.protocol === "https:");
    document.documentElement.dataset.theme = next;
    setChosen(next);
  };

  return (
    <div className="theme-switch" role="group" aria-label={t("themeTitle")}>
      {THEMES.map((option) => {
        const Icon = ICONS[option];
        const name = t(`theme_${option}`);
        return (
          <button key={option} type="button" title={name} aria-label={name} aria-pressed={chosen === option} onClick={() => choose(option)}>
            <Icon size={16} strokeWidth={1.8} aria-hidden />
          </button>
        );
      })}
    </div>
  );
}
