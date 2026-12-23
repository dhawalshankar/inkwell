import { useState } from "react";
import {
  useAdminTransition,
  useClearTransitionTie,
  useCreateTransition,
  useCreateTransitionFixture,
  useDeleteTransitionFixture,
  useDiscardTransition,
  usePublishTransition,
  useRecordTransitionTie,
  useReopenTransitionQualifier,
  useRuleTransitionTie,
  useSetTransitionQualifier,
  useSyncTransitionTie,
  type AdminTransition,
  type AdminTransitionPage,
  type TieScore,
  type TransitionFixture,
  type TransitionTeam,
  type TransitionTie,
  type TransitionTieMatch,
} from "../../api/adminTransition";
import { fieldError, formError } from "../../api/client";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { SeasonPicker, useSeasonParam } from "../../features/admin/SeasonPicker";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, EmptyState, Field, FormError, Query, Select, Skeleton, useToast } from "../../ui";

const t = de.admin.transition;
const common = de.admin;

const at = (v: string) => formatDateTime(v) ?? v;

type Dialogs = {
  discard: AdminTransition;
  publish: AdminTransition;
  deleteFixture: { transition: AdminTransition; fixture: TransitionFixture };
};

export default function Transition() {
  const query = useAdminTransition(useSeasonParam());
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (data.season === null ? <EmptyState title={t.noSeason} /> : <TransitionPage data={data} season={data.season} dialog={dialog.open} />)}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          discard: (tr) => <DiscardDialog transition={tr} onDone={dialog.close} />,
          publish: (tr) => <PublishDialog transition={tr} onDone={dialog.close} />,
          deleteFixture: (v) => <DeleteFixtureDialog transition={v.transition} fixture={v.fixture} onDone={dialog.close} />,
        }}
      />
    </div>
  );
}

type Open = DialogControl<Dialogs>["open"];

function TransitionPage({ data, season, dialog }: { data: AdminTransitionPage; season: number; dialog: Open }) {
  const tr = data.transition;
  return (
    <>
      <SeasonPicker seasons={data.seasons} value={season} />
      {!tr ? (
        <FreezeCard data={data} season={season} />
      ) : (
        <>
          <HeaderCard transition={tr} dialog={dialog} />
          <QualifierCard transition={tr} candidates={data.candidates} />
          <TiesCard transition={tr} />
          {tr.fixtures.length > 0 && !tr.publishedAt && <FixturesCard transition={tr} dialog={dialog} />}
          <PreviewCard transition={tr} dialog={dialog} />
        </>
      )}
    </>
  );
}

function FreezeCard({ data, season }: { data: AdminTransitionPage; season: number }) {
  const create = useCreateTransition();
  const targets = data.seasons.filter((s) => s.id !== season);
  const [to, setTo] = useState("");
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.freezeTitle}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        <p className="text-sm text-muted">{t.freezeHint}</p>
        <div className="flex flex-wrap items-end gap-2">
          <Select
            label={t.targetLabel}
            value={to}
            onValueChange={setTo}
            placeholder={t.pickSeason}
            options={targets.map((s) => ({
              value: String(s.id),
              label: s.name,
            }))}
          />
          <Button disabled={!to || create.isPending} onClick={() => create.mutate({ from: season, to: Number(to) })}>
            {t.freezeButton}
          </Button>
        </div>
        <FormError>{create.error?.message}</FormError>
      </CardBody>
    </Card>
  );
}

function Table({ title, rows }: { title: string; rows: AdminTransition["division1"] }) {
  return (
    <section className="flex flex-col gap-1">
      <h3 className="text-sm font-medium text-muted">{title}</h3>
      <ol className="flex flex-col gap-0.5 text-sm">
        {rows.map((r) => (
          <li key={r.slug}>{t.row(r)}</li>
        ))}
      </ol>
    </section>
  );
}

