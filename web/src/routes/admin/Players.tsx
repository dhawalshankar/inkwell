import { ImageUp, MoreHorizontal, Plus } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router";
import {
  useAdminPlayers,
  useCreatePlayer,
  useDeletePhoto,
  useDeletePlayer,
  useRemoveRoster,
  useSetConsent,
  useSetRoster,
  useUpdatePlayer,
  useUploadPhoto,
  type AdminPlayer,
  type AdminPlayers,
  type PlayerSettings,
  type RosterRole,
} from "../../api/admin";
import { onSubmit } from "../../features/AuthCard";
import { PlayerAvatar } from "../../features/PlayerAvatar";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { slugify } from "../../lib/slug";
import {
  Badge,
  Button,
  Card,
  Dialog,
  DialogClose,
  DialogContent,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  EmptyState,
  Field,
  FormError,
  Query,
  SearchField,
  Select,
  Skeleton,
  Table,
  TD,
  TH,
  TR,
  useToast,
} from "../../ui";

const t = de.admin.players;
const common = de.admin;

type Season = NonNullable<AdminPlayers["season"]>;

type Open =
  | { kind: "create" }
  | { kind: "edit"; player: AdminPlayer }
  | { kind: "photo"; player: AdminPlayer }
  | { kind: "roster"; player: AdminPlayer }
  | { kind: "remove"; player: AdminPlayer }
  | { kind: "delete"; player: AdminPlayer }
  | null;

const positiveInt = (v: string | null) => (v && /^\d+$/.test(v) && Number(v) > 0 ? Number(v) : undefined);

// The team filter's value for players on no roster; team slugs never have an underscore.
const noTeam = "_ohne";

const roles: RosterRole[] = ["captain", "player", "sub"];

const fold = (s: string) =>
  s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "");

// Players is /admin/spieler: everyone who plays or played, with their details,
// photo and consent, and their team in the season shown. ?team= filters by a
// team's slug, so the teams page can link to a team's roster.
export default function Players() {
  const [params, setParams] = useSearchParams();
  const query = useAdminPlayers(positiveInt(params.get("saison")));
  const [open, setOpen] = useState<Open>(null);
  const [search, setSearch] = useState("");
  const close = () => setOpen(null);
  const season = query.data?.season ?? null;
  const team = params.get("team") ?? "";
  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: true });
  };
  // The list's entry for the player whose dialog is open, so the dialog shows what a save returned.
  const current = (p: AdminPlayer) => query.data?.players.find((x) => x.id === p.id) ?? p;
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end">
              {data.season && (
                <Select
                  label={t.seasonLabel}
                  value={String(data.season.id)}
                  onValueChange={(v) => {
                    const next = new URLSearchParams(params);
                    next.delete("team");
                    if (data.seasons.find((s) => String(s.id) === v)?.current) next.delete("saison");
                    else next.set("saison", v);
                    setParams(next, { replace: true });
                  }}
                  options={data.seasons.map((s) => ({ value: String(s.id), label: s.current ? `${s.name} (${common.current})` : s.name }))}
                />
              )}
              {data.season && (
                <Select
                  label={t.teamFilter}
                  value={team || "_alle"}
                  onValueChange={(v) => setParam("team", v === "_alle" ? "" : v)}
                  options={[
                    { value: "_alle", label: t.allTeams },
                    ...data.teams.map((tm) => ({ value: tm.slug, label: tm.name })),
                    { value: noTeam, label: t.noTeam },
                  ]}
                />
              )}
              <SearchField label={t.search} placeholder={t.searchPlaceholder} value={search} onValueChange={setSearch} className="sm:w-64" />
              <Button onClick={() => setOpen({ kind: "create" })} className="self-start sm:ml-auto">
                <Plus />
                {t.add}
              </Button>
            </div>
            {data.season && data.seasonImported && <p className="text-sm text-muted">{t.seasonImported}</p>}
            <PlayerTable data={data} team={team} search={search} onOpen={setOpen} />
          </>
        )}
      </Query>
      <Dialog open={open !== null} onOpenChange={(o) => !o && close()}>
        {open?.kind === "create" && <PlayerDialog onDone={close} />}
        {open?.kind === "edit" && <PlayerDialog player={open.player} onDone={close} />}
        {open?.kind === "photo" && <PhotoDialog player={current(open.player)} onDone={close} />}
        {open?.kind === "delete" && <DeleteDialog player={open.player} onDone={close} />}
        {open?.kind === "roster" && season && query.data && (
          <RosterDialog player={open.player} season={season} teams={query.data.teams} onDone={close} />
        )}
        {open?.kind === "remove" && season && <RemoveDialog player={open.player} season={season} onDone={close} />}
      </Dialog>
    </div>
  );
}

