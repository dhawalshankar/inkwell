import { ImageUp, Lock, Plus } from "lucide-react";
import { useMemo, useState } from "react";
import { fieldError, formError } from "../../api/client";
import {
  minCandidateQuery,
  useAddRosterPlayer,
  useCreateRosterPlayer,
  useDeleteRosterPhoto,
  useManagerRoster,
  useRemoveRosterPlayer,
  useRosterPhotoConsent,
  useRosterCandidates,
  useUpdateRosterPlayer,
  useUploadRosterPhoto,
  type ManagerRoster,
  type ManagerRosterPlayer,
  type RosterPlayerInput,
} from "../../api/managerRoster";
import type { RosterRole } from "../../api/teams";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImageField, useImagePick } from "../../features/admin/ImageField";
import { DialogSwitch, useDialog, type DialogControl } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { PlayerLink } from "../../features/NameLink";
import { PhotoConsent } from "../../features/PhotoConsent";
import { PlayerAvatar } from "../../features/PlayerAvatar";
import { de } from "../../i18n/de";
import { formatDay } from "../../lib/format";
import {
  Badge,
  Button,
  Card,
  CardBody,
  Combobox,
  Dialog,
  DialogCancel,
  DialogContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EmptyState,
  Field,
  FormError,
  Query,
  Select,
  Skeleton,
  TD,
  TH,
  TR,
  useToast,
  type BadgeTone,
} from "../../ui";
import { useManagerContext } from "./context";
import { DachRoster } from "./DachRoster";

const t = de.manager.roster;

const roles: RosterRole[] = ["captain", "player", "sub"];
const roleTone: Record<RosterRole, BadgeTone> = { captain: "accent", player: "neutral", sub: "steel" };

type Dialogs = { create: void; edit: number; photo: number; remove: number };

// Roster is /manager/kader: the team's players this season, whom the manager
// adds, edits and removes until the season runs (Regelwerk §1.2). A season
// played under the 2027 concept has its own roster (DachRoster).
export default function Roster() {
  const { slug } = useManagerContext();
  const query = useManagerRoster(slug);
  const dialog = useDialog<Dialogs>();
  return (
    <div className="flex flex-col gap-4">
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) =>
          data.format === "dach2027" ? (
            <DachRoster slug={slug} />
          ) : !data.season ? (
            <EmptyState title={t.noSeason} />
          ) : !data.entered ? (
            <EmptyState title={t.notEntered} />
          ) : (
            <>
              <RosterHead data={data} season={data.season.name} />
              {data.locked ? <LockedNotice data={data} /> : <AddBar slug={slug} data={data} dialog={dialog} />}
              {data.players.length === 0 ? (
                <EmptyState title={t.empty} />
              ) : (
                <RosterTable data={data} dialog={dialog} />
              )}
              <DialogSwitch
                dialog={dialog}
                views={{
                  create: () => <PlayerDialog slug={slug} data={data} onDone={dialog.close} />,
                  edit: (id) => find(data, id) && <PlayerDialog slug={slug} data={data} player={find(data, id)} onDone={dialog.close} />,
                  photo: (id) => find(data, id) && <PhotoDialog slug={slug} player={find(data, id)!} />,
                  remove: (id) => find(data, id) && <RemoveDialog slug={slug} season={data.season!.name} player={find(data, id)!} onDone={dialog.close} />,
                }}
              />
            </>
          )
        }
      </Query>
    </div>
  );
}

const find = (data: ManagerRoster, id: number) => data.players.find((p) => p.id === id);

function RosterHead({ data, season }: { data: ManagerRoster; season: string }) {
  const n = data.players.length;
  const tone: BadgeTone = n < data.min ? "warning" : n > data.max ? "danger" : "success";
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <p className="text-sm font-medium">{t.intro(season)}</p>
        <Badge tone={tone}>{t.size(n, data.max)}</Badge>
      </div>
      <p className="max-w-prose text-sm text-muted">
        {t.limits(data.min, data.max)} {t.eligibility}
      </p>
    </div>
  );
}

function LockedNotice({ data }: { data: ManagerRoster }) {
  return (
    <Card role="note" aria-label={t.lockedTitle}>
      <CardBody className="flex gap-3 text-sm">
        <Lock className="mt-0.5 size-4 shrink-0 text-muted" aria-hidden />
        <div className="flex flex-col gap-1">
          <p className="font-medium">{t.lockedTitle}</p>
          <p className="max-w-prose">{t.locked(data.lockedSince && formatDay(data.lockedSince))}</p>
          {data.captainChangeUsed && <p className="text-muted">{t.captainChangeUsed}</p>}
        </div>
      </CardBody>
    </Card>
  );
}

