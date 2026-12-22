import { ArrowLeft, ExternalLink, MoreHorizontal, Plus, Trash2, X } from "lucide-react";
import { useId, useState } from "react";
import { Link, useNavigate } from "react-router";
import {
  useAdminResult,
  useLiveResult,
  usePublishResult,
  useReopenResult,
  useResetResult,
  useSaveResult,
  type AdminResult,
  type ResultDeck,
  type ResultPlayer,
  type Winner,
} from "../../../api/adminResults";
import { ApiError, fieldError, formError } from "../../../api/client";
import { ConfirmDialog } from "../../../features/admin/ConfirmDialog";
import { InkIcon, type Ink } from "../../../features/InkPair";
import { DialogSwitch, useDialog } from "../../../features/admin/useDialog";
import { onSubmit } from "../../../features/AuthCard";
import { TextArea } from "../../../features/TextArea";
import { de } from "../../../i18n/de";
import { cn } from "../../../lib/cn";
import { formatLongMatchDate } from "../../../lib/format";
import {
  Badge,
  Button,
  Card,
  CardBody,
  CardHeader,
  CardTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  EmptyState,
  Field,
  FormError,
  Query,
  Select,
  Skeleton,
  useToast,
} from "../../../ui";
import { canAddDecider, emptyTable, fromMatch, isDecider, sameForm, score, tableScore, toBody, type FormTable, type GameSlot } from "./form";

const t = de.admin.results;

const inks: Ink[] = ["amber", "amethyst", "emerald", "ruby", "sapphire", "steel"];
const inkName = (ink: string) => ink[0].toUpperCase() + ink.slice(1);
const inkLabel = (combo: string) => combo.split("_").map(inkName).join(" / ");

type Side = "a" | "b";

export function ResultEditor({ id }: { id: number }) {
  const query = useAdminResult(id);
  // A new form after a save or reset, so it starts from what the server kept.
  const [version, setVersion] = useState(0);
  return (
    <Query query={query} loading={<Skeleton className="h-96" />}>
      {(m) =>
        m.format === "dach2027" ? (
          <DuelResult m={m} />
        ) : (
          <div className="flex flex-col gap-4">
            <Header m={m} onReset={() => setVersion((v) => v + 1)} />
            <Editor key={version} m={m} onSaved={() => setVersion((v) => v + 1)} />
          </div>
        )
      }
    </Query>
  );
}

