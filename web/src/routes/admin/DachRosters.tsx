import { useMemo, useState } from "react";
import {
  useAdminDachAttest,
  useAdminDachCandidates,
  useAdminDachRosters,
  useAdminDachRuling,
  useAdminDachTransfer,
  useAdminDachWithdrawAttestation,
  type AdminDachCandidate,
  type AdminDachRosters,
  type AdminDachTeam,
} from "../../api/adminDachRosters";
import { fieldError, formError } from "../../api/client";
import { SeasonPicker, useSeasonParam } from "../../features/admin/SeasonPicker";
import { onSubmit } from "../../features/AuthCard";
import { TextArea } from "../../features/TextArea";
import { de } from "../../i18n/de";
import { formatDateTime } from "../../lib/format";
import { Badge, Button, Card, CardBody, CardHeader, CardTitle, Combobox, EmptyState, FormError, Query, Select, Skeleton, Table, TD, TH, TR, useToast } from "../../ui";

const t = de.admin.dachRosters;
const at = (v: string) => formatDateTime(v) ?? v;
const minCandidateQuery = 2;

export default function DachRosters() {
  const query = useAdminDachRosters(useSeasonParam());
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (data.season === null ? <EmptyState title={t.noSeason} /> : <Page data={data} season={data.season} />)}
      </Query>
    </div>
  );
}

function Page({ data, season }: { data: AdminDachRosters; season: number }) {
  return (
    <>
      <SeasonPicker seasons={data.seasons} value={season} />
      <ProvisionalCard data={data} />
      <ReviewCard data={data} />
      <TransferCard data={data} season={season} />
      <PendingCard data={data} season={season} />
      <AttestationCard data={data} season={season} />
      <HistoryCard data={data} />
      <TeamsCard data={data} />
    </>
  );
}

function ProvisionalCard({ data }: { data: AdminDachRosters }) {
  return (
    <Card>
      <CardHeader className="flex-wrap">
        <CardTitle>{t.provisionalTitle}</CardTitle>
        <Badge tone="warning">{t.pendingBadge}</Badge>
      </CardHeader>
      <CardBody className="flex flex-col gap-2 text-sm">
        <p className="text-muted">{t.provisionalIntro}</p>
        <ul className="flex list-disc flex-col gap-1 pl-5">
          {data.provisional.map((p) => (
            <li key={p}>{t.provisional[p]}</li>
          ))}
        </ul>
      </CardBody>
    </Card>
  );
}

function TeamState({ team, data }: { team: AdminDachTeam; data: AdminDachRosters }) {
  const tooFew = team.eligible < data.minEligible;
  return (
    <div className="flex flex-wrap gap-1">
      {team.review && <Badge tone="warning">{t.reviewBadge}</Badge>}
      {team.issues
        .filter((i) => i !== "below_minimum_review")
        .map((i) => (
          <Badge key={i} tone="danger">
            {t.issues[i]}
          </Badge>
        ))}
      {tooFew && <Badge tone="danger">{t.tooFewEligible(data.minEligible)}</Badge>}
      {!team.review && !tooFew && team.issues.length === 0 && <Badge tone="success">{t.ready}</Badge>}
    </div>
  );
}

