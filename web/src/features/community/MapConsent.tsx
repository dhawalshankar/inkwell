import { MapPin } from "lucide-react";
import { lazy, Suspense, useState } from "react";
import { de } from "../../i18n/de";
import { Button, Skeleton } from "../../ui";
import type { MapStore } from "./StoreMap";

const t = de.community.map;

const StoreMap = lazy(() => import("./StoreMap"));

// Asked once per visit: the answer lives only in memory, never in storage.
let consented = false;

// MapConsent shows a placeholder until the visitor asks for the map: nothing
// is requested from OpenStreetMap before that (DSGVO).
export function MapConsent({ stores }: { stores: MapStore[] }) {
  const [on, setOn] = useState(consented);
  if (stores.length === 0) return <p className="text-sm text-muted">{t.noPositions}</p>;
  if (!on) {
    return (
      <div className="frame flex h-96 flex-col items-center justify-center gap-4 bg-surface px-6 text-center">
        <MapPin aria-hidden className="size-10 text-muted" />
        <p className="max-w-md text-sm text-muted">{t.consent}</p>
        <Button
          onClick={() => {
            consented = true;
            setOn(true);
          }}
        >
          {t.load}
        </Button>
      </div>
    );
  }
  return (
    <Suspense fallback={<Skeleton className="h-96 w-full" />}>
      <StoreMap stores={stores} />
    </Suspense>
  );
}