function PlayerTable({ data, team, search, onOpen }: { data: AdminPlayers; team: string; search: string; onOpen: (o: Open) => void }) {
  const teamID = data.teams.find((tm) => tm.slug === team)?.id;
  const shown = useMemo(() => {
    const q = fold(search.trim());
    return data.players.filter((p) => {
      if (team === noTeam && p.roster) return false;
      if (team && team !== noTeam && p.roster?.teamId !== teamID) return false;
      return !q || [p.name, p.nickname ?? "", p.slug, ...p.aliases].some((s) => fold(s).includes(q));
    });
  }, [data.players, team, teamID, search]);
  if (data.players.length === 0) return <EmptyState title={t.empty} />;
  const season = data.season;
  return (
    <>
      <p className="text-sm text-muted" aria-live="polite">
        {t.count(shown.length, data.players.length)}
      </p>
      {shown.length === 0 ? (
        <EmptyState title={t.noMatch} />
      ) : (
        <Card className="overflow-hidden">
          <Table>
            <thead>
              <tr>
                <TH align="left">{t.playerCol}</TH>
                {season && <TH align="left">{t.rosterCol}</TH>}
                <TH className="max-sm:hidden">{t.gamesCol}</TH>
                <TH>
                  <span className="sr-only">{common.actionsCol}</span>
                </TH>
              </tr>
            </thead>
            <tbody>
              {shown.map((p) => (
                <TR key={p.id}>
                  <TD align="left" wrap>
                    <div className="flex items-center gap-3">
                      <PlayerAvatar slug={p.slug} name={p.name} className="size-8" />
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2 font-medium">
                          {p.name}
                          {p.imported && <Badge title={t.importedHint}>{common.imported}</Badge>}
                          {p.photo && (p.consentAt ? <Badge tone="success">{t.photoConsent}</Badge> : <Badge tone="warning">{t.photoNoConsent}</Badge>)}
                        </div>
                        <div className="text-xs text-muted">
                          <span className="max-sm:hidden">/player/{p.slug}</span>
                          {p.nickname && <span className="max-sm:hidden"> · </span>}
                          {p.nickname}
                          {p.aliases.length > 0 && <span className="max-sm:hidden"> · {t.aliases(p.aliases.join(", "))}</span>}
                        </div>
                      </div>
                    </div>
                  </TD>
                  {season && (
                    <TD align="left" wrap className="text-sm">
                      {p.roster ? (
                        <>
                          {p.roster.team}
                          {p.roster.role !== "player" && <span className="text-muted"> · {de.roles[p.roster.role]}</span>}
                        </>
                      ) : (
                        <span className="text-muted">{t.notOnRoster}</span>
                      )}
                    </TD>
                  )}
                  <TD className="text-sm text-muted max-sm:hidden">{p.games}</TD>
                  <TD>
                    <PlayerMenu player={p} season={season} onOpen={onOpen} />
                  </TD>
                </TR>
              ))}
            </tbody>
          </Table>
        </Card>
      )}
    </>
  );
}