function ReviewCard({ data }: { data: AdminDachRosters }) {
  const review = data.teams.filter((tm) => tm.review);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.reviewTitle}</CardTitle>
        {review.length > 0 && <Badge tone="warning">{review.length}</Badge>}
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        <p className="text-sm text-muted">{t.reviewIntro(data.min)}</p>
        {review.length === 0 ? (
          <p className="text-sm">{t.reviewNone}</p>
        ) : (
          <ul className="flex flex-col gap-2 text-sm" aria-label={t.reviewTitle}>
            {review.map((tm) => (
              <li key={tm.slug} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <span className="font-medium">{tm.name}</span>
                <span>{t.size(tm.active, data.max)}</span>
                <span className="text-muted">{t.eligible(tm.eligible, data.nextSlot, data.lastMatchday)}</span>
                {tm.lastDeparture && <span className="text-muted">{t.lastDeparture(at(tm.lastDeparture))}</span>}
                <TeamState team={tm} data={data} />
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function TransferCard({ data, season }: { data: AdminDachRosters; season: number }) {
  const [text, setText] = useState("");
  const [chosen, setChosen] = useState<AdminDachCandidate | null>(null);
  const [to, setTo] = useState("");
  const [departing, setDeparting] = useState("");
  const [attest, setAttest] = useState(false);
  const candidates = useAdminDachCandidates(season, text, minCandidateQuery);
  const transfer = useAdminDachTransfer();
  const toast = useToast();
  const short = text.trim().length < minCandidateQuery;
  const options = useMemo(
    () =>
      short
        ? []
        : (candidates.data ?? []).map((c) => ({
            value: String(c.id),
            label: c.name,
            hint: t.candidateHint(c.team.name, c.active),
            keywords: [c.nickname ?? "", c.slug],
          })),
    [candidates.data, short],
  );
  const targets = chosen ? data.teams.filter((tm) => tm.division !== 0 && chosen.division !== 0 && tm.division !== chosen.division) : [];
  const target = data.teams.find((tm) => tm.slug === to);
  const source = chosen ? data.teams.find((tm) => tm.slug === chosen.team.slug) : undefined;
  const full = !!target && target.active >= data.max;
  const needsAttestation = !!chosen && !chosen.attested;
  const ready = !!chosen && !!target && (!full || departing !== "") && (!needsAttestation || attest);
  const reset = () => {
    setChosen(null);
    setTo("");
    setDeparting("");
    setAttest(false);
  };
  const save = () => {
    if (!chosen || !target) return;
    transfer.mutate(
      { season, player: chosen.id, team: target.slug, departing: full && departing ? Number(departing) : null, attestMinAge: needsAttestation && attest },
      {
        onSuccess: () => {
          toast({ title: t.transferred(chosen.name, target.name), tone: "success" });
          reset();
        },
      },
    );
  };
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.transferTitle}</CardTitle>
      </CardHeader>
      <CardBody>
        <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
          <p className="max-w-prose text-sm text-muted">{t.transferIntro}</p>
          <Combobox
            label={t.searchLabel}
            placeholder={t.searchPlaceholder}
            empty={short ? t.searchTooShort : t.searchNoMatch}
            options={options}
            onTextChange={setText}
            onSelect={(v) => {
              reset();
              setChosen(candidates.data?.find((c) => String(c.id) === v) ?? null);
            }}
          />
          {fieldError(transfer.error, "player") && <p className="text-xs text-danger">{fieldError(transfer.error, "player")}</p>}
          {chosen && (
            <>
              <div className="text-sm">
                <p className="font-medium">{t.chosen(chosen.name)}</p>
                <p className="text-muted">{t.from(chosen.team.name, chosen.division, chosen.active)}</p>
              </div>
              {targets.length === 0 ? (
                <p className="text-sm">{t.noTarget}</p>
              ) : (
                <Select
                  label={t.toLabel}
                  value={to}
                  onValueChange={(v) => {
                    setTo(v);
                    setDeparting("");
                  }}
                  placeholder={t.toPlaceholder}
                  options={targets.map((tm) => ({ value: tm.slug, label: t.toOption(tm.name, tm.division, tm.additionsLeft) }))}
                />
              )}
              {fieldError(transfer.error, "team") && <p className="text-xs text-danger">{fieldError(transfer.error, "team")}</p>}
              {full && target && (
                <div className="flex flex-col gap-1">
                  <Select
                    label={t.departingLabel}
                    value={departing}
                    onValueChange={setDeparting}
                    placeholder={t.departingPlaceholder}
                    options={target.players.map((p) => ({ value: String(p.id), label: p.name }))}
                  />
                  <p className="text-xs text-muted">{t.departingHint(data.max)}</p>
                </div>
              )}
              {chosen.active && source && source.active - 1 < data.min && <p className="text-sm text-ink-amber">{t.dropsBelow(source.name, data.min)}</p>}
              {needsAttestation && (
                <label className="flex items-start gap-2 text-sm">
                  <input type="checkbox" className="mt-0.5 size-4 accent-[var(--accent)]" checked={attest} onChange={(e) => setAttest(e.target.checked)} />
                  <span>{t.attest(chosen.name)}</span>
                </label>
              )}
            </>
          )}
          <FormError>{formError(transfer.error, ["player", "team"])}</FormError>
          <div className="flex justify-end">
            <Button type="submit" disabled={!ready || transfer.isPending} aria-busy={transfer.isPending || undefined}>
              {t.submitTransfer}
            </Button>
          </div>
        </form>
      </CardBody>
    </Card>
  );
}

function PendingCard({ data, season }: { data: AdminDachRosters; season: number }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.pendingTitle}</CardTitle>
        {data.pending.length > 0 && <Badge tone="warning">{data.pending.length}</Badge>}
      </CardHeader>
      <CardBody className="flex flex-col gap-3">
        <p className="max-w-prose text-sm text-muted">{t.pendingIntro}</p>
        {data.pending.length === 0 ? (
          <p className="text-sm">{t.pendingNone}</p>
        ) : (
          data.pending.map((p) => <RulingForm key={p.member.membershipId} data={data} season={season} pending={p} />)
        )}
      </CardBody>
    </Card>
  );
}

function RulingForm({ data, season, pending }: { data: AdminDachRosters; season: number; pending: AdminDachRosters["pending"][number] }) {
  const [slot, setSlot] = useState("");
  const [ruling, setRuling] = useState("");
  const rule = useAdminDachRuling();
  const toast = useToast();
  const slots = Array.from({ length: data.lastMatchday + 1 }, (_, i) => i + 1).filter((n) => n >= data.nextSlot);
  const save = () =>
    rule.mutate(
      { season, membership: pending.member.membershipId, slot: Number(slot), ruling: ruling.trim() },
      { onSuccess: () => toast({ title: t.ruled(pending.member.name), tone: "success" }) },
    );
  return (
    <form className="flex flex-col gap-3 rounded-xl border border-border p-3" onSubmit={onSubmit(save)}>
      <p className="text-sm font-medium">{t.pendingRow(pending.member.name, pending.team.name, t.kinds[pending.member.kind], at(pending.member.joinedAt))}</p>
      <Select
        label={t.slotLabel}
        value={slot}
        onValueChange={setSlot}
        placeholder={t.slotPlaceholder}
        options={slots.map((n) => ({ value: String(n), label: t.slot(n, data.lastMatchday) }))}
      />
      {fieldError(rule.error, "slot") && <p className="text-xs text-danger">{fieldError(rule.error, "slot")}</p>}
      <TextArea label={t.rulingLabel} hint={t.rulingHint} maxLength={500} value={ruling} error={fieldError(rule.error, "ruling")} onChange={(e) => setRuling(e.target.value)} />
      <FormError>{formError(rule.error, ["slot", "ruling"])}</FormError>
      <div className="flex justify-end">
        <Button type="submit" size="sm" disabled={!slot || !ruling.trim() || rule.isPending} aria-busy={rule.isPending || undefined}>
          {t.submitRuling}
        </Button>
      </div>
    </form>
  );
}

type Attested = { id: number; name: string; team: string; attested: boolean };

function AttestationCard({ data, season }: { data: AdminDachRosters; season: number }) {
  const [text, setText] = useState("");
  const [chosen, setChosen] = useState<Attested | null>(null);
  const candidates = useAdminDachCandidates(season, text, minCandidateQuery);
  const short = text.trim().length < minCandidateQuery;
  const options = useMemo(
    () =>
      short
        ? []
        : (candidates.data ?? []).map((c) => ({ value: String(c.id), label: c.name, hint: t.candidateHint(c.team.name, c.active), keywords: [c.nickname ?? "", c.slug] })),
    [candidates.data, short],
  );
  const missing = data.teams.flatMap((tm) => tm.players.filter((p) => !p.attested).map((p) => ({ ...p, team: tm.name })));
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.attestationTitle}</CardTitle>
        {missing.length > 0 && <Badge tone="warning">{missing.length}</Badge>}
      </CardHeader>
      <CardBody className="flex flex-col gap-4">
        <p className="max-w-prose text-sm text-muted">{t.attestationIntro}</p>
        {missing.length > 0 && (
          <ul className="flex flex-col gap-2 text-sm" aria-label={t.attestationMissing}>
            {missing.map((p) => (
              <li key={`${p.team}-${p.id}`} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <span className="font-medium">{p.name}</span>
                <span className="text-muted">{p.team}</span>
                <Badge tone="warning">{t.attestationMissing}</Badge>
                <Button variant="secondary" size="sm" onClick={() => setChosen(p)} aria-label={t.attestationRenewFor(p.name)}>
                  {t.attestationRenew}
                </Button>
              </li>
            ))}
          </ul>
        )}
        <Combobox
          label={t.attestationSearch}
          placeholder={t.searchPlaceholder}
          empty={short ? t.searchTooShort : t.searchNoMatch}
          options={options}
          onTextChange={setText}
          onSelect={(v) => {
            const c = candidates.data?.find((x) => String(x.id) === v);
            setChosen(c ? { id: c.id, name: c.name, team: c.team.name, attested: c.attested } : null);
          }}
        />
        {chosen && <AttestationForm key={`${chosen.id}-${chosen.attested}`} season={season} person={chosen} onDone={() => setChosen(null)} />}
      </CardBody>
    </Card>
  );
}

