/** How the colours are chosen: follow the device, or force one. */
export type Theme = "system" | "light" | "dark";

export const THEME_KEY = "picklist-theme";

export const THEME_LABEL: Record<Theme, string> = { system: "자동", light: "라이트", dark: "다크" };

/** Only a stored "light" or "dark" is a choice; anything else means follow the device. */
export function parseTheme(raw: string | null): Theme {
  return raw === "light" || raw === "dark" ? raw : "system";
}

/** The button cycles through the three: auto, dark, light, auto. */
export function nextTheme(current: Theme): Theme {
  return current === "system" ? "dark" : current === "dark" ? "light" : "system";
}

/**
 * Runs in <head> before the page is drawn, so a stored choice is applied
 * without a flash of the other theme. It must match parseTheme and THEME_KEY.
 */
export const themeInitScript = `(function(){try{var t=localStorage.getItem(${JSON.stringify(THEME_KEY)});if(t==="light"||t==="dark")document.documentElement.dataset.theme=t}catch(e){}})()`;
