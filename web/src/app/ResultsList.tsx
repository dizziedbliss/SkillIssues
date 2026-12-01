import type { ReactNode } from "react";
import { useT } from "../i18n";
import { useDelayed } from "./useDelayed";
import s from "./ResultsList.module.css";

/** A load quicker than this shows no indicator. */
const INDICATOR_AFTER_MS = 300;
/** Placeholder cards shown while a new list loads. */
const PLACEHOLDERS = 4;

export type Waiting = "first" | "list" | "page" | null;

/**
 * What a list is waiting for, from its query under keepPreviousData: `same`
 * says whether the data standing in answers the same search and filters.
 */
export function waitingFor(query: { isPending: boolean; isPlaceholderData: boolean }, same: boolean): Waiting {
  if (query.isPending) return "first";
  if (!query.isPlaceholderData) return null;
  return same ? "page" : "list";
}

/**
 * A list of issue cards while it loads. `waiting` is what is on the way:
 * "first", nothing to show yet; "list", other filters, a search or a sort,
 * where the old cards answer another question and give way to placeholders;
 * "page", another page of the same list, where they stay, dimmed, under a
 * moving line. null shows the cards as they are.
 */
export function ResultsList({ waiting, children }: { waiting: Waiting; children?: ReactNode }) {
  const t = useT();
  const slow = useDelayed(waiting === "list" || waiting === "page", INDICATOR_AFTER_MS);
  const placeholders = waiting === "first" || (waiting === "list" && slow);

  return (
    <>
      {waiting === "page" && slow && <div className={s.progress} aria-hidden="true" data-ui="loading-line" />}
      <p className="visually-hidden" role="status">{placeholders || slow ? t("explore.loading") : ""}</p>
      {placeholders ? (
        <div aria-hidden="true" data-ui="loading-cards">
          {Array.from({ length: PLACEHOLDERS }, (_, i) => (
            <div key={i} className={s.card}>
              <span className={`${s.bar} ${s.title}`} />
              <span className={`${s.bar} ${s.repo}`} />
              <span className={`${s.bar} ${s.chips}`} />
            </div>
          ))}
        </div>
      ) : (
        <div className={waiting ? s.stale : undefined} aria-busy={waiting !== null}>{children}</div>
      )}
    </>
  );
}
