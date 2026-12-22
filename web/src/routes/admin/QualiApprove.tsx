import { useMemo, useState } from "react";
import { useAdminPlayers, useAdminTeams, type AdminPlayer, type AdminTeam } from "../../api/admin";
import { useApproveRegistration, type AdminRegistration, type AdminTournamentDetail, type Approval } from "../../api/adminQuali";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { fold } from "../../lib/fold";
import { Badge, Button, Combobox, DialogCancel, DialogContent, FormError, Select, Skeleton, useToast } from "../../ui";

const t = de.admin.quali;
const common = de.admin;
const newTeam = "new";

// The server's rule for a taken name (teamTaken). Looser matches are only
// pointed out: the contact becomes the picked team's manager.
const sameTeam = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();
const same = (a: string, b: string) => fold(a.trim()) === fold(b.trim());

// Only a name exactly one person has is suggested.
function suggestions(registration: AdminRegistration, players: AdminPlayer[]): (number | null)[] {
  return registration.players.map((name) => {
    const hits = players.filter((p) => same(p.name, name.name));
    return hits.length === 1 ? hits[0].id : null;
  });
}

type Props = {
  data: AdminTournamentDetail;
  registration: AdminRegistration;
  onDone: () => void;
  onInvite: (a: Approval) => void;
};

export function ApproveDialog(props: Props) {
  const teams = useAdminTeams(undefined);
  const players = useAdminPlayers(undefined);
  if (teams.data && players.data) {
    return <ApproveForm {...props} teams={teams.data.teams} players={players.data.players.filter((p) => !p.erased)} />;
  }
  const error = teams.error ?? players.error;
  return (
    <DialogContent title={t.approveTitle(props.registration.teamName)} description={t.approveHint}>
      <div className="flex flex-col gap-4">
        {error ? <FormError>{error.message}</FormError> : <Skeleton className="h-64" />}
        <div className="flex justify-end">
          <DialogCancel>{common.cancel}</DialogCancel>
        </div>
      </div>
    </DialogContent>
  );
}

function ApproveForm({ data, registration, onDone, onInvite, teams, players }: Props & { teams: AdminTeam[]; players: AdminPlayer[] }) {
  const approve = useApproveRegistration(data.tournament.id);
  const toast = useToast();
  const [initial] = useState(() => {
    const free = teams.filter((x) => !data.participants.some((p) => p.team.slug === x.slug));
    const match = free.find((x) => sameTeam(x.name, registration.teamName));
    const similar = match ? undefined : free.find((x) => same(x.name, registration.teamName));
    return { teams: free, similar, team: match ? String(match.id) : newTeam, players: suggestions(registration, players) };
  });
  const [team, setTeam] = useState(initial.team);
  const [picked, setChosen] = useState(initial.players);
  const byID = useMemo(() => new Map(players.map((p) => [p.id, p])), [players]);
  // A refetch can drop a picked player.
  const chosen = useMemo(() => picked.map((id) => (id !== null && byID.has(id) ? id : null)), [picked, byID]);
  const options = useMemo(
    () =>
      players
        .filter((p) => !chosen.includes(p.id))
        .map((p) => ({ value: String(p.id), label: p.name, hint: p.roster?.team, keywords: [p.nickname ?? "", p.slug] })),
    [players, chosen],
  );
  const choose = (i: number, id: number | null) => setChosen((list) => list.map((x, j) => (j === i ? id : x)));
  const submit = () =>
    approve.mutate(
      { registration: registration.id, teamId: team === newTeam ? null : Number(team), players: chosen },
      {
        onSuccess: (a) => {
          toast({ title: t.approved(a.team.name), tone: "success" });
          if (a.link) onInvite(a);
          else onDone();
        },
      },
    );
  const dirty = team !== initial.team || chosen.some((id, i) => id !== initial.players[i]);
  return (
    <DialogContent
      title={t.approveTitle(registration.teamName)}
      description={t.approveHint}
      dirty={dirty}
      className="max-h-[calc(100dvh-2rem)] max-w-xl overflow-y-auto"
    >
      <form className="flex flex-col gap-4" onSubmit={onSubmit(submit)}>
        <div className="flex flex-col gap-1">
          <Select
            label={t.approveTeam}
            value={team}
            onValueChange={setTeam}
            className="w-full"
            options={[{ value: newTeam, label: t.approveNewTeam }, ...initial.teams.map((x) => ({ value: String(x.id), label: x.name }))]}
          />
          <p className="text-xs text-muted">{team === newTeam ? t.approveNewTeamHint : t.approveKnownTeamHint}</p>
          {team === newTeam && initial.similar && <p className="text-sm text-danger">{t.approveSimilarTeam(initial.similar.name)}</p>}
        </div>
        <section className="flex flex-col gap-2">
          <h3 className="font-semibold">{t.approvePlayers}</h3>
          <p className="text-xs text-muted">{t.approvePlayersHint}</p>
          <ol className="flex flex-col divide-y divide-border" aria-label={t.approvePlayers}>
            {registration.players.map((p, i) => {
              const known = chosen[i] === null ? undefined : byID.get(chosen[i]);
              return (
                <li key={i} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                  <span className="text-sm">
                    <span className="font-medium">{p.name}</span>
                    {p.nickname && <span className="text-muted"> ({p.nickname})</span>}
                  </span>
                  {known ? (
                    <span className="flex flex-wrap items-center gap-2 text-sm">
                      <span>
                        {t.approveIs(known.name)}
                        <span className="block text-xs text-muted">{known.roster?.team ?? t.approveNoTeam}</span>
                      </span>
                      <Button variant="secondary" size="sm" onClick={() => choose(i, null)} aria-label={t.approveUnmatchFor(p.name)}>
                        {t.approveUnmatch}
                      </Button>
                    </span>
                  ) : (
                    <span className="flex w-full flex-wrap items-end gap-2 sm:w-auto">
                      <Badge className="mb-2.5">{t.approveNewPlayer}</Badge>
                      <Combobox
                        label={t.approveSearch(p.name)}
                        placeholder={t.approveSearchPlaceholder}
                        empty={t.approveNoMatch}
                        options={options}
                        onSelect={(v) => choose(i, Number(v))}
                        className="min-w-0 flex-1 sm:w-64"
                      />
                    </span>
                  )}
                </li>
              );
            })}
          </ol>
        </section>
        <FormError>{approve.error?.message}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={approve.isPending} aria-busy={approve.isPending || undefined}>
            {t.approve}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}
