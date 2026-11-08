import { Plus, X } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
import { fieldError, formError } from "../api/client";
import { registrationOpen, useRegisterTeam, useTournamentCurrent, type RegistrationPlayer } from "../api/quali";
import { onSubmit } from "../features/AuthCard";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, Card, CardBody, EmptyState, Field, FormError, Query, Skeleton } from "../ui";

const t = de.quali.register;

export const minPlayers = 5;
export const maxPlayers = 8;

const blank = (): RegistrationPlayer => ({ name: "", nickname: "" });

// QualiAnmelden is /qualifikation/anmelden: a team applies for the qualifier.
// Photos and decks come later, in the team area, once an admin approved it.
export default function QualiAnmelden() {
  useTitle(t.title);
  const query = useTournamentCurrent();
  return (
    <div className="mx-auto max-w-3xl">
      <header className="mb-6">
        <h1 className="text-4xl sm:text-5xl">{t.title}</h1>
        <p className="mt-2 max-w-prose text-muted">{t.intro}</p>
      </header>
      <Query query={query} loading={<Skeleton className="h-96" />}>
        {(data) =>
          data.tournament && data.tournament.status === "setup" && registrationOpen(data.tournament) ? (
            <RegisterForm />
          ) : (
            <EmptyState title={t.closed}>
              <Button asChild variant="secondary">
                <Link to="/qualifikation">{t.back}</Link>
              </Button>
            </EmptyState>
          )
        }
      </Query>
    </div>
  );
}

function RegisterForm() {
  const send = useRegisterTeam();
  const [teamName, setTeamName] = useState("");
  const [managerName, setManagerName] = useState("");
  const [email, setEmail] = useState("");
  const [discord, setDiscord] = useState("");
  const [players, setPlayers] = useState<RegistrationPlayer[]>(() => Array.from({ length: minPlayers }, blank));
  const [website, setWebsite] = useState("");
  const err = send.error;
  const playerFields = players.flatMap((_, i) => [`players.${i}.name`, `players.${i}.nickname`]);
  const fields = ["teamName", "managerName", "email", "discordUsername", "players", ...playerFields];

  const setPlayer = (i: number, key: keyof RegistrationPlayer, value: string) => setPlayers((ps) => ps.map((p, j) => (j === i ? { ...p, [key]: value } : p)));

  if (send.isSuccess) {
    return (
      <Card role="status">
        <CardBody className="flex flex-col items-start gap-3">
          <h2 className="text-xl">{t.sentTitle}</h2>
          <p>{t.sentBody}</p>
          <Button asChild variant="secondary">
            <Link to="/qualifikation">{t.back}</Link>
          </Button>
        </CardBody>
      </Card>
    );
  }

  const submit = () =>
    send.mutate({
      teamName,
      managerName,
      email,
      discordUsername: discord,
      website,
      players: players.map((p) => ({ name: p.name, nickname: p.nickname?.trim() ? p.nickname : null })),
    });

  return (
    <Card>
      <CardBody>
        <form className="relative flex flex-col gap-6" noValidate onSubmit={onSubmit(submit)}>
          <Field label={t.teamName} autoComplete="organization" required maxLength={60} value={teamName} error={fieldError(err, "teamName")} onChange={(e) => setTeamName(e.target.value)} />
          <fieldset className="flex flex-col gap-4">
            <legend className="mb-2 text-lg font-semibold">{t.contactTitle}</legend>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field
                label={t.managerName}
                hint={t.managerHint}
                autoComplete="name"
                required
                maxLength={80}
                value={managerName}
                error={fieldError(err, "managerName")}
                onChange={(e) => setManagerName(e.target.value)}
              />
              <Field
                label={t.email}
                hint={t.emailHint}
                type="email"
                autoComplete="email"
                required
                maxLength={254}
                value={email}
                error={fieldError(err, "email")}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>
            <Field label={t.discord} hint={t.discordHint} autoComplete="off" maxLength={40} value={discord} error={fieldError(err, "discordUsername")} onChange={(e) => setDiscord(e.target.value)} />
          </fieldset>
          <fieldset className="flex flex-col gap-3">
            <legend className="mb-1 text-lg font-semibold">{t.rosterTitle}</legend>
            <p className="text-sm text-muted">{t.rosterHint(minPlayers, maxPlayers)}</p>
            <ol className="flex flex-col gap-3">
              {players.map((p, i) => (
                <li key={i} className="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]">
                  <Field
                    label={t.playerName(i + 1)}
                    required
                    maxLength={60}
                    autoComplete="off"
                    value={p.name}
                    error={fieldError(err, `players.${i}.name`)}
                    onChange={(e) => setPlayer(i, "name", e.target.value)}
                  />
                  <Field
                    label={t.nickname(i + 1)}
                    maxLength={40}
                    autoComplete="off"
                    className="max-sm:order-last max-sm:col-span-2"
                    value={p.nickname ?? ""}
                    error={fieldError(err, `players.${i}.nickname`)}
                    onChange={(e) => setPlayer(i, "nickname", e.target.value)}
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={t.removePlayer(i + 1)}
                    disabled={players.length <= minPlayers}
                    onClick={() => setPlayers((ps) => ps.filter((_, j) => j !== i))}
                  >
                    <X />
                  </Button>
                </li>
              ))}
            </ol>
            {players.length < maxPlayers && (
              <div>
                <Button variant="secondary" onClick={() => setPlayers((ps) => [...ps, blank()])}>
                  <Plus />
                  {t.addPlayer}
                </Button>
              </div>
            )}
            {fieldError(err, "players") && (
              <p role="alert" className="text-sm text-danger">
                {fieldError(err, "players")}
              </p>
            )}
          </fieldset>
          <div aria-hidden className="absolute -left-[9999px] size-px overflow-hidden">
            <label>
              {t.honeypot}
              <input type="text" name="website" tabIndex={-1} autoComplete="off" value={website} onChange={(e) => setWebsite(e.target.value)} />
            </label>
          </div>
          <p className="text-sm text-muted">
            {t.privacy} <Link to="/datenschutz" className="underline">{t.privacyLink}</Link>.
          </p>
          <FormError>{formError(err, fields)}</FormError>
          <div>
            <Button type="submit" disabled={send.isPending} aria-busy={send.isPending || undefined}>
              {send.isPending ? t.sending : t.submit}
            </Button>
          </div>
        </form>
      </CardBody>
    </Card>
  );
}