function HeaderCard({ transition: tr, dialog }: { transition: AdminTransition; dialog: Open }) {
  const frozen = de.levels(tr.from.format === "dach2027");
  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle>{`${tr.from.name} → ${tr.to.name}`}</CardTitle>
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone="accent">{t.kinds[tr.kind]}</Badge>
          {tr.publishedAt ? <Badge tone="success">{t.published(at(tr.publishedAt))}</Badge> : <Badge>{t.draft}</Badge>}
          {!tr.publishedAt && (
            <Button variant="secondary" size="sm" onClick={() => dialog("discard", tr)}>
              {t.discardButton}
            </Button>
          )}
        </div>
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        {tr.stale && !tr.publishedAt && (
          <div role="alert" className="flex flex-col gap-2 rounded-lg bg-ink-amber-soft px-3 py-2 text-sm text-ink-amber">
            <p className="font-medium">{t.staleTitle}</p>
            <p>{t.stale[tr.stale.reason](tr.stale.teams)}</p>
            <p>{t.staleAction}</p>
            <div>
              <Button variant="secondary" size="sm" onClick={() => dialog("discard", tr)}>
                {t.discardButton}
              </Button>
            </div>
          </div>
        )}
        <p className="text-sm text-muted">{t.frozen(at(tr.frozenAt))}</p>
        <div className="grid gap-4 md:grid-cols-2">
          <Table title={frozen.name(1)} rows={tr.division1} />
          <Table title={frozen.name(2)} rows={tr.division2} />
        </div>
      </CardBody>
    </Card>
  );
}

function QualifierCard({ transition: tr, candidates }: { transition: AdminTransition; candidates: TransitionTeam[] }) {
  const set = useSetTransitionQualifier();
  const reopen = useReopenTransitionQualifier();
  const toast = useToast();
  const initial = tr.qualifier.map((q) => q.slug);
  const [ranks, setRanks] = useState<string[]>(() => [...initial, ...Array<string>(Math.max(0, tr.needed - initial.length)).fill("")]);
  const locked = tr.finalizedAt !== null || tr.publishedAt !== null;
  const trailing = [...ranks].reverse().findIndex(Boolean);
  const filled = trailing < 0 ? [] : ranks.slice(0, ranks.length - trailing);
  const gap = filled.includes("");
  const save = (finalize: boolean) =>
    set.mutate({ id: tr.id, teams: filled, finalize }, { onSuccess: () => toast({ title: t.qualifierSaved, tone: "success" }) });
  const err = set.error ?? reopen.error;
  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle>{t.qualifierTitle}</CardTitle>
        {tr.finalizedAt && <Badge tone="success">{t.finalized(at(tr.finalizedAt))}</Badge>}
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        <p className="text-sm text-muted">{t.qualifierHint(tr.needed)}</p>
        {locked ? (
          <ol className="flex flex-col gap-0.5 text-sm">
            {tr.qualifier.map((q, i) => (
              <li key={q.slug}>{`${i + 1}. ${q.name}`}</li>
            ))}
          </ol>
        ) : (
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {ranks.map((slug, i) => (
              <Select
                key={i}
                label={t.rank(i + 1)}
                value={slug}
                placeholder={t.pickTeam}
                onValueChange={(v) => setRanks(ranks.map((r, j) => (j === i ? v : r)))}
                options={candidates.filter((c) => c.slug === slug || !ranks.includes(c.slug)).map((c) => ({ value: c.slug, label: c.name }))}
              />
            ))}
          </div>
        )}
        <FormError>{fieldError(err, "teams") ?? err?.message}</FormError>
        {!tr.publishedAt && (
          <div className="flex flex-wrap gap-2">
            {locked ? (
              <Button variant="secondary" size="sm" disabled={reopen.isPending} onClick={() => reopen.mutate(tr.id)}>
                {t.reopen}
              </Button>
            ) : (
              <>
                <Button variant="secondary" size="sm" onClick={() => setRanks([...ranks, ""])}>
                  {t.addRank}
                </Button>
                <Button variant="secondary" size="sm" disabled={ranks.length <= tr.needed} onClick={() => setRanks(ranks.slice(0, -1))}>
                  {t.removeRank}
                </Button>
                <Button variant="secondary" size="sm" disabled={set.isPending || gap} onClick={() => save(false)}>
                  {t.saveDraft}
                </Button>
                <Button size="sm" disabled={set.isPending || gap || filled.length < tr.needed} onClick={() => save(true)}>
                  {t.finalize}
                </Button>
              </>
            )}
          </div>
        )}
      </CardBody>
    </Card>
  );
}

function TiesCard({ transition: tr }: { transition: AdminTransition }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.tiesTitle}</CardTitle>
      </CardHeader>
      <CardBody className="grid gap-4 md:grid-cols-2">
        {!tr.preview ? <p className="text-sm text-muted">{t.tiesWait}</p> : tr.preview.ties.map((tie) => <TieForm key={tie.id} transition={tr} tie={tie} />)}
      </CardBody>
    </Card>
  );
}

