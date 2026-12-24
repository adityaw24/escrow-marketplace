"use client";

import { MoonIcon, SunIcon } from "./icons";

/** Flips between light and dark and remembers the choice; the first visit follows the OS. */
function toggleTheme() {
  const root = document.documentElement;
  const current =
    root.getAttribute("data-theme") ?? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
  const next = current === "dark" ? "light" : "dark";
  root.setAttribute("data-theme", next);
  try {
    localStorage.setItem("theme", next);
  } catch {}
}

export function ThemeToggle() {
  return (
    <button
      type="button"
      onClick={toggleTheme}
      aria-label="Switch between light and dark mode"
      title="Light / dark mode"
      className="grid size-10 shrink-0 place-items-center rounded-xl border border-line bg-surface/70 text-muted transition-colors hover:border-brand/40 hover:text-brand-text"
    >
      {/* Both icons render; CSS shows the right one, so there is no flash or hydration mismatch. */}
      <SunIcon size={17} className="hidden dark:block" />
      <MoonIcon size={17} className="dark:hidden" />
    </button>
  );
}
