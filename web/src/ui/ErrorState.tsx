import { CircleAlert, RotateCw } from "lucide-react";
import { de } from "../i18n/de";
import { Button } from "./Button";

export function ErrorState({ message, onRetry }: { message?: string; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 px-4 py-10 text-center">
      <CircleAlert className="size-8 text-danger" aria-hidden />
      <p className="font-semibold">{de.errors.loadFailed}</p>
      {message && <p className="text-sm text-muted">{message}</p>}
      {onRetry && (
        <Button variant="secondary" size="sm" onClick={onRetry}>
          <RotateCw /> {de.common.retry}
        </Button>
      )}
    </div>
  );
}
