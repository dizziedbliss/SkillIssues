import { useEffect, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { Issue, IssueFilters } from "@skillissues/client";
import { api } from "../../lib/api";
import { waitingFor } from "../ResultsList";
import { placeFor, rememberPlace } from "./where";

/** Issues on one page of Explore. */
export const PAGE_SIZE = 20;
/** Requests to make for one page before showing what was found. */
const MAX_REQUESTS = 5;

interface Page {
  issues: Issue[];
  /** Whether there is a page after this one. */
  more: boolean;
  /** Browsing: the cursor of the next page. */
  next: string | null;
  /** The search and filters it answers. */
  key: string;
}

/**
 * One browse page. A short page with a cursor isn't the end: the server
 * stopped looking to answer quickly. Read on until the page is full, the
 * cursor runs out, or MAX_REQUESTS have gone.
 */
async function browsePage(filters: IssueFilters, cursor: string, signal: AbortSignal): Promise<Omit<Page, "key">> {
  const issues: Issue[] = [];
  let next: string | null = cursor;
  for (let i = 0; i < MAX_REQUESTS && next !== null && issues.length < PAGE_SIZE; i++) {
    const page = await api.browse({ ...filters, limit: PAGE_SIZE }, next, { signal });
    issues.push(...page.issues);
    next = page.next_cursor;
  }
  return { issues, more: next !== null, next };
}

/**
 * Explore's pages. Browsing pages forward on cursors and remembers the ones
 * seen, so the pager can go back to any of them (a shuffled feed has no
 * page 7 to jump to). A search pages by number. Changing `key` (the search
 * and filters) starts again from page one.
 */
export function useCatalog(key: string, search: string, filters: IssueFilters | null) {
  // furthest: the deepest page reached, so the pager keeps offering it.
  // Coming back to the same filters opens the page that was open.
  const start = (k: string) => ({ key: k, ...(placeFor(k) ?? { cursors: [""], index: 0, furthest: 0 }) });
  const [state, setState] = useState(() => start(key));
  if (state.key !== key) setState(start(key));
  useEffect(() => {
    rememberPlace(state.key, { cursors: state.cursors, index: state.index, furthest: state.furthest });
  }, [state]);
  const index = state.key === key ? state.index : 0;
  const cursor = state.key === key ? state.cursors[index]! : "";

  const query = useQuery({
    queryKey: search ? ["search", search, filters, index] : ["browse", filters, cursor],
    queryFn: async ({ signal }): Promise<Page> => {
      if (!search) return { ...(await browsePage(filters!, cursor, signal)), key };
      // A search keeps its match order unless Easiest or Newest was chosen.
      const sort = filters!.sort === "easiest" || filters!.sort === "newest" ? filters!.sort : undefined;
      const issues = await api.search(search, { ...filters, sort, limit: PAGE_SIZE, page: index + 1 }, { signal });
      return { issues, more: issues.length === PAGE_SIZE, next: null, key };
    },
    enabled: filters !== null,
    placeholderData: keepPreviousData,
  });

  // Remember where the next page starts.
  const data = query.data;
  useEffect(() => {
    if (search || !data?.more || query.isPlaceholderData) return;
    setState((s) => {
      if (s.key !== key || s.cursors.length > s.index + 1) return s;
      return { ...s, cursors: [...s.cursors, data.next ?? ""] };
    });
  }, [data, key, search, query.isPlaceholderData]);

  const seen = state.key === key ? state.cursors.length : 1;
  // No filters yet (the profile is still loading) is a first load too.
  const waiting = filters === null ? "first" : waitingFor(query, data?.key === key);
  return {
    ...query,
    waiting,
    index,
    /** Pages that can be opened: those seen, and the next one. */
    pages: search ? Math.max(state.key === key ? state.furthest : 0, index) + (data?.more ? 2 : 1) : seen,
    hasNext: !!data?.more && !query.isPlaceholderData,
    go: (i: number) => setState((s) => (s.key === key ? { ...s, index: i, furthest: Math.max(s.furthest, i) } : s)),
  };
}
