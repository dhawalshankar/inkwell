import { Copy } from "lucide-react";
import type { RoomView } from "../../api/room";
import { de } from "../../i18n/de";
import { Button, useToast } from "../../ui";
import { RoomPanel } from "./parts";

const t = de.room.links;

// roomLinks are the addresses a judge hands out when something doesn't work:
// where each manager uploads decks, the public live view, and the timer as
// OBS browser sources. None of them carries a secret.
export function roomLinks(view: RoomView, origin: string) {
  const deck = (slug: string) => `${origin}/manager/decks/${view.matchId}?team=${encodeURIComponent(slug)}`;
  return [
    { label: t.decks(view.teams.a.name), url: deck(view.teams.a.slug) },
    { label: t.decks(view.teams.b.name), url: deck(view.teams.b.slug) },
    { label: t.live, url: `${origin}/match/${view.matchId}` },
    { label: t.timer, url: `${origin}/overlay/timer?match=${view.matchId}` },
    { label: t.timerNumber, url: `${origin}/overlay/timer-zahl?match=${view.matchId}` },
  ];
}

export function RoomLinks({ view }: { view: RoomView }) {
  const toast = useToast();
  const copy = (url: string) =>
    void navigator.clipboard
      ?.writeText(url)
      .then(() => toast({ title: t.copied, tone: "success" }))
      .catch(() => undefined);
  return (
    <RoomPanel title={t.title}>
      <p className="text-sm text-muted">{t.intro}</p>
      <ul className="flex flex-col divide-y divide-border">
        {roomLinks(view, window.location.origin).map((link) => (
          <li key={link.url} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2 first:pt-0 last:pb-0">
            <div className="min-w-0 flex-1 basis-64">
              <p className="text-sm font-medium">{link.label}</p>
              <p className="text-xs break-all text-muted">{link.url}</p>
            </div>
            <Button variant="secondary" size="sm" aria-label={t.copyLabel(link.label)} onClick={() => copy(link.url)}>
              <Copy />
              {t.copy}
            </Button>
          </li>
        ))}
      </ul>
    </RoomPanel>
  );
}
