"use client";

import { useCallback, useEffect, useState } from "react";
import { isRetryable } from "./api";

type State<T> = { data?: T; error?: string; retryable?: boolean };

/**
 * Runs load() whenever key changes and again when retry() is called. The key
 * decides what is loaded, so it must change with anything load() reads.
 * retryable says whether trying again can help (network or server trouble).
 */
export function useLoad<T>(load: () => Promise<T>, key: string) {
  const [state, setState] = useState<State<T>>({});
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let alive = true;
    setState({});
    load()
      .then((data) => alive && setState({ data }))
      .catch((e: Error) => alive && setState({ error: e.message, retryable: isRetryable(e) }));
    return () => {
      alive = false;
    };
    // load is rebuilt on every render; key and attempt say when to run again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  return { ...state, retry };
}