function Header({ m, onReset }: { m: AdminResult; onReset: () => void }) {
  const publish = usePublishResult(m.id);
  const live = useLiveResult(m.id);
  const toast = useToast();
  const dialog = useDialog<{ reset: void }>();
  const date = m.scheduledAt ? formatLongMatchDate(m.scheduledAt) : null;
  const where = m.stageLabel ?? t.matchday(m.matchday?.no ?? null);
  const canPublish = m.hasResult || m.isLive;
  const err = publish.error ?? live.error;
  const setPublished = (on: boolean) =>
    publish.mutate(on, { onSuccess: () => toast({ title: on ? t.published : t.unpublished, tone: "success" }) });
  const setLive = (on: boolean) =>
    live.mutate(on, {
      onSuccess: (r) => toast({ title: on ? t.nowLive : m.published && !r.published ? t.liveEndedUnpublished : t.liveEnded, tone: "success" }),
    });
  return (
    <div className="flex flex-col gap-3">
      <Link to={`/admin/ergebnisse?saison=${m.season.id}`} className="inline-flex items-center gap-1 text-sm">
        <ArrowLeft className="size-4" />
        {t.back}
      </Link>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <h2 className="text-xl break-words">
            {m.teamA.name} – {m.teamB.name}
          </h2>
          <p className="text-sm text-muted">
            {m.season.name} · {where} · {de.levels(m.format === "dach2027").name(m.division)}
            {date && ` · ${date}`}
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {m.isLive && <Badge tone="danger">{t.state.live}</Badge>}
            <Badge tone={m.published ? "success" : undefined}>{m.published ? t.state.published : t.state.unpublished}</Badge>
            {!m.hasResult && <Badge tone="warning">{t.state.incomplete}</Badge>}
            {m.imported && <Badge title={t.imported}>{de.admin.imported}</Badge>}
            <Link to={`/match/${m.id}`} className="inline-flex items-center gap-1 text-sm">
              {t.publicPage}
              <ExternalLink className="size-3.5" />
            </Link>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {m.hasResult && !m.published && (
            <Button onClick={() => setPublished(true)} disabled={publish.isPending}>
              {t.publish}
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="secondary" size="icon" aria-label={t.more}>
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              {m.published ? (
                <DropdownMenuItem onSelect={() => setPublished(false)}>{t.unpublish}</DropdownMenuItem>
              ) : (
                <DropdownMenuItem disabled={!canPublish} hint={canPublish ? undefined : t.publishHint} onSelect={() => setPublished(true)}>
                  {t.publish}
                </DropdownMenuItem>
              )}
              {m.isLive ? (
                <DropdownMenuItem hint={m.published && !m.hasResult ? t.endLiveHint : undefined} onSelect={() => setLive(false)}>
                  {t.endLive}
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem disabled={m.hasResult} hint={m.hasResult ? t.liveHint : undefined} onSelect={() => setLive(true)}>
                  {t.goLive}
                </DropdownMenuItem>
              )}
              <DropdownMenuSeparator />
              <DropdownMenuItem
                className="text-danger"
                disabled={m.followed}
                hint={m.followed ? t.followedResetHint : undefined}
                onSelect={() => dialog.open("reset")}
              >
                {t.reset}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      {m.roomSeated && !m.hasResult && <p className="rounded-lg border border-warning bg-surface-2 p-3 text-sm">{t.roomSeated}</p>}
      {m.followed && <p className="rounded-lg border border-warning bg-surface-2 p-3 text-sm">{t.followed}</p>}
      <FormError>{err?.message}</FormError>
      <DialogSwitch
        dialog={dialog}
        views={{
          reset: () => (
            <ResetDialog
              id={m.id}
              onDone={() => {
                dialog.close();
                onReset();
              }}
            />
          ),
        }}
      />
    </div>
  );
}

function ResetDialog({ id, onDone }: { id: number; onDone: () => void }) {
  const reset = useResetResult(id);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.resetTitle}
      description={t.resetHint}
      action={t.resetButton}
      pending={reset.isPending}
      error={reset.error?.message}
      onConfirm={() =>
        reset.mutate(undefined, {
          onSuccess: () => {
            toast({ title: t.resetDone, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}

function DuelResult({ m }: { m: AdminResult }) {
  const dialog = useDialog<{ reopen: number }>();
  const date = m.scheduledAt ? formatLongMatchDate(m.scheduledAt) : null;
  const where = m.stageLabel ?? t.matchday(m.matchday?.no ?? null);
  return (
    <div className="flex flex-col gap-3">
      <Link to={`/admin/ergebnisse?saison=${m.season.id}`} className="inline-flex items-center gap-1 text-sm">
        <ArrowLeft className="size-4" />
        {t.back}
      </Link>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <h2 className="text-xl break-words">
            {m.teamA.name} – {m.teamB.name}
          </h2>
          <p className="text-sm text-muted">
            {m.season.name} · {where} · {de.levels(m.format === "dach2027").name(m.division)}
            {date && ` · ${date}`}
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {m.isLive && (m.inReview ? <Badge tone="warning">{de.status.review}</Badge> : <Badge tone="danger">{t.state.live}</Badge>)}
            <Badge tone={m.published ? "success" : undefined}>{m.published ? t.state.published : t.state.unpublished}</Badge>
            {m.dachRevision != null ? <Badge>{t.duel.revision(m.dachRevision, m.dachCorrection)}</Badge> : <Badge tone="warning">{t.state.incomplete}</Badge>}
            <Link to={`/match/${m.id}`} className="inline-flex items-center gap-1 text-sm">
              {t.duel.room}
              <ExternalLink className="size-3.5" />
            </Link>
          </div>
        </div>
        {m.dachRevision != null && (
          <Button variant="secondary" onClick={() => dialog.open("reopen", m.dachRevision!)}>
            {t.duel.reopen}
          </Button>
        )}
      </div>
      <p className="rounded-lg border border-border bg-surface-2 p-3 text-sm">{m.dachRevision != null ? t.duel.hint : t.duel.noResult}</p>
      <DialogSwitch dialog={dialog} views={{ reopen: (revision) => <ReopenDialog id={m.id} revision={revision} onDone={dialog.close} /> }} />
    </div>
  );
}

const maxReopenReason = 1000;

function ReopenDialog({ id, revision, onDone }: { id: number; revision: number; onDone: () => void }) {
  const reopen = useReopenResult(id);
  const toast = useToast();
  const [reason, setReason] = useState("");
  const err = reopen.error;
  return (
    <ConfirmDialog
      title={t.duel.reopenTitle(revision)}
      description={t.duel.reopenHint}
      action={t.duel.reopenButton}
      pending={reopen.isPending}
      disabled={!reason.trim() || !!fieldError(err, "revision")}
      error={formError(err, ["reason"])}
      onConfirm={() =>
        reopen.mutate({ revision, reason: reason.trim() }, () => {
          toast({ title: t.duel.reopened, tone: "success" });
          onDone();
        })
      }
    >
      <TextArea
        label={t.duel.reason}
        hint={t.duel.reasonHint}
        value={reason}
        maxLength={maxReopenReason}
        error={fieldError(err, "reason")}
        onChange={(e) => setReason(e.target.value)}
      />
    </ConfirmDialog>
  );
}

// errorAt finds a server error about field of the form's table i, where the
// request listed only the tables with something entered.
function errorAt(err: Error | null, index: number[], i: number, field: string) {
  if (!(err instanceof ApiError) || !err.field) return undefined;
  return err.field === `tables.${index.indexOf(i)}.${field}` && index.includes(i) ? err.message : undefined;
}

const placedFields = /^(tables\.\d+\.|scoreA$|scoreB$|complete$)/;

function Editor({ m, onSaved }: { m: AdminResult; onSaved: () => void }) {
  const save = useSaveResult(m.id);
  const toast = useToast();
  const navigate = useNavigate();
  const [initial] = useState(() => fromMatch(m));
  const [form, setForm] = useState(initial);
  const [sentIndex, setSentIndex] = useState<number[]>([]);
  const dirty = !sameForm(form, initial);
  const err = save.error;
  const now = score(form);
  const fieldErr = (i: number, field: string) => errorAt(err, sentIndex, i, field);

  const setTable = (i: number, table: FormTable) => setForm((f) => ({ ...f, tables: f.tables.map((x, j) => (j === i ? table : x)) }));
  const addDecider = () => setForm((f) => ({ ...f, tables: [...f.tables, emptyTable(f.tables.at(-1)!.tableNo + 1)] }));
  const removeDecider = () => setForm((f) => ({ ...f, tables: f.tables.slice(0, -1) }));

  const submit = () => {
    const { body, index } = toBody(form);
    setSentIndex(index);
    save.mutate(body, {
      onSuccess: () => {
        toast({ title: t.saved, tone: "success", action: { label: t.toPublic, onClick: () => navigate(`/match/${m.id}`) } });
        onSaved();
      },
    });
  };

  const winner = now.a > now.b ? m.teamA.name : now.b > now.a ? m.teamB.name : null;
  const lastDecider = form.tables.at(-1)!;

  return (
    <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
      <Card className="sticky top-16 z-20">
        <CardBody className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-3 sm:py-3">
          <div className="flex items-baseline gap-3">
            <span className="text-xs font-medium text-muted">{t.score}</span>
            <output aria-label={t.score} className="text-2xl font-semibold tabular-nums">
              {now.a}:{now.b}
            </output>
          </div>
          <div className="text-xs text-muted">
            {now.official ? t.officialScoreHint : t.scoreHint}
            {" · "}
            {winner ? t.winner(winner) : m.knockout && form.complete ? <span className="text-danger">{t.needsWinner}</span> : t.level}
          </div>
        </CardBody>
      </Card>

      {form.tables.map((table, i) => (
        <TableCard
          key={table.tableNo}
          m={m}
          table={table}
          deciderNo={isDecider(table.tableNo) ? table.tableNo - 3 : 0}
          onChange={(next) => setTable(i, next)}
          error={(field) => fieldErr(i, field)}
          onRemove={isDecider(table.tableNo) && table === lastDecider ? removeDecider : undefined}
        />
      ))}
      {canAddDecider(form, m.knockout) && (
        <div>
          <Button variant="secondary" onClick={addDecider}>
            <Plus />
            {t.addDecider}
          </Button>
        </div>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t.officialTitle}</CardTitle>
        </CardHeader>
        <CardBody className="flex flex-col gap-4">
          <p className="text-sm text-muted">{t.officialIntro}</p>
          <div className="grid grid-cols-2 gap-4 sm:max-w-md">
            <Field
              label={t.officialFor(m.teamA.name)}
              type="number"
              inputMode="numeric"
              min={0}
              max={99}
              value={form.scoreA}
              error={fieldErrorOf(err, "scoreA")}
              onChange={(e) => setForm((f) => ({ ...f, scoreA: e.target.value }))}
            />
            <Field
              label={t.officialFor(m.teamB.name)}
              type="number"
              inputMode="numeric"
              min={0}
              max={99}
              value={form.scoreB}
              error={fieldErrorOf(err, "scoreB")}
              onChange={(e) => setForm((f) => ({ ...f, scoreB: e.target.value }))}
            />
          </div>
        </CardBody>
      </Card>

      <Card>
        <CardBody className="flex flex-col gap-3">
          <label className="flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              className="mt-0.5 size-4 accent-[var(--accent)]"
              checked={form.complete}
              aria-describedby="result-complete-hint"
              onChange={(e) => setForm((f) => ({ ...f, complete: e.target.checked }))}
            />
            <span>
              <span className="font-medium">{t.complete}</span>
              <span id="result-complete-hint" className="block text-xs text-muted">
                {t.completeHint}
              </span>
            </span>
          </label>
          {fieldErrorOf(err, "complete") && (
            <p role="alert" className="text-xs text-danger">
              {fieldErrorOf(err, "complete")}
            </p>
          )}
          <FormError>{err && !(err instanceof ApiError && err.field && placedFields.test(err.field)) ? err.message : undefined}</FormError>
          <div className="flex flex-wrap items-center justify-end gap-3">
            {dirty && <Badge tone="warning">{t.unsaved}</Badge>}
            <Button type="submit" disabled={save.isPending} aria-busy={save.isPending || undefined}>
              {de.admin.save}
            </Button>
          </div>
        </CardBody>
      </Card>
    </form>
  );
}

const fieldErrorOf = (err: Error | null, field: string) => (err instanceof ApiError && err.field === field ? err.message : undefined);

function ErrorText({ children }: { children?: string }) {
  if (!children) return null;
  return (
    <p role="alert" className="text-xs text-danger">
      {children}
    </p>
  );
}

function TableCard({
  m,
  table,
  deciderNo,
  onChange,
  error,
  onRemove,
}: {
  m: AdminResult;
  table: FormTable;
  deciderNo: number;
  onChange: (t: FormTable) => void;
  error: (field: string) => string | undefined;
  onRemove?: () => void;
}) {
  const title = deciderNo ? t.decider(deciderNo) : t.table(table.tableNo);
  const [a, b] = tableScore(table);
  const setGame = (j: number, g: GameSlot) => {
    let games = table.games.map((x, k) => (k === j ? g : x));
    // Game 2 can't stand without game 1.
    if (j === 0 && g.winner === "") games = games.map((x, k) => (k > 0 ? { ...x, winner: "" as const } : x));
    onChange({ ...table, games });
  };
  return (
    <Card>
      <section aria-label={title}>
        <CardHeader>
          <CardTitle>{title}</CardTitle>
          <div className="flex items-center gap-2">
            <span className="text-lg font-semibold tabular-nums">
              {a}:{b}
            </span>
            {onRemove && (
              <Button variant="ghost" size="icon" aria-label={t.removeDecider} onClick={onRemove}>
                <Trash2 />
              </Button>
            )}
          </div>
        </CardHeader>
        <CardBody className="flex flex-col gap-4">
          <ErrorText>{error("tableNo")}</ErrorText>
          <div className="grid gap-4 sm:grid-cols-2">
            <SideFields side="a" m={m} table={table} onChange={onChange} error={error} />
            <SideFields side="b" m={m} table={table} onChange={onChange} error={error} />
          </div>
          <div className="flex flex-col divide-y divide-border">
            {table.games.map((g, j) => (
              <GameRow
                key={j}
                no={j + 1}
                m={m}
                game={g}
                disabled={j > 0 && table.games[j - 1].winner === ""}
                onChange={(next) => setGame(j, next)}
                error={(field) => error(`games.${j}.${field}`)}
              />
            ))}
          </div>
        </CardBody>
      </section>
    </Card>
  );
}

const roleSuffix = (p: ResultPlayer) => (t.roles[p.role] ? `${p.name} (${t.roles[p.role]})` : p.name);

type SideValue = { player: number | null; deck: number | null; ink: string[] };

const sideOf = (table: FormTable, side: Side): SideValue =>
  side === "a" ? { player: table.playerA, deck: table.deckA, ink: table.inkA } : { player: table.playerB, deck: table.deckB, ink: table.inkB };

function withSide(table: FormTable, side: Side, v: SideValue): FormTable {
  return side === "a" ? { ...table, playerA: v.player, deckA: v.deck, inkA: v.ink } : { ...table, playerB: v.player, deckB: v.deck, inkB: v.ink };
}

function SideFields({
  side,
  m,
  table,
  onChange,
  error,
}: {
  side: Side;
  m: AdminResult;
  table: FormTable;
  onChange: (t: FormTable) => void;
  error: (field: string) => string | undefined;
}) {
  const team = side === "a" ? m.teamA : m.teamB;
  const decks: ResultDeck[] = m.decks[side];
  const key = side === "a" ? "A" : "B";
  const value = sideOf(table, side);
  const set = (patch: Partial<SideValue>) => onChange(withSide(table, side, { ...value, ...patch }));
  const pickDeck = (v: string) => {
    const d = decks.find((x) => String(x.id) === v);
    set(d ? { deck: d.id, player: d.playerId, ink: d.inks.split("_") } : { deck: null });
  };
  const pickPlayer = (player: number | null) => {
    const deck = decks.find((d) => d.id === value.deck);
    set(deck && player !== null && deck.playerId !== player ? { player, deck: null } : { player });
  };
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <h3 className="truncate text-sm font-semibold">{team.name}</h3>
      <div className="flex flex-col gap-1">
        <Select
          label={t.playerFor(team.name)}
          value={value.player == null ? "none" : String(value.player)}
          onValueChange={(v) => pickPlayer(v === "none" ? null : Number(v))}
          options={[{ value: "none", label: t.noPlayer }, ...team.players.map((p) => ({ value: String(p.id), label: roleSuffix(p) }))]}
          className="w-full"
        />
        <ErrorText>{error(`player${key}`)}</ErrorText>
      </div>
      {decks.length > 0 && (
        <div className="flex flex-col gap-1">
          <Select
            label={t.deckFor(team.name)}
            value={value.deck == null ? "none" : String(value.deck)}
            onValueChange={pickDeck}
            options={[{ value: "none", label: t.noDeck }, ...decks.map((d) => ({ value: String(d.id), label: t.deck(d.slot, d.player, inkLabel(d.inks)) }))]}
            className="w-full"
          />
          <ErrorText>{error(`deck${key}`)}</ErrorText>
        </div>
      )}
      <InkPicker label={t.inksFor(team.name)} value={value.ink} onChange={(ink) => set({ ink })} error={error(`ink${key}`)} />
    </div>
  );
}

// InkPicker toggles up to two inks; a third stays off until one is taken back.
function InkPicker({ label, value, onChange, error }: { label: string; value: string[]; onChange: (v: string[]) => void; error?: string }) {
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <span id={id} className="text-xs font-medium text-muted">
        {label} <span className="font-normal">({t.inkHint})</span>
      </span>
      <div role="group" aria-labelledby={id} className="flex flex-wrap gap-1">
        {inks.map((ink) => {
          const on = value.includes(ink);
          return (
            <button
              key={ink}
              type="button"
              aria-pressed={on}
              aria-label={inkName(ink)}
              title={inkName(ink)}
              disabled={!on && value.length >= 2}
              onClick={() => onChange(on ? value.filter((i) => i !== ink) : [...value, ink])}
              className={cn(
                "flex size-9 items-center justify-center rounded-lg border transition duration-150 disabled:opacity-30",
                on ? "border-accent bg-surface-2 ring-1 ring-accent" : "border-border bg-surface opacity-60 hover:opacity-100",
              )}
            >
              <InkIcon ink={ink} className="size-5" />
            </button>
          );
        })}
      </div>
      <ErrorText>{error}</ErrorText>
    </div>
  );
}

function GameRow({
  no,
  m,
  game,
  disabled,
  onChange,
  error,
}: {
  no: number;
  m: AdminResult;
  game: GameSlot;
  disabled: boolean;
  onChange: (g: GameSlot) => void;
  error: (field: string) => string | undefined;
}) {
  const name = useId();
  const choices: { value: Winner; label: string }[] = [
    { value: "a", label: m.teamA.name },
    { value: "b", label: m.teamB.name },
    { value: "draw", label: t.draw },
  ];
  const pick = (w: Winner) => onChange({ ...game, winner: w, overtime: w === "draw" ? true : game.overtime });
  const msg = error("winner") ?? error("gameNo");
  return (
    <fieldset disabled={disabled} className="flex min-w-0 flex-col gap-2 py-3 first:pt-0 last:pb-0 disabled:opacity-50">
      <legend className="sr-only">{t.game(no)}</legend>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <span aria-hidden className="w-16 text-sm font-medium">
          {t.game(no)}
        </span>
        <div role="radiogroup" aria-label={t.winnerLabel(no)} className="flex w-full rounded-lg border border-border p-0.5 sm:inline-flex sm:w-auto">
          {choices.map((c) => (
            <label
              key={c.value}
              className={cn(
                "min-w-0 flex-1 cursor-pointer truncate rounded-md px-1.5 py-1 text-center text-xs sm:max-w-32 sm:px-2.5 sm:text-sm sm:flex-none has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-accent",
                game.winner === c.value ? "bg-accent text-accent-fg" : "hover:bg-surface-2",
              )}
            >
              <input type="radio" className="sr-only" name={name} value={c.value} checked={game.winner === c.value} onChange={() => pick(c.value)} />
              {c.label}
            </label>
          ))}
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 sm:pl-19">
        <label className="flex items-center gap-1.5 text-sm" title={t.overtimeHint}>
          <input
            type="checkbox"
            className="size-4 accent-[var(--accent)]"
            checked={game.overtime}
            disabled={game.winner === "draw"}
            onChange={(e) => onChange({ ...game, overtime: e.target.checked })}
          />
          {t.overtime}
        </label>
        <label className="flex items-center gap-1.5 text-sm" title={t.awardedHint}>
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={game.awarded} onChange={(e) => onChange({ ...game, awarded: e.target.checked })} />
          {t.awarded}
        </label>
        <Select
          label={t.onPlayLabel(no)}
          hideLabel
          size="sm"
          disabled={disabled}
          value={game.aOnPlay == null ? "none" : game.aOnPlay ? "a" : "b"}
          onValueChange={(v) => onChange({ ...game, aOnPlay: v === "none" ? null : v === "a" })}
          options={[
            { value: "none", label: t.onPlayUnknown },
            { value: "a", label: t.onPlay(m.teamA.name) },
            { value: "b", label: t.onPlay(m.teamB.name) },
          ]}
        />
        {game.winner !== "" && (
          <Button variant="ghost" size="icon" className="ml-auto size-8" aria-label={t.clearGame(no)} onClick={() => onChange({ winner: "", overtime: false, awarded: false, aOnPlay: null })}>
            <X />
          </Button>
        )}
      </div>
      <ErrorText>{msg}</ErrorText>
    </fieldset>
  );
}

export function ResultEditorRoute({ id }: { id: string | undefined }) {
  const n = Number(id);
  if (!Number.isInteger(n) || n <= 0) return <EmptyState title={t.notFound} />;
  return <ResultEditor id={n} />;
}
