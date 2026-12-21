import type { ReactNode } from "react";
import {
  useAdvanceChampionship,
  useDiscardChampionship,
  useSeedChampionship,
  type AdminChampionship,
  type ChampionshipKnockout,
} from "../../api/adminChampionship";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { adminChampionship as t } from "../../i18n/de/adminChampionship";
import { de } from "../../i18n/de";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, useToast } from "../../ui";

const playoffs = de.admin.playoffs;

export type ChampionshipStep = "seed" | "advance" | "discard";

function Warning({ children }: { children: ReactNode }) {
  return <p className="rounded-lg bg-ink-amber-soft px-3 py-2 text-sm text-ink-amber">{children}</p>;
}

function seedBlockText(c: AdminChampionship) {
  switch (c.seedBlock) {
    case null:
    case "seeded":
      return null;
    case "makeups":
      return t.seedBlock.makeups(c.makeupsEnd ?? "");
    case "held":
      return t.seedBlock.held(c.held);
    case "incomplete":
      return t.seedBlock.incomplete(c.open);
    default:
      return t.seedBlock[c.seedBlock];
  }
}

export function ChampionshipCard({
  championship: c,
  onStep,
  renderMatch,
}: {
  championship: AdminChampionship;
  onStep: (step: ChampionshipStep) => void;
  renderMatch: (k: ChampionshipKnockout) => ReactNode;
}) {
  const seedBlock = seedBlockText(c);
  const advanceBlock = c.seeded && c.advanceBlock ? t.advanceBlock[c.advanceBlock] : "";
  const slots = [
    ["semi1", c.semi1],
    ["semi2", c.semi2],
    ["final", c.final],
  ] as const;
  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle>{t.title}</CardTitle>
        <div className="flex flex-wrap gap-2">
          {c.seeded ? (
            <Button variant="secondary" size="sm" disabled={!c.canDiscard} onClick={() => onStep("discard")}>
              {t.discardButton}
            </Button>
          ) : (
            <Button variant="secondary" size="sm" disabled={!c.canSeed} onClick={() => onStep("seed")}>
              {t.seedButton}
            </Button>
          )}
          <Button size="sm" disabled={!c.canAdvance} onClick={() => onStep("advance")}>
            {t.advanceButton}
          </Button>
        </div>
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        <p className="max-w-prose text-sm text-muted">{t.intro}</p>
        {c.semisOn && c.finalOn && <p className="text-sm">{t.weekend(c.semisOn, c.finalOn)}</p>}
        {seedBlock && <Warning>{seedBlock}</Warning>}
        {advanceBlock && <p className="text-sm text-muted">{advanceBlock}</p>}
        {c.seedingChanged && <Warning>{t.seedingChanged}</Warning>}
        {c.finalStale && <Warning>{t.finalStale}</Warning>}
        {c.champion && (
          <p className="font-medium">
            <Badge tone="success">{t.champion(c.champion.name)}</Badge>
          </p>
        )}
        <div className="grid gap-4 md:grid-cols-[minmax(0,18rem)_1fr]">
          <section className="flex flex-col gap-1">
            <h3 className="text-sm font-medium text-muted">{t.tableTitle(c.seeded)}</h3>
            <ol className="flex flex-col gap-0.5 text-sm">
              {c.table.map((r) => (
                <li key={r.slug} className={r.unresolved ? "text-warning" : undefined} title={r.unresolved ? t.unresolved : undefined}>
                  {t.row(r.rank, r.name, r.points, r.matchDiff, r.gameDiff)}
                </li>
              ))}
            </ol>
          </section>
          <ul className="flex flex-col divide-y divide-border rounded-lg border border-border">
            {slots.map(([stage, k]) => (
              <li key={stage} className="flex flex-col gap-1 px-3 py-2">
                {k ? (
                  <>
                    {renderMatch(k)}
                    {k.decidedBy === "captain" && <span className="text-xs text-muted">{t.captain}</span>}
                  </>
                ) : (
                  <div className="flex flex-wrap items-baseline gap-x-3 text-sm">
                    <span className="font-medium">{playoffs.stages[stage]}</span>
                    <span className="text-muted">{playoffs.notSet}</span>
                  </div>
                )}
              </li>
            ))}
          </ul>
        </div>
      </CardBody>
    </Card>
  );
}

export function ChampionshipDialog({
  season,
  step,
  championship: c,
  onDone,
}: {
  season: number;
  step: ChampionshipStep;
  championship: AdminChampionship;
  onDone: () => void;
}) {
  const seed = useSeedChampionship();
  const advance = useAdvanceChampionship();
  const discard = useDiscardChampionship();
  const toast = useToast();
  const done = (title: string) => () => {
    toast({ title, tone: "success" });
    onDone();
  };
  if (step === "seed") {
    const p = c.proposal ?? [];
    return (
      <ConfirmDialog
        title={t.seedConfirm}
        description={t.seedHint}
        action={t.seedButton}
        tone="primary"
        disabled={p.length !== 2}
        pending={seed.isPending}
        error={seed.error?.message}
        onConfirm={() =>
          seed.mutate(
            { season, pairings: p.map((x) => ({ home: x.home.slug, away: x.away.slug })) },
            { onSuccess: done(t.seeded) },
          )
        }
      >
        <ul className="flex flex-col gap-1 text-sm">
          {p.map((x, i) => (
            <li key={x.home.slug}>{t.semi(i === 0 ? 1 : 2, x.home.name, x.away.name)}</li>
          ))}
        </ul>
      </ConfirmDialog>
    );
  }
  if (step === "advance") {
    const winner = (k: ChampionshipKnockout | null) => (k?.winner === "a" ? k.teamA.name : k?.winner === "b" ? k.teamB.name : "");
    return (
      <ConfirmDialog
        title={t.advanceConfirm}
        description={t.advanceHint}
        action={t.advanceButton}
        tone="primary"
        disabled={!c.semi1 || !c.semi2}
        pending={advance.isPending}
        error={advance.error?.message}
        onConfirm={() =>
          advance.mutate(
            { season, semi1Revision: c.semi1?.revision ?? 0, semi2Revision: c.semi2?.revision ?? 0 },
            { onSuccess: done(t.advanced) },
          )
        }
      >
        <p className="text-sm">{t.final(winner(c.semi1), winner(c.semi2))}</p>
      </ConfirmDialog>
    );
  }
  return (
    <ConfirmDialog
      title={t.discardConfirm}
      description={t.discardHint}
      action={t.discardButton}
      pending={discard.isPending}
      error={discard.error?.message}
      onConfirm={() => discard.mutate({ season }, { onSuccess: done(t.discarded) })}
    />
  );
}
