/**
 * Remembers answers in memory so that going back to a page, or searching the
 * same words again, does not wait for the network. The data changes once a
 * week, so a few minutes is safe; the server says the same with its headers,
 * and this only saves the trip.
 */
export class AnswerCache {
  private entries = new Map<string, { until: number; value: Promise<unknown> }>();

  constructor(private now: () => number = Date.now) {}

  /**
   * Returns the remembered answer for key, or runs load() and remembers it for
   * ttlMs (decided from the answer, so a partial answer can be kept for less).
   * Two callers asking at once share one request. A failure is never kept, so
   * trying again really tries again.
   */
  get<T>(key: string, load: () => Promise<T>, ttlMs: (answer: T) => number): Promise<T> {
    const hit = this.entries.get(key);
    if (hit && hit.until > this.now()) return hit.value as Promise<T>;

    // While the request is running, others share it; the real expiry is set when it ends.
    const value = load();
    this.entries.set(key, { until: Number.POSITIVE_INFINITY, value });
    value.then(
      (answer) => {
        if (this.entries.get(key)?.value === value) this.entries.set(key, { until: this.now() + ttlMs(answer), value });
      },
      () => {
        if (this.entries.get(key)?.value === value) this.entries.delete(key);
      },
    );
    return value;
  }

  /** Drops one remembered answer, for "try again" on something that was only partly there. */
  forget(key: string) {
    this.entries.delete(key);
  }

  clear() {
    this.entries.clear();
  }
}
