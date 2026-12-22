import { Check, Circle, DoorOpen, FileText } from "lucide-react";
import { useId, useState } from "react";
import { Link } from "react-router";
import {
  useActivateStream,
  useSetStreamerOnboarding,
  useStreamerMe,
  useStreamMatches,
  type OnboardingStep,
  type OnboardingStepName,
  type StreamerProfile,
  type StreamMatch,
} from "../../api/streamer";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { de } from "../../i18n/de";
import { cn } from "../../lib/cn";
import { Badge, Button, Query, Skeleton, useToast } from "../../ui";
import { MatchRow } from "../judge/parts";
import { Panel } from "../manager/scheduleParts";
import { useStreamerContext } from "./context";
import { EditStreamDialog, ReleaseDialog, StatsDialog, hasStarted } from "./streamParts";

const t = de.streamer;

// Overview is /streamer: what's left to set up, and the matches the streamer streams.
export default function Overview() {
  const { sel, search } = useStreamerContext();
  const me = useStreamerMe(sel);
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] xl:items-start">
      <Query query={me} loading={<Skeleton className="h-64" />}>
        {(profile) => <Checklist profile={profile} sel={sel} search={search} />}
      </Query>
      <MyStreams />
    </div>
  );
}

const fixPath: Partial<Record<OnboardingStepName, string>> = {
  profile: "/streamer/profil",
  photo: "/streamer/profil",
  twitch: "/streamer/profil",
  discord: "/streamer/profil",
};

function Checklist({ profile, sel, search }: { profile: StreamerProfile; sel: string; search: string }) {
  const set = useSetStreamerOnboarding(sel);
  const toast = useToast();
  // set.variables only reaches the render after the mutation's own update, so a controlled checkbox would snap back first.
  const [pending, setPending] = useState<{ step: OnboardingStepName; done: boolean }>();
  const isDone = (s: OnboardingStep) => (pending?.step === s.step ? pending.done : s.done);
  const steps = profile.onboarding;
  const done = steps.filter(isDone).length;
  return (
    <Panel title={t.onboarding.title} aside={<span className="text-sm text-muted tabular-nums">{t.onboarding.progress(done, steps.length)}</span>}>
      <div aria-hidden className="mb-4 h-2 overflow-hidden rounded-full bg-surface-2">
        <div className="h-full rounded-full bg-accent transition-[width] duration-200" style={{ width: `${steps.length ? (done / steps.length) * 100 : 0}%` }} />
      </div>
      {done === steps.length && <p className="mb-2 text-sm">{t.onboarding.allDone}</p>}
      <ul className="flex flex-col divide-y divide-border">
        {steps.map((s) => (
          <li key={s.step} className="flex items-start gap-3 py-3">
            {s.manual && s.step !== "call" ? (
              <ManualStep
                step={s}
                search={search}
                checked={isDone(s)}
                disabled={pending !== undefined}
                onChange={(checked) => {
                  setPending({ step: s.step, done: checked });
                  set.mutate(
                    { step: s.step, done: checked },
                    {
                      onError: (err) => toast({ title: t.onboarding.saveFailed, description: err.message, tone: "danger" }),
                      onSettled: () => setPending(undefined),
                    },
                  );
                }}
              />
            ) : (
              <ReadOnlyStep step={s} fix={fixPath[s.step] && `${fixPath[s.step]}${search}`} />
            )}
          </li>
        ))}
      </ul>
    </Panel>
  );
}

function StepText({ step, search, labelFor }: { step: OnboardingStep; search?: string; labelFor?: string }) {
  const label = t.onboarding.steps[step.step];
  return (
    <div className="min-w-0 flex-1">
      {labelFor ? (
        <label htmlFor={labelFor} className="font-medium">
          {label}
        </label>
      ) : (
        <p className="font-medium">{label}</p>
      )}
      <p className="text-xs text-muted">
        {t.onboarding.hints[step.step]}
        {step.step === "rules" && (
          <>
            {" "}
            <Link to="/regelwerk" className="underline underline-offset-2">
              {t.onboarding.toRules}
            </Link>
          </>
        )}
        {step.step === "obs" && (
          <>
            {" "}
            <Link to={`/streamer/overlay${search ?? ""}`} className="underline underline-offset-2">
              {t.onboarding.toOverlay}
            </Link>
          </>
        )}
      </p>
    </div>
  );
}

function ManualStep({ step, search, checked, disabled, onChange }: { step: OnboardingStep; search: string; checked: boolean; disabled: boolean; onChange: (checked: boolean) => void }) {
  const id = useId();
  return (
    <>
      <input id={id} type="checkbox" className="mt-1 size-5 shrink-0 accent-[var(--accent)]" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <StepText step={step} search={search} labelFor={id} />
    </>
  );
}