function PlayerMenu({ player, season, onOpen }: { player: AdminPlayer; season: Season | null; onOpen: (o: Open) => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={t.actionsFor(player.name)}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuItem onSelect={() => onOpen({ kind: "edit", player })}>{common.edit}</DropdownMenuItem>
        <DropdownMenuItem onSelect={() => onOpen({ kind: "photo", player })}>{t.editPhoto}</DropdownMenuItem>
        {season && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => onOpen({ kind: "roster", player })}>{t.setRoster(season.name)}</DropdownMenuItem>
            {player.roster &&
              (player.seasonPlayed > 0 ? (
                <DropdownMenuItem disabled>{t.removeBlocked}</DropdownMenuItem>
              ) : (
                <DropdownMenuItem onSelect={() => onOpen({ kind: "remove", player })}>{t.removeRoster(season.name)}</DropdownMenuItem>
              ))}
          </>
        )}
        <DropdownMenuSeparator />
        {player.seasons > 0 || player.games > 0 || player.decks > 0 ? (
          <DropdownMenuItem disabled>{t.deleteBlocked}</DropdownMenuItem>
        ) : (
          <DropdownMenuItem className="text-danger" onSelect={() => onOpen({ kind: "delete", player })}>
            {common.deleteSeason}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

type Form = { [K in keyof PlayerSettings]: string };

const orNull = (s: string) => (s.trim() === "" ? null : s.trim());

function PlayerDialog({ player, onDone }: { player?: AdminPlayer; onDone: () => void }) {
  const createPlayer = useCreatePlayer();
  const updatePlayer = useUpdatePlayer();
  const toast = useToast();
  const [form, setForm] = useState<Form>(() => ({
    slug: player?.slug ?? "",
    name: player?.name ?? "",
    nickname: player?.nickname ?? "",
    discord: player?.discord ?? "",
  }));
  // A new player's address follows their name until it is edited by hand.
  const [slugTouched, setSlugTouched] = useState(Boolean(player));
  const set = (k: keyof Form, v: string) => setForm((f) => ({ ...f, [k]: v }));
  const pending = createPlayer.isPending || updatePlayer.isPending;
  const error = (player ? updatePlayer.error : createPlayer.error)?.message;

  const save = () => {
    const settings: PlayerSettings = { slug: form.slug.trim(), name: form.name.trim(), nickname: orNull(form.nickname), discord: orNull(form.discord) };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (player) updatePlayer.mutate({ id: player.id, ...settings }, { onSuccess: done(t.saved) });
    else createPlayer.mutate(settings, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent
      title={player ? t.editTitle(player.name) : t.createTitle}
      description={player ? t.editIntro : t.createIntro}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field
          label={t.nameLabel}
          required
          maxLength={60}
          value={form.name}
          onChange={(e) => {
            const name = e.target.value;
            setForm((f) => ({ ...f, name, slug: slugTouched ? f.slug : slugify(name) }));
          }}
        />
        <Field
          label={t.slugLabel}
          required
          maxLength={60}
          pattern="[a-z0-9]+(-[a-z0-9]+)*"
          value={form.slug}
          onChange={(e) => {
            setSlugTouched(true);
            set("slug", e.target.value);
          }}
          hint={player && form.slug !== player.slug ? t.slugChanged(player.slug) : t.slugHint(form.slug)}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.nicknameLabel} maxLength={40} value={form.nickname} onChange={(e) => set("nickname", e.target.value)} />
          <Field
            label={t.discordLabel}
            maxLength={40}
            pattern="[^\s/:<>@]+"
            value={form.discord}
            onChange={(e) => set("discord", e.target.value)}
            hint={t.discordHint}
          />
        </div>
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <DialogClose asChild>
            <Button variant="secondary">{common.cancel}</Button>
          </DialogClose>
          <Button type="submit" disabled={pending}>
            {player ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

// PhotoDialog shows the stored photo (admins only), replaces or removes it and
// records the player's consent. It stays open after each step, so consent can
// follow an upload.
function PhotoDialog({ player, onDone }: { player: AdminPlayer; onDone: () => void }) {
  const upload = useUploadPhoto();
  const remove = useDeletePhoto();
  const consent = useSetConsent();
  const toast = useToast();
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<string | null>(null);
  useEffect(() => {
    if (!file) return setPreview(null);
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);
  const pending = upload.isPending || remove.isPending || consent.isPending;
  const told = (title: string) => () => toast({ title, tone: "success" });

  return (
    <DialogContent title={t.photoTitle(player.name)} description={t.photoIntro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
      <form
        className="flex flex-col gap-4"
        onSubmit={onSubmit(
          () =>
            file &&
            upload.mutate(
              { id: player.id, file },
              {
                onSuccess: () => {
                  setFile(null);
                  told(t.photoSaved)();
                },
              },
            ),
        )}
      >
        <div className="flex items-center gap-4">
          {preview ? (
            <img src={preview} alt={t.photoPreview} className="size-24 rounded-lg border border-border object-cover" />
          ) : player.photo ? (
            <img
              src={`/api/admin/players/${player.id}/photo?v=${encodeURIComponent(player.photo)}`}
              alt={t.photoAlt(player.name)}
              className="size-24 rounded-lg border border-border object-cover"
            />
          ) : (
            <PlayerAvatar slug={player.slug} name={player.name} className="size-24 text-xl" />
          )}
          <div className="flex flex-col gap-2 text-sm">
            {!player.photo ? (
              <p className="text-muted">{t.photoNone}</p>
            ) : player.consentAt ? (
              <p>{t.consentSince(formatDateTime(player.consentAt) ?? player.consentAt)}</p>
            ) : (
              <p className="text-muted">{t.consentMissing}</p>
            )}
            {player.photo && (
              <Button
                variant="secondary"
                size="sm"
                className="self-start"
                disabled={pending}
                onClick={() =>
                  consent.mutate(
                    { id: player.id, consent: !player.consentAt },
                    { onSuccess: told(player.consentAt ? t.consentWithdrawn : t.consentGiven) },
                  )
                }
              >
                {player.consentAt ? t.consentWithdraw : t.consentGive}
              </Button>
            )}
          </div>
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="photo-file" className="text-sm font-medium">
            {t.photoFile}
          </label>
          <input
            id="photo-file"
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            className="text-sm file:mr-3 file:rounded-lg file:border file:border-border file:bg-surface-2 file:px-3 file:py-2 file:text-sm file:font-medium"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          />
        </div>
        <FormError>{(upload.error ?? remove.error ?? consent.error)?.message}</FormError>
        <div className="flex flex-wrap justify-end gap-2">
          {player.photo && (
            <Button variant="danger" className="sm:mr-auto" disabled={pending} onClick={() => remove.mutate(player.id, { onSuccess: told(t.photoRemoved) })}>
              {t.photoRemove}
            </Button>
          )}
          <Button variant="secondary" onClick={onDone}>
            {common.done}
          </Button>
          <Button type="submit" disabled={!file || pending}>
            <ImageUp />
            {t.photoUpload}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function RosterDialog({ player, season, teams, onDone }: { player: AdminPlayer; season: Season; teams: AdminPlayers["teams"]; onDone: () => void }) {
  const setRoster = useSetRoster();
  const toast = useToast();
  const [team, setTeam] = useState(String(player.roster?.teamId ?? teams[0]?.id ?? ""));
  const [role, setRole] = useState<RosterRole>(player.roster?.role ?? "player");
  const locked = player.roster !== null && player.seasonPlayed > 0;
  const save = () =>
    setRoster.mutate(
      { id: player.id, season: season.id, team: Number(team), role },
      {
        onSuccess: () => {
          toast({ title: t.rosterSaved, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.rosterTitle(player.name, season.name)} description={locked ? t.rosterLocked : t.rosterIntro}>
      {teams.length === 0 ? (
        <>
          <p className="text-sm text-muted">{t.rosterNoTeams}</p>
          <div className="flex justify-end">
            <DialogClose asChild>
              <Button variant="secondary">{common.cancel}</Button>
            </DialogClose>
          </div>
        </>
      ) : (
        <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
          {locked ? (
            <p className="text-sm">
              {t.teamLabel}: {player.roster?.team}
            </p>
          ) : (
            <Select
              label={t.teamLabel}
              value={team}
              onValueChange={setTeam}
              options={teams.map((tm) => ({ value: String(tm.id), label: `${tm.name} (${t.division(tm.division)})` }))}
            />
          )}
          <Select
            label={t.roleLabel}
            value={role}
            onValueChange={(v) => setRole(v as RosterRole)}
            options={roles.map((r) => ({ value: r, label: de.roles[r] }))}
          />
          <FormError>{setRoster.error?.message}</FormError>
          <div className="flex justify-end gap-2">
            <DialogClose asChild>
              <Button variant="secondary">{common.cancel}</Button>
            </DialogClose>
            <Button type="submit" disabled={setRoster.isPending}>
              {common.save}
            </Button>
          </div>
        </form>
      )}
    </DialogContent>
  );
}

function RemoveDialog({ player, season, onDone }: { player: AdminPlayer; season: Season; onDone: () => void }) {
  const removeRoster = useRemoveRoster();
  const toast = useToast();
  const remove = () =>
    removeRoster.mutate(
      { id: player.id, season: season.id },
      {
        onSuccess: () => {
          toast({ title: t.removed, tone: "success" });
          onDone();
        },
      },
    );
  return (
    <DialogContent title={t.removeConfirm(player.name, season.name)} description={t.removeHint}>
      <FormError>{removeRoster.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{common.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={remove} disabled={removeRoster.isPending}>
          {t.removeButton}
        </Button>
      </div>
    </DialogContent>
  );
}

function DeleteDialog({ player, onDone }: { player: AdminPlayer; onDone: () => void }) {
  const deletePlayer = useDeletePlayer();
  const toast = useToast();
  const remove = () =>
    deletePlayer.mutate(player.id, {
      onSuccess: () => {
        toast({ title: t.deleted, tone: "success" });
        onDone();
      },
    });
  return (
    <DialogContent title={t.deleteConfirm(player.name)} description={t.deleteHint}>
      <FormError>{deletePlayer.error?.message}</FormError>
      <div className="flex justify-end gap-2">
        <DialogClose asChild>
          <Button variant="secondary">{common.cancel}</Button>
        </DialogClose>
        <Button variant="danger" onClick={remove} disabled={deletePlayer.isPending}>
          {common.deleteSeason}
        </Button>
      </div>
    </DialogContent>
  );
}