function AddBar({ slug, data, dialog }: { slug: string; data: ManagerRoster; dialog: DialogControl<Dialogs> }) {
  const [text, setText] = useState("");
  const candidates = useRosterCandidates(slug, text);
  const add = useAddRosterPlayer(slug);
  const toast = useToast();
  const full = data.players.length >= data.max;
  const short = text.trim().length < minCandidateQuery;
  const options = useMemo(
    () =>
      short
        ? []
        : (candidates.data ?? []).map((c) => ({
            value: String(c.id),
            label: c.name,
            hint: c.lastTeam ? t.lastTeam(c.lastTeam.name) : undefined,
            keywords: [c.nickname ?? "", c.slug],
          })),
    [candidates.data, short],
  );
  // mutateAsync, since mutate's own callbacks fire only for the latest of several quick picks.
  const pick = async (value: string) => {
    const c = candidates.data?.find((x) => String(x.id) === value);
    if (!c) return;
    try {
      await add.mutateAsync({ player: c.id, role: "player" });
      toast({ title: t.added(c.name), tone: "success" });
    } catch (e) {
      toast({ title: t.addFailed(c.name), description: (e as Error).message, tone: "danger" });
    }
  };
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
        <Combobox
          label={t.addLabel}
          placeholder={t.addPlaceholder}
          empty={short ? t.addTooShort : t.addNoMatch}
          options={options}
          onSelect={pick}
          onTextChange={setText}
          disabled={full}
          className="sm:w-80"
        />
        <Button variant="secondary" onClick={() => dialog.open("create")} disabled={full}>
          <Plus />
          {t.create}
        </Button>
      </div>
      {full && <p className="text-sm text-muted">{t.full(data.max)}</p>}
    </div>
  );
}

function RosterTable({ data, dialog }: { data: ManagerRoster; dialog: DialogControl<Dialogs> }) {
  return (
    <AdminTable
      head={
        <>
          <TH align="left">{t.nameCol}</TH>
          <TH align="left">{t.roleCol}</TH>
          <TH align="left" className="max-sm:hidden">
            {t.discordCol}
          </TH>
        </>
      }
    >
      <tbody>
        {data.players.map((p) => (
          <TR key={p.id}>
            <TD align="left" wrap>
              <div className="flex items-center gap-3">
                <PlayerAvatar slug={p.slug} name={p.name} image={p.photoUrl} className="size-8" />
                <div className="min-w-0">
                  <PlayerLink slug={p.slug}>{p.name}</PlayerLink>
                  {p.nickname && <div className="truncate text-xs text-muted">„{p.nickname}“</div>}
                </div>
              </div>
            </TD>
            <TD align="left">
              <Badge tone={roleTone[p.role]}>{de.roles[p.role]}</Badge>
            </TD>
            <TD align="left" className="text-sm text-muted max-sm:hidden">
              {p.discord}
            </TD>
            <TD>
              <RowMenu label={t.actionsFor(p.name)}>
                <DropdownMenuItem onSelect={() => dialog.open("edit", p.id)}>{t.edit}</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => dialog.open("photo", p.id)}>{t.photo}</DropdownMenuItem>
                {!data.locked && (
                  <>
                    <DropdownMenuSeparator />
                    <DangerItem blocked={p.canRemove ? undefined : t.removeBlocked} onSelect={() => dialog.open("remove", p.id)}>
                      {t.remove}
                    </DangerItem>
                  </>
                )}
              </RowMenu>
            </TD>
          </TR>
        ))}
      </tbody>
    </AdminTable>
  );
}

type Form = { name: string; nickname: string; discord: string; role: RosterRole };

const orNull = (s: string) => (s.trim() === "" ? null : s.trim());