function ReadOnlyStep({ step, fix }: { step: OnboardingStep; fix?: string }) {
  const Icon = step.done ? Check : Circle;
  return (
    <>
      <Icon aria-hidden className={cn("mt-1 size-5 shrink-0", step.done ? "text-ink-emerald" : "text-muted")} />
      <StepText step={step} />
      <div className="flex shrink-0 flex-col items-end gap-1">
        <Badge tone={step.done ? "success" : "warning"}>{step.done ? t.onboarding.done : t.onboarding.open}</Badge>
        {!step.done && fix && (
          <Link to={fix} className="text-sm">
            {t.onboarding.fix[step.step as keyof typeof t.onboarding.fix]}
          </Link>
        )}
      </div>
    </>
  );
}

type Dialogs = { edit: StreamMatch; release: StreamMatch; stats: StreamMatch };

function MyStreams() {
  const { sel, search } = useStreamerContext();
  const query = useStreamMatches(sel);
  const dialog = useDialog<Dialogs>();
  return (
    <>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <Panel title={t.overview.mineTitle}>
            {data.mine.length === 0 ? (
              <div className="flex flex-col items-start gap-3">
                <p className="text-sm text-muted">{t.overview.none}</p>
                <Link to={`/streamer/matches${search}`} className="text-sm font-semibold">
                  {t.overview.toOpen}
                </Link>
              </div>
            ) : (
              <ul className="flex flex-col divide-y divide-border">
                {data.mine.map((m) => (
                  <li key={m.id} className="py-3 first:pt-0 last:pb-0">
                    <StreamRow match={m} onOpen={(kind) => dialog.open(kind, m)} />
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Query>
      <DialogSwitch
        dialog={dialog}
        views={{
          edit: (m) => <EditStreamDialog sel={sel} match={m} onDone={dialog.close} />,
          release: (m) => <ReleaseDialog sel={sel} match={m} onDone={dialog.close} />,
          stats: (m) => <StatsDialog sel={sel} match={m} onDone={dialog.close} />,
        }}
      />
    </>
  );
}

function StreamRow({ match: m, onOpen }: { match: StreamMatch; onOpen: (kind: keyof Dialogs) => void }) {
  const { sel, search } = useStreamerContext();
  const activate = useActivateStream(sel);
  const toast = useToast();
  const id = useId();
  const started = hasStarted(m);
  const wantsStats = started && m.format !== "dach2027";
  const badges = (
    <>
      {m.isLive && (m.inReview ? <Badge tone="warning">{de.status.review}</Badge> : <Badge tone="live">{t.overview.live}</Badge>)}
      {m.active && <Badge tone="accent">{t.overview.active}</Badge>}
      {m.channel && <Badge>{t.channels[m.channel]}</Badge>}
      {m.hasResult && <Badge tone="steel">{t.overview.played}</Badge>}
    </>
  );
  return (
    <MatchRow
      match={m}
      badge={badges}
      actions={
        <>
          <Button variant="secondary" size="sm" asChild>
            <Link to={`/match/${m.id}`}>
              <DoorOpen />
              {t.overview.toRoom}
            </Link>
          </Button>
          <Button variant="secondary" size="sm" asChild>
            <Link to={`/streamer/briefing/${m.id}${search}`}>
              <FileText />
              {t.overview.toBriefing}
            </Link>
          </Button>
        </>
      }
    >
      {m.coStreamer && <p className="text-xs break-words text-muted">{t.overview.coStreamer(m.coStreamer)}</p>}
      <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2">
        {!m.hasResult && (
          <label htmlFor={id} className="flex items-center gap-2 text-sm">
            <input
              id={id}
              type="checkbox"
              className="size-5 shrink-0 accent-[var(--accent)]"
              checked={activate.isPending && activate.variables ? activate.variables.active : m.active}
              disabled={activate.isPending}
              onChange={(e) =>
                activate.mutate(
                  { id: m.id, active: e.target.checked },
                  {
                    onSuccess: (_, v) => toast({ title: v.active ? t.overview.activated : t.overview.deactivated, tone: "success" }),
                    onError: (err) => toast({ title: err.message, tone: "danger" }),
                  },
                )
              }
            />
            {t.overview.activeLabel}
          </label>
        )}
        <Button variant="ghost" size="sm" onClick={() => onOpen("edit")}>
          {t.overview.edit}
        </Button>
        {wantsStats && (
          <span className="flex items-center gap-2">
            <Button variant={m.stats ? "ghost" : "primary"} size="sm" onClick={() => onOpen("stats")}>
              {m.stats ? t.overview.statsEdit : t.overview.stats}
            </Button>
            {!m.stats && <Badge tone="warning">{t.overview.statsRequired}</Badge>}
          </span>
        )}
        {m.canRelease && (
          <Button variant="ghost" size="sm" onClick={() => onOpen("release")}>
            {t.overview.release}
          </Button>
        )}
      </div>
      {wantsStats && !m.stats && <p className="mt-1 text-xs text-muted">{t.overview.statsMissing}</p>}
      {!m.canRelease && !started && !m.hasResult && <p className="mt-1 text-xs text-muted">{t.overview.locked}</p>}
    </MatchRow>
  );
}
