import { ArrowLeft, Copy, FileDown } from "lucide-react";
import { useState } from "react";
import { Link, useParams } from "react-router";
import { ApiError } from "../api/client";
import { deckText, useDeck, type DeckCard, type DeckDetail, type DeckGroup } from "../api/decks";
import { InkIcon, InkPair, type Ink } from "../features/InkPair";
import { PlayerLink, TeamLink } from "../features/NameLink";
import { TeamCrest } from "../features/TeamCrest";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { useTitle } from "../lib/useTitle";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, EmptyState, ErrorState, Skeleton, StatTile, Tabs, TabsContent, TabsList, TabsTrigger, Tooltip, useToast } from "../ui";

const t = de.deck;

function BackLink() {
  return (
    <Link to="/decklisten" className="mb-4 inline-flex items-center gap-1 text-sm">
      <ArrowLeft className="size-4" /> {t.back}
    </Link>
  );
}

const typeLabel = (type: string) => t.types[type] ?? type;

function deckTitle(d: DeckDetail) {
  return d.deckName ?? t.titleOf(d.player);
}

function Header({ d }: { d: DeckDetail }) {
  const toast = useToast();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(deckText(d));
      toast({ title: t.copied, description: t.copiedHint, tone: "success" });
    } catch {
      toast({ title: t.copyFailed, tone: "danger" });
    }
  };
  return (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-3xl break-words sm:text-4xl">{deckTitle(d)}</h1>
        <InkPair combo={d.ink} className="mt-2 text-sm" />
        <p className="mt-3 flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-muted">
          <span>{t.playedBy}</span>
          <PlayerLink slug={d.playerSlug} className="font-medium text-text">
            {d.player}
          </PlayerLink>
          <span aria-hidden>·</span>
          <TeamCrest slug={d.teamSlug} name={d.team} className="size-5" />
          <TeamLink slug={d.teamSlug} className="font-medium text-text">
            {d.team}
          </TeamLink>
        </p>
        <p className="mt-1 text-sm text-muted">
          <Link to={`/match/${d.match.id}`}>{d.match.label}</Link> · {d.match.seasonName}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" onClick={copy}>
          <Copy className="size-4" /> {t.copy}
        </Button>
        {d.pdfUrl && (
          <Button variant="secondary" asChild>
            <a href={d.pdfUrl} target="_blank" rel="noreferrer">
              <FileDown className="size-4" /> {t.pdf}
            </a>
          </Button>
        )}
      </div>
    </div>
  );
}

function Stats({ d }: { d: DeckDetail }) {
  const c = d.counts;
  const known = c.inkable + c.uninkable;
  return (
    <dl className="mb-6 grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
      <StatTile label={t.cards} value={c.total} hint={`${c.distinct} ${t.distinct}`} />
      <div className="rounded-lg border border-border bg-surface px-3 py-2.5">
        <dt className="text-xs font-medium text-muted">{t.inkable}</dt>
        <dd title={t.inkableHint(c.inkable, c.uninkable)} className="mt-0.5">
          <span className="font-display text-2xl font-semibold tabular-nums">{c.inkable}</span>
          <span className="text-sm text-muted tabular-nums"> / {c.uninkable}</span>
          {/* SVG bars here and in the curve, since the CSP allows no inline styles. */}
          <svg aria-hidden viewBox="0 0 100 6" preserveAspectRatio="none" className="mt-1.5 block h-1.5 w-full overflow-hidden rounded-full bg-surface-2">
            <rect width={known ? (c.inkable / known) * 100 : 0} height="6" className="fill-ink-sapphire" />
          </svg>
        </dd>
      </div>
      {["Character", "Action", "Item", "Location"].map((type) => (
        <StatTile key={type} label={typeLabel(type)} value={c.byType[type] ?? 0} />
      ))}
    </dl>
  );
}

// CostCurve is a bar per cost from 1 (or 0) to the highest, empty costs included.
function CostCurve({ curve }: { curve: DeckDetail["curve"] }) {
  if (curve.length === 0) return null;
  const counts = new Map(curve.map((c) => [c.cost, c.count]));
  const from = Math.min(1, curve[0].cost);
  const to = curve[curve.length - 1].cost;
  const max = Math.max(...curve.map((c) => c.count));
  const costs = Array.from({ length: to - from + 1 }, (_, i) => from + i);
  return (
    <Card className="mb-6">
      <CardHeader>
        <CardTitle>{t.curve}</CardTitle>
      </CardHeader>
      <CardBody>
        <ol className="flex h-36 items-end gap-1.5 sm:gap-2">
          {costs.map((cost) => {
            const n = counts.get(cost) ?? 0;
            return (
              <li key={cost} aria-label={t.curveBar(cost, n)} className="flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1">
                <span aria-hidden className="text-xs text-muted tabular-nums">
                  {n || ""}
                </span>
                <svg aria-hidden viewBox="0 0 10 100" preserveAspectRatio="none" className="block w-full flex-1 overflow-hidden rounded-t-md">
                  <rect y={100 - (n / max) * 100} width="10" height={(n / max) * 100} className="fill-accent/80" />
                </svg>
                <span aria-hidden className="text-xs font-medium tabular-nums">
                  {cost}
                </span>
              </li>
            );
          })}
        </ol>
      </CardBody>
    </Card>
  );
}

function CostBadge({ cost }: { cost: number | null }) {
  return (
    <span
      aria-label={cost === null ? undefined : t.cost(cost)}
      className="flex size-6 shrink-0 items-center justify-center rounded-full border border-border bg-surface-2 text-xs font-semibold tabular-nums"
    >
      {cost ?? "?"}
    </span>
  );
}