function PlayerDialog({ slug, data, player, onDone }: { slug: string; data: ManagerRoster; player?: ManagerRosterPlayer; onDone: () => void }) {
  const create = useCreateRosterPlayer(slug);
  const update = useUpdateRosterPlayer(slug);
  const toast = useToast();
  const initial: Form = { name: player?.name ?? "", nickname: player?.nickname ?? "", discord: player?.discord ?? "", role: player?.role ?? "player" };
  const [form, setForm] = useState<Form>(initial);
  const set = (k: keyof Form, v: string) => setForm((f) => ({ ...f, [k]: v }));
  const err = player ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const dirty = (Object.keys(initial) as (keyof Form)[]).some((k) => form[k] !== initial[k]);

  const captain = data.players.find((p) => p.role === "captain" && p.id !== player?.id);
  const captainStays = data.locked && player?.role === "captain";
  const options = roles
    .filter((r) => !(r === "captain" && data.locked && data.captainChangeUsed && player?.role !== "captain"))
    .map((r) => ({ value: r, label: de.roles[r] }));
  const roleHint = captainStays
    ? t.captainStays
    : form.role === "captain" && player?.role !== "captain" && captain
      ? `${t.captainHint(captain.name)}${data.locked ? ` ${t.captainChangeHint}` : ""}`
      : undefined;

  const save = () => {
    const input: RosterPlayerInput = { name: form.name.trim(), nickname: orNull(form.nickname), discord: orNull(form.discord), role: form.role };
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (player) update.mutate({ id: player.id, ...input }, { onSuccess: done(t.saved) });
    else create.mutate(input, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent
      title={player ? t.editTitle(player.name) : t.createTitle}
      description={player ? t.editIntro : `${t.createIntro} ${t.eligibility}`}
      className="max-h-[calc(100dvh-2rem)] overflow-y-auto"
      dirty={dirty}
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <Field label={t.nameLabel} required maxLength={60} value={form.name} error={fieldError(err, "name")} onChange={(e) => set("name", e.target.value)} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t.nicknameLabel} maxLength={40} value={form.nickname} error={fieldError(err, "nickname")} onChange={(e) => set("nickname", e.target.value)} />
          <Field
            label={t.discordLabel}
            maxLength={40}
            pattern="[^\s/:<>@]+"
            value={form.discord}
            error={fieldError(err, "discord")}
            onChange={(e) => set("discord", e.target.value)}
            hint={t.discordHint}
          />
        </div>
        <div className="flex flex-col gap-1">
          <Select label={t.roleLabel} value={form.role} disabled={captainStays} onValueChange={(v) => set("role", v)} options={options} />
          {roleHint && <p className="text-xs text-muted">{roleHint}</p>}
          {fieldError(err, "role") && <p className="text-xs text-danger">{fieldError(err, "role")}</p>}
        </div>
        <FormError>{formError(err, ["name", "nickname", "discord", "role"])}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{de.admin.cancel}</DialogCancel>
          <Button type="submit" disabled={pending} aria-busy={pending || undefined}>
            {player ? de.admin.save : de.admin.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

// PhotoDialog replaces or removes a player's public photo. It stays open after an upload.
function PhotoDialog({ slug, player }: { slug: string; player: ManagerRosterPlayer }) {
  const upload = useUploadRosterPhoto(slug);
  const remove = useDeleteRosterPhoto(slug);
  const consent = useRosterPhotoConsent(slug);
  const toast = useToast();
  const image = useImagePick();
  // A new input after each upload, so it doesn't still show the uploaded file.
  const [picker, setPicker] = useState(0);
  const [confirming, setConfirming] = useState(false);
  const pending = upload.isPending || remove.isPending;

  return (
    <DialogContent title={t.photoTitle(player.name)} description={t.photoIntro} className="max-h-[calc(100dvh-2rem)] overflow-y-auto" dirty={image.file !== null}>
      <form
        className="flex flex-col gap-4"
        onSubmit={onSubmit(
          () =>
            image.file &&
            upload.mutate(
              { id: player.id, file: image.file },
              {
                onSuccess: () => {
                  image.clear();
                  setPicker((n) => n + 1);
                  toast({ title: t.photoSaved, tone: "success" });
                },
              },
            ),
        )}
      >
        <div className="flex items-center gap-4">
          {image.preview ? (
            <img src={image.preview} alt={t.photoPreview} className="size-24 rounded-lg border border-border object-cover" />
          ) : player.photoUrl ? (
            <img src={player.photoUrl} alt={t.photoAlt(player.name)} className="size-24 rounded-lg border border-border object-cover" />
          ) : (
            <PlayerAvatar slug={player.slug} name={player.name} className="size-24 text-xl" />
          )}
          {!player.photoUrl && !image.preview && <p className="text-sm text-muted">{t.photoNone}</p>}
        </div>
        <ImageField key={picker} label={t.photoFile} error={image.error} onPick={image.pick} />
        <FormError>{upload.error?.message}</FormError>
        <div className="flex flex-wrap justify-end gap-2">
          {player.photoUrl && (
            <Button variant="danger" className="sm:mr-auto" disabled={pending} onClick={() => setConfirming(true)}>
              {t.photoRemove}
            </Button>
          )}
          <DialogCancel>{de.admin.done}</DialogCancel>
          <Button type="submit" disabled={!image.file || pending}>
            <ImageUp />
            {t.photoUpload}
          </Button>
        </div>
      </form>
      <PhotoConsent
        name={player.name}
        consent={player.photoConsent}
        pending={consent.isPending}
        error={consent.error?.message}
        onChange={(value, onSuccess) => consent.mutate({ id: player.id, consent: value }, { onSuccess })}
      />
      <Dialog open={confirming} onOpenChange={setConfirming}>
        {confirming && (
          <ConfirmDialog
            title={t.photoRemoveConfirm(player.name)}
            description={t.photoRemoveHint}
            action={t.photoRemove}
            pending={remove.isPending}
            error={remove.error?.message}
            onConfirm={() =>
              remove.mutate(player.id, {
                onSuccess: () => {
                  setConfirming(false);
                  toast({ title: t.photoRemoved, tone: "success" });
                },
              })
            }
          />
        )}
      </Dialog>
    </DialogContent>
  );
}

function RemoveDialog({ slug, season, player, onDone }: { slug: string; season: string; player: ManagerRosterPlayer; onDone: () => void }) {
  const remove = useRemoveRosterPlayer(slug);
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.removeConfirm(player.name)}
      description={t.removeHint(player.name, season)}
      action={t.remove}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(player.id, {
          onSuccess: () => {
            toast({ title: t.removed(player.name), tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
