import { useEffect, useState } from "react";
import { SiteLink } from "./SiteLink";
import type { Issue } from "@skillissues/client";
import { useT } from "../i18n";
import s from "./DesktopButton.module.css";

/** How long the desktop app has to take over before we offer the other ways. */
const WAIT_MS = 1500;

/**
 * Opens the issue in the desktop app through its skillissues:// link. A
 * browser never says whether an app took the link. Losing focus doesn't tell
 * either: the system's "no app can open this" dialog takes it too. So after
 * WAIT_MS the download is always offered, unless the page itself was hidden.
 */
export function DesktopButton({ issue, className }: { issue: Issue; className?: string }) {
  const t = useT();
  const [state, setState] = useState<"idle" | "opening" | "help">("idle");

  useEffect(() => {
    if (state === "idle") return;
    const gone = () => {
      if (document.visibilityState === "hidden") setState("idle");
    };
    document.addEventListener("visibilitychange", gone);
    const timer = state === "opening" ? window.setTimeout(() => setState("help"), WAIT_MS) : undefined;
    return () => {
      document.removeEventListener("visibilitychange", gone);
      window.clearTimeout(timer);
    };
  }, [state]);

  function open() {
    setState("opening");
    const q = new URLSearchParams({ repo: issue.repository, number: String(issue.number) });
    window.location.href = `skillissues://issue/${issue.id}?${q.toString()}`;
  }

  return (
    <span className={s.wrap}>
      <button type="button" className={className} onClick={open}>
        {t("issue.desktop")}
      </button>
      {/* Always mounted, so screen readers hear what appears in it. */}
      <span className={state === "idle" ? undefined : s.fallback} role="status">
        {state !== "idle" && (
          <>
            {state === "opening" ? (
              <span>{t("desktop.opening")}</span>
            ) : (
              <>
                <strong>{t("desktop.notOpened")}</strong>
                <span>{t("desktop.what")}</span>
                <SiteLink to="/download">{t("desktop.download")}</SiteLink>
                <a href={issue.url} target="_blank" rel="noreferrer">{t("desktop.github")}</a>
              </>
            )}
            <button type="button" className={s.dismiss} onClick={() => setState("idle")} aria-label={t("auth.dismiss")}>
              x
            </button>
          </>
        )}
      </span>
    </span>
  );
}