function CardInks({ card }: { card: DeckCard }) {
  return (
    <span className="inline-flex shrink-0 gap-0.5">
      {card.inks.map((ink) => (
        <InkIcon key={ink} ink={ink.toLowerCase() as Ink} className="size-5" />
      ))}
    </span>
  );
}

function CardRow({ card }: { card: DeckCard }) {
  const row = (
    <li
      tabIndex={card.imageUrl ? 0 : undefined}
      className="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm outline-none hover:bg-surface-2/60 focus-visible:ring-2 focus-visible:ring-accent"
    >
      <span className="w-5 shrink-0 text-right font-semibold tabular-nums">{card.count}</span>
      <CostBadge cost={card.cost} />
      <CardInks card={card} />
      <span className={cn("min-w-0 flex-1 truncate", !card.cardId && "text-muted italic")}>{card.name}</span>
      {card.song && <Badge tone="amethyst">{t.song}</Badge>}
      {card.inkable === false && (
        <span title={t.uninkable} className="size-2 shrink-0 rounded-full border border-muted">
          <span className="sr-only">{t.uninkable}</span>
        </span>
      )}
    </li>
  );
  if (!card.imageUrl) return row;
  return (
    <Tooltip content={<img src={card.imageUrl} alt={card.name} loading="lazy" className="block h-auto w-56 rounded-md" />}>
      {row}
    </Tooltip>
  );
}

function GroupList({ g }: { g: DeckGroup }) {
  return (
    <section aria-label={typeLabel(g.type)} className="min-w-0">
      <h3 className="mb-1 flex items-baseline justify-between px-2 text-base">
        <span>{typeLabel(g.type)}</span>
        <span className="text-sm text-muted tabular-nums">{g.count}</span>
      </h3>
      {g.type === "Unknown" && <p className="mb-1 px-2 text-xs text-muted">{t.unknownHint}</p>}
      <ul>
        {g.cards.map((c) => (
          <CardRow key={c.name} card={c} />
        ))}
      </ul>
    </section>
  );
}

function Gallery({ groups }: { groups: DeckGroup[] }) {
  return (
    <div className="space-y-6">
      {groups.map((g) => (
        <section key={g.type} aria-label={typeLabel(g.type)}>
          <h3 className="mb-2 text-base">
            {typeLabel(g.type)} <span className="text-sm text-muted tabular-nums">{g.count}</span>
          </h3>
          <ul className="grid grid-cols-3 gap-2 sm:grid-cols-4 lg:grid-cols-6">
            {g.cards.map((c) => (
              <li key={c.name} className="relative">
                {c.imageUrl ? (
                  <img src={c.imageUrl} alt={c.name} loading="lazy" className="aspect-[5/7] w-full rounded-md bg-surface-2 object-cover" />
                ) : (
                  <span className="flex aspect-[5/7] w-full items-center justify-center rounded-md border border-dashed border-border p-2 text-center text-xs text-muted">
                    {c.name}
                  </span>
                )}
                <span className="absolute top-1 right-1 rounded-full bg-text px-1.5 text-xs font-semibold text-bg tabular-nums">×{c.count}</span>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

function DeckView({ d }: { d: DeckDetail }) {
  const [view, setView] = useState("list");
  return (
    <>
      <BackLink />
      <Header d={d} />
      <Stats d={d} />
      <CostCurve curve={d.curve} />
      <Card>
        <CardBody>
          <Tabs value={view} onValueChange={setView}>
            <TabsList aria-label={t.view}>
              <TabsTrigger value="list">{t.list}</TabsTrigger>
              <TabsTrigger value="gallery">{t.gallery}</TabsTrigger>
            </TabsList>
            <TabsContent value="list">
              <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
                {d.groups.map((g) => (
                  <GroupList key={g.type} g={g} />
                ))}
              </div>
            </TabsContent>
            <TabsContent value="gallery">
              <Gallery groups={d.groups} />
            </TabsContent>
          </Tabs>
          {d.skipped.length > 0 && <p className="mt-4 text-xs text-muted">{t.skipped(d.skipped.length)}</p>}
        </CardBody>
      </Card>
    </>
  );
}

function DeckSkeleton() {
  return (
    <div aria-busy className="space-y-4">
      <span className="sr-only">{de.common.loading}</span>
      <Skeleton className="h-24 w-2/3" />
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
        {Array.from({ length: 6 }, (_, i) => (
          <Skeleton key={i} className="h-17 w-full" />
        ))}
      </div>
      <Skeleton className="h-48 w-full" />
      <Skeleton className="h-96 w-full" />
    </div>
  );
}

export default function Deck() {
  const { id } = useParams();
  const n = Number(id);
  const valid = Number.isInteger(n) && n > 0 && String(n) === id;
  const query = useDeck(valid ? n : undefined);
  const missing = !valid || (query.error instanceof ApiError && query.error.status === 404);
  const d = query.data;
  useTitle(missing ? t.notFound : d ? deckTitle(d) : undefined);
  if (missing) {
    return (
      <>
        <BackLink />
        <EmptyState titleAs="h1" title={t.notFound} />
      </>
    );
  }
  if (d) return <DeckView d={d} />;
  if (query.isError && !query.isFetching) return <ErrorState message={query.error.message} onRetry={() => void query.refetch()} />;
  return <DeckSkeleton />;
}