function AttestationForm({ season, person, onDone }: { season: number; person: Attested; onDone: () => void }) {
  const [reason, setReason] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const attest = useAdminDachAttest();
  const withdraw = useAdminDachWithdrawAttestation();
  const toast = useToast();
  const change = person.attested ? withdraw : attest;
  const done = (title: string) => ({
    onSuccess: () => {
      toast({ title, tone: "success" });
      onDone();
    },
  });
  const save = () =>
    person.attested
      ? withdraw.mutate({ season, player: person.id, reason: reason.trim() }, done(t.attestationWithdrawn(person.name)))
      : attest.mutate({ season, player: person.id }, done(t.attestationGiven(person.name)));
  return (
    <form className="flex flex-col gap-3 rounded-xl border border-border p-3" onSubmit={onSubmit(save)}>
      <p className="text-sm font-medium">{t.attestationState(person.name, person.team, person.attested)}</p>
      {person.attested ? (
        <TextArea
          label={t.attestationReason}
          hint={t.attestationReasonHint}
          maxLength={500}
          value={reason}
          error={fieldError(change.error, "reason")}
          onChange={(e) => setReason(e.target.value)}
        />
      ) : (
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" className="mt-0.5 size-4 accent-[var(--accent)]" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
          <span>{t.attest(person.name)}</span>
        </label>
      )}
      <FormError>{formError(change.error, ["reason"])}</FormError>
      <div className="flex justify-end">
        <Button
          type="submit"
          size="sm"
          variant={person.attested ? "danger" : "primary"}
          disabled={(person.attested ? !reason.trim() : !confirmed) || change.isPending}
          aria-busy={change.isPending || undefined}
        >
          {person.attested ? t.attestationWithdraw : t.attestationGive}
        </Button>
      </div>
    </form>
  );
}