// Lists the target season's relegation duels, so one left over from an
// earlier freeze can be deleted while nobody has played or prepared it.
function FixturesCard({ transition: tr, dialog }: { transition: AdminTransition; dialog: Open }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.fixtures.title(tr.to.name)}</CardTitle>
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        <p className="max-w-prose text-sm text-muted">{t.fixtures.hint}</p>
        <ul className="flex flex-col gap-3">
          {tr.fixtures.map((f) => {
            const stray = tr.preview !== null && !f.pairsTie;
            return (
              <li key={f.matchId} className="flex flex-col gap-2 rounded-lg border border-border p-3 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium">{t.ties[f.tie]}</span>
                  <span>{t.fixtures.match(f.matchId, f.teamA.name, f.teamB.name)}</span>
                  {f.started && <Badge>{t.fixtures.startedBadge}</Badge>}
                  {stray && <Badge tone="warning">{t.fixtures.strayBadge}</Badge>}
                </div>
                {stray && (
                  <p role="alert" className="rounded-lg bg-ink-amber-soft px-3 py-2 text-ink-amber">
                    {f.started ? t.fixtures.strayStarted : t.fixtures.stray}
                  </p>
                )}
                {!f.started && (
                  <div>
                    <Button variant="secondary" size="sm" onClick={() => dialog("deleteFixture", { transition: tr, fixture: f })}>
                      {t.fixtures.delete}
                    </Button>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      </CardBody>
    </Card>
  );
}

function DeleteFixtureDialog({ transition: tr, fixture: f, onDone }: { transition: AdminTransition; fixture: TransitionFixture; onDone: () => void }) {
  const del = useDeleteTransitionFixture();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.fixtures.deleteTitle(f.matchId)}
      description={t.fixtures.deleteHint(tr.to.name)}
      action={t.fixtures.delete}
      pending={del.isPending}
      error={del.error?.message}
      onConfirm={() =>
        del.mutate(
          { id: tr.id, tie: f.tie },
          {
            onSuccess: () => {
              toast({ title: t.fixtures.deleted, tone: "success" });
              onDone();
            },
          },
        )
      }
    />
  );
}

function TieResult({ tie }: { tie: TransitionTie }) {
  const r = tie.result!;
  const name = (slug: string) => (slug === tie.upper.slug ? tie.upper.name : tie.lower.name);
  return (
    <ul className="flex flex-col gap-0.5 text-sm">
      <li>{r.noShow ? t.noShow(name(r.noShow)) : t.score(r)}</li>
      <li className="flex flex-wrap items-center gap-2 font-medium">
        {t.winner(name(r.winner))}
        {r.ruling && <Badge tone="accent">{t.ruledBadge}</Badge>}
      </li>
      {r.ruling && <li>{t.ruling(r.ruling)}</li>}
    </ul>
  );
}

const num = (v: string) => (v === "" ? 0 : Math.max(0, Math.trunc(Number(v)) || 0));

// A tie played as a dach2027 duel takes the duel's published result; one
// whose match can't be determined can't be recorded at all.
const linked = (m: TransitionTieMatch | null | undefined): m is TransitionTieMatch =>
  !!m && (m.format === "dach2027" || m.state === "ambiguous" || m.state === "teams");

function TieForm({ transition: tr, tie }: { transition: AdminTransition; tie: TransitionTie }) {
  return linked(tie.match) ? <LinkedTie transition={tr} tie={tie} match={tie.match} /> : <ManualTie transition={tr} tie={tie} />;
}

const tieTitle = (tie: TransitionTie) => `${t.ties[tie.id]}: ${t.vs(t.place(tie.upper), t.place(tie.lower))}`;

function MatchBadges({ tie, match }: { tie: TransitionTie; match: TransitionTieMatch }) {
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      {match.id ? <span className="text-muted">{t.match.label(match.id, match.revision)}</span> : null}
      {match.stale ? (
        <Badge tone="warning">{t.match.staleBadge}</Badge>
      ) : tie.result && match.state === "decided" ? (
        <Badge tone="success">{t.match.syncedBadge}</Badge>
      ) : (
        <Badge tone={match.state === "decided" ? "accent" : "warning"}>{t.match.badges[match.state]}</Badge>
      )}
    </div>
  );
}

function LinkedTie({ transition: tr, tie, match }: { transition: AdminTransition; tie: TransitionTie; match: TransitionTieMatch }) {
  const sync = useSyncTransitionTie();
  const rule = useRuleTransitionTie();
  const clear = useClearTransitionTie();
  const toast = useToast();
  const [winner, setWinner] = useState("");
  const [note, setNote] = useState("");
  const open = !tr.publishedAt;
  const canSync = open && match.state === "decided" && (!tie.result || match.stale);
  const canRule = open && match.state === "ruling" && match.revision !== undefined;
  const submitRuling = () =>
    rule.mutate(
      { id: tr.id, tie: tie.id, revision: match.revision!, winner, note },
      {
        onSuccess: () => {
          toast({ title: t.match.ruled, tone: "success" });
          setWinner("");
          setNote("");
        },
      },
    );
  return (
    <section className="flex flex-col gap-3 rounded-lg border border-border p-3">
      <h3 className="text-sm font-medium">{tieTitle(tie)}</h3>
      <MatchBadges tie={tie} match={match} />
      {match.stale && open && (
        <p role="alert" className="rounded-lg bg-ink-amber-soft px-3 py-2 text-sm text-ink-amber">
          {t.match.stale}
        </p>
      )}
      {tie.result && <TieResult tie={tie} />}
      {!(tie.result && match.state === "decided" && !match.stale) && <p className="text-sm text-muted">{t.match.states[match.state]}</p>}
      {canRule && (
        <form className="flex flex-col gap-2 rounded-lg bg-ink-amber-soft p-3" onSubmit={onSubmit(submitRuling)}>
          <p className="text-sm font-medium text-ink-amber">{t.match.rulingTitle}</p>
          <Select
            label={t.rulingWinner}
            value={winner}
            placeholder={t.pickTeam}
            onValueChange={setWinner}
            options={[
              { value: tie.upper.slug, label: tie.upper.name },
              { value: tie.lower.slug, label: tie.lower.name },
            ]}
          />
          <TextArea label={t.match.rulingNote} value={note} maxLength={2000} error={fieldError(rule.error, "note")} onChange={(e) => setNote(e.target.value)} />
          <FormError>{formError(rule.error, ["note"])}</FormError>
          <div className="flex justify-end">
            <Button size="sm" type="submit" disabled={rule.isPending || !winner || !note.trim()}>
              {t.match.rule}
            </Button>
          </div>
        </form>
      )}
      {open && (canSync || tie.result) && (
        <div className="flex flex-wrap gap-2">
          {canSync && (
            <Button
              size="sm"
              disabled={sync.isPending}
              onClick={() => sync.mutate({ id: tr.id, tie: tie.id }, { onSuccess: () => toast({ title: t.match.synced, tone: "success" }) })}
            >
              {t.match.sync}
            </Button>
          )}
          {tie.result && (
            <Button variant="secondary" size="sm" disabled={clear.isPending} onClick={() => clear.mutate({ id: tr.id, tie: tie.id })}>
              {t.clear}
            </Button>
          )}
        </div>
      )}
      <FormError>{sync.error?.message ?? clear.error?.message}</FormError>
    </section>
  );
}

// Creates the tie's duel in the next season, whose rosters play it and whose
// ELO it counts toward.
function CreateFixture({ transition: tr, tie }: { transition: AdminTransition; tie: TransitionTie }) {
  const create = useCreateTransitionFixture();
  const toast = useToast();
  return (
    <div className="flex flex-col gap-2 rounded-lg bg-surface-2 p-3 text-sm">
      <p className="text-muted">{t.fixture.hint(tr.to.name)}</p>
      <div>
        <Button
          size="sm"
          disabled={create.isPending}
          onClick={() => create.mutate({ id: tr.id, tie: tie.id }, { onSuccess: () => toast({ title: t.fixture.created, tone: "success" }) })}
        >
          {t.fixture.create}
        </Button>
      </div>
      <FormError>{create.error?.message}</FormError>
    </div>
  );
}

function ManualTie({ transition: tr, tie }: { transition: AdminTransition; tie: TransitionTie }) {
  const record = useRecordTransitionTie();
  const clear = useClearTransitionTie();
  const toast = useToast();
  const r = tie.result;
  const [editing, setEditing] = useState(r === null);
  const [score, setScore] = useState<TieScore>({
    tablesUpper: r?.tablesUpper ?? 0,
    tablesLower: r?.tablesLower ?? 0,
    gamesUpper: r?.gamesUpper ?? 0,
    gamesLower: r?.gamesLower ?? 0,
  });
  const [noShow, setNoShow] = useState(r?.noShow ?? "");
  const [winner, setWinner] = useState(r?.ruling ? r.winner : "");
  const [reason, setReason] = useState(r?.ruling ?? "");
  const level = !noShow && score.tablesUpper === score.tablesLower && score.gamesUpper === score.gamesLower;
  const err = record.error ?? clear.error;
  const legacyMatch = tie.match?.id;
  const save = () =>
    record.mutate(
      {
        id: tr.id,
        tie: tie.id,
        score: noShow
          ? {
              tablesUpper: 0,
              tablesLower: 0,
              gamesUpper: 0,
              gamesLower: 0,
              noShow,
            }
          : score,
        ruling: level ? { winner, reason } : null,
      },
      {
        onSuccess: () => {
          toast({ title: t.recorded, tone: "success" });
          setEditing(false);
        },
      },
    );
  const scoreField = (key: keyof Omit<TieScore, "noShow">, label: string, max: number) => (
    <Field
      label={label}
      type="number"
      min={0}
      max={max}
      inputMode="numeric"
      value={String(score[key])}
      onChange={(e) => setScore({ ...score, [key]: num(e.target.value) })}
    />
  );
  return (
    <section className="flex flex-col gap-3 rounded-lg border border-border p-3">
      <h3 className="text-sm font-medium">{tieTitle(tie)}</h3>
      {tie.canCreateFixture && !tr.publishedAt && <CreateFixture transition={tr} tie={tie} />}
      {tie.match && <MatchBadges tie={tie} match={tie.match} />}
      {legacyMatch ? <p className="text-sm text-muted">{t.match.legacyHint(legacyMatch)}</p> : null}
      {tie.match?.stale && !tr.publishedAt && (
        <p role="alert" className="rounded-lg bg-ink-amber-soft px-3 py-2 text-sm text-ink-amber">
          {t.match.stale}
        </p>
      )}
      {r && !editing ? (
        <>
          <TieResult tie={tie} />
          {!tr.publishedAt && (
            <div className="flex gap-2">
              <Button variant="secondary" size="sm" onClick={() => setEditing(true)}>
                {t.correct}
              </Button>
              <Button variant="secondary" size="sm" disabled={clear.isPending} onClick={() => clear.mutate({ id: tr.id, tie: tie.id })}>
                {t.clear}
              </Button>
            </div>
          )}
          <FormError>{clear.error?.message}</FormError>
        </>
      ) : (
        <form className="flex flex-col gap-3" onSubmit={onSubmit(save)}>
          <Select
            label={t.noShowLabel}
            value={noShow || "-"}
            onValueChange={(v) => setNoShow(v === "-" ? "" : v)}
            options={[
              { value: "-", label: t.noShowNone },
              { value: tie.upper.slug, label: tie.upper.name },
              { value: tie.lower.slug, label: tie.lower.name },
            ]}
          />
          {!noShow && (
            <div className="grid grid-cols-2 gap-2">
              {scoreField("tablesUpper", t.tablesUpper(tie.upper.name), 4)}
              {scoreField("tablesLower", t.tablesLower(tie.lower.name), 4)}
              {scoreField("gamesUpper", t.gamesUpper(tie.upper.name), 8)}
              {scoreField("gamesLower", t.gamesLower(tie.lower.name), 8)}
            </div>
          )}
          {level && (
            <div className="flex flex-col gap-2 rounded-lg bg-ink-amber-soft p-3">
              <p className="text-sm text-ink-amber">{t.levelHint}</p>
              <Select
                label={t.rulingWinner}
                value={winner}
                placeholder={t.pickTeam}
                onValueChange={setWinner}
                options={[
                  { value: tie.upper.slug, label: tie.upper.name },
                  { value: tie.lower.slug, label: tie.lower.name },
                ]}
              />
              <TextArea label={t.rulingReason} value={reason} maxLength={2000} error={fieldError(err, "ruling")} onChange={(e) => setReason(e.target.value)} />
            </div>
          )}
          <FormError>{formError(err, level ? ["ruling"] : [])}</FormError>
          <div className="flex justify-end gap-2">
            {r && (
              <Button variant="secondary" size="sm" type="button" onClick={() => setEditing(false)}>
                {common.cancel}
              </Button>
            )}
            <Button size="sm" type="submit" disabled={record.isPending || (level && (!winner || !reason.trim()))}>
              {t.record}
            </Button>
          </div>
        </form>
      )}
    </section>
  );
}

type ListedTeam = { name: string; note?: string };

function TeamList({ teams }: { teams: ListedTeam[] }) {
  return (
    <ul className="flex flex-col gap-0.5 text-sm">
      {teams.length === 0 ? (
        <li className="text-muted">{t.none}</li>
      ) : (
        teams.map((team, i) => (
          <li key={`${i}-${team.name}`}>
            {team.name}
            {team.note && <span className="text-muted">{` · ${team.note}`}</span>}
          </li>
        ))
      )}
    </ul>
  );
}

// Teams whose placement a league ruling decided rather than the tie's score.
function ruledNotes(tr: AdminTransition): Map<string, string> {
  const notes = new Map<string, string>();
  for (const tie of tr.preview?.ties ?? []) {
    if (!tie.result?.ruling) continue;
    notes.set(tie.upper.slug, t.ruledBy(t.ties[tie.id]));
    notes.set(tie.lower.slug, t.ruledBy(t.ties[tie.id]));
  }
  return notes;
}

function PreviewCard({ transition: tr, dialog }: { transition: AdminTransition; dialog: Open }) {
  const p = tr.preview;
  const notes = ruledNotes(tr);
  const listed = (teams: TransitionTeam[]): ListedTeam[] => teams.map((x) => ({ name: x.name, note: notes.get(x.slug) }));
  const named = (names: string[]): ListedTeam[] => names.map((name) => ({ name }));
  const columns: [string, ListedTeam[]][] | null = tr.result
    ? [
        [de.levels(true).name(1), listed(tr.result.division1)],
        [de.levels(true).name(2), listed(tr.result.division2)],
        [t.out, listed(tr.result.out)],
      ]
    : p
      ? [
          [de.levels(true).name(1), named([...p.division1.map((x) => x.name), t.tieSlot(t.ties.division1_division2)])],
          [de.levels(true).name(2), named([...p.division2.map((x) => x.name), t.tieLoserSlot(t.ties.division1_division2), t.tieSlot(t.ties.division2_qualifier)])],
          [t.out, named(p.out.map((x) => x.name))],
        ]
      : null;
  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle>{`${t.previewTitle}: ${tr.to.name}`}</CardTitle>
        {tr.publishedAt ? (
          <Badge tone="success">{t.published(at(tr.publishedAt))}</Badge>
        ) : tr.result ? (
          <Badge tone="warning">{t.draftResultBadge}</Badge>
        ) : (
          columns && <Badge>{t.projectionBadge}</Badge>
        )}
        {!tr.publishedAt && (
          <Button size="sm" disabled={tr.blockers.length > 0 || !tr.result} onClick={() => dialog("publish", tr)}>
            {t.publishButton}
          </Button>
        )}
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        {tr.publishedAt ? (
          <p className="text-sm text-muted">{t.publishedResultHint(at(tr.publishedAt))}</p>
        ) : (
          tr.result && <p className="text-sm text-muted">{t.draftResultHint}</p>
        )}
        {!tr.publishedAt && tr.blockers.length > 0 && (
          <ul className="flex flex-col gap-1 rounded-lg bg-ink-amber-soft px-3 py-2 text-sm text-ink-amber">
            {tr.blockers.map((b) => (
              <li key={b}>{b === "conflicts" ? `${t.blockers[b]} ${tr.conflicts.join(", ")}` : t.blockers[b]}</li>
            ))}
          </ul>
        )}
        {columns && (
          <div className="grid gap-4 md:grid-cols-3">
            {columns.map(([title, teams]) => (
              <section key={title} className="flex flex-col gap-1">
                <h3 className="text-sm font-medium text-muted">{title}</h3>
                <TeamList teams={teams} />
              </section>
            ))}
          </div>
        )}
      </CardBody>
    </Card>
  );
}

function DiscardDialog({ transition: tr, onDone }: { transition: AdminTransition; onDone: () => void }) {
  const discard = useDiscardTransition();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.discardTitle}
      description={t.discardHint}
      action={t.discardButton}
      pending={discard.isPending}
      error={discard.error?.message}
      onConfirm={() =>
        discard.mutate(tr.id, {
          onSuccess: () => {
            toast({ title: t.discarded, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function PublishDialog({ transition: tr, onDone }: { transition: AdminTransition; onDone: () => void }) {
  const publish = usePublishTransition();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.publishTitle(tr.to.name)}
      description={t.publishHint}
      action={t.publishButton}
      tone="primary"
      typed={{ label: t.publishTyped, value: tr.to.name }}
      pending={publish.isPending}
      error={publish.error?.message}
      onConfirm={() =>
        publish.mutate(tr.id, {
          onSuccess: (r) => {
            toast({
              title: t.publishedToast(r.entered, r.kept),
              tone: "success",
            });
            onDone();
          },
        })
      }
    />
  );
}
