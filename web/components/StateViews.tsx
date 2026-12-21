import Link from "next/link";
import { EmptyArt } from "./Art";

/** Placeholder lines while a page loads. */
export function Loading({ label }: { label: string }) {
  return (
    <div role="status" aria-live="polite">
      <span className="sr-only">{label}</span>
      <div className="skeleton" aria-hidden="true">
        <span style={{ width: "46%" }} />
        <span style={{ width: "86%" }} />
        <span style={{ width: "72%" }} />
        <span style={{ width: "80%" }} />
      </div>
    </div>
  );
}

/** An error the person can act on: say what happened, offer to try again. */
export function ErrorBox({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="errorbox" role="alert">
      <EmptyArt className="empty-art" />
      <p>{message}</p>
      <div className="actions">
        {onRetry && (
          <button className="btn" onClick={onRetry}>
            다시 시도
          </button>
        )}
        <Link className="btn ghost" href="/">
          처음으로
        </Link>
      </div>
    </div>
  );
}