function HistoryCard({ data }: { data: AdminDachRosters }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.historyTitle}</CardTitle>
      </CardHeader>
      <CardBody>
        {data.transfers.length === 0 ? (
          <p className="text-sm">{t.historyNone}</p>
        ) : (
          <ul className="flex flex-col gap-2 text-sm" aria-label={t.historyTitle}>
            {data.transfers.map((tr) => (
              <li key={tr.membershipId} className="flex flex-col">
                <span className="font-medium">{t.history(tr.player.name, tr.from?.name ?? null, tr.to.name)}</span>
                <span className="text-muted">
                  {[t.historyMeta(at(tr.joinedAt), tr.by), t.effective(tr.effective, data.lastMatchday), tr.ruling && t.ruling(tr.ruling), tr.leftAt && t.leftAgain(at(tr.leftAt))]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </li>
            ))}
          </ul>
        )}
      </CardBody>
    </Card>
  );
}

function TeamsCard({ data }: { data: AdminDachRosters }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t.teamsTitle}</CardTitle>
      </CardHeader>
      <CardBody>
        <Table aria-label={t.teamsTitle}>
          <thead>
            <TR>
              <TH>{t.teamCol}</TH>
              <TH>{t.divisionCol}</TH>
              <TH align="right">{t.sizeCol}</TH>
              <TH>{t.eligibleCol}</TH>
              <TH align="right">{t.additionsCol}</TH>
              <TH>{t.stateCol}</TH>
            </TR>
          </thead>
          <tbody>
            {data.teams.map((tm) => (
              <TR key={tm.slug}>
                <TD>{tm.name}</TD>
                <TD>{t.division(tm.division)}</TD>
                <TD align="right">{t.size(tm.active, data.max)}</TD>
                <TD>{t.eligible(tm.eligible, data.nextSlot, data.lastMatchday)}</TD>
                <TD align="right">{t.additions(tm.additionsUsed, data.maxAdditions)}</TD>
                <TD wrap>
                  <TeamState team={tm} data={data} />
                </TD>
              </TR>
            ))}
          </tbody>
        </Table>
      </CardBody>
    </Card>
  );
}
