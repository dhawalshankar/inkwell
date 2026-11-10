import { ArrowDown, ArrowUp, Plus } from "lucide-react";
import { useState } from "react";
import { fieldError, formError } from "../../api/client";
import {
  useAdminSponsors,
  useCreateSponsor,
  useDeleteSponsor,
  useDeleteSponsorLogo,
  useOrderSponsors,
  useUpdateSponsor,
  useUploadSponsorLogo,
  type AdminSponsor,
  type SponsorInput,
  type SponsorTier,
} from "../../api/sponsors";
import { AdminTable, DangerItem, RowMenu } from "../../features/admin/AdminTable";
import { ConfirmDialog } from "../../features/admin/ConfirmDialog";
import { ImageField, useImagePick } from "../../features/admin/ImageField";
import { MarkdownEditor } from "../../features/admin/MarkdownEditor";
import { DialogSwitch, useDialog } from "../../features/admin/useDialog";
import { onSubmit } from "../../features/AuthCard";
import { de } from "../../i18n/de";
import { slugify } from "../../lib/slug";
import {
  Badge,
  Button,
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
} from "../../ui";
import { SponsorLogo } from "../sponsors/Sponsors";

const t = de.admin.sponsorsAdmin;
const common = de.admin;
const tierNames = de.sponsors.tiers;

const MAX_DESCRIPTION = 10_000;

type Dialogs = { create: void; edit: AdminSponsor; logo: AdminSponsor; delete: AdminSponsor };

// Sponsors is /admin/sponsoren: the list on /sponsoren, its order within each tier and the logos.
export default function Sponsors() {
  const query = useAdminSponsors();
  const dialog = useDialog<Dialogs>();
  const order = useOrderSponsors();
  const toast = useToast();
  const move = (list: AdminSponsor[], i: number, by: -1 | 1) => {
    const ids = list.map((s) => s.id);
    [ids[i], ids[i + by]] = [ids[i + by], ids[i]];
    order.mutate(ids, { onError: (err) => toast({ title: err.message, tone: "danger" }) });
  };
  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-prose text-sm text-muted">{t.intro}</p>
      <Query query={query} loading={<Skeleton className="h-64" />}>
        {(data) => (
          <>
            <div className="flex justify-end">
              <Button onClick={() => dialog.open("create")}>
                <Plus />
                {t.add}
              </Button>
            </div>
            {data.sponsors.length === 0 ? (
              <EmptyState title={t.empty} />
            ) : (
              <AdminTable
                head={
                  <>
                    <TH align="left">{t.sponsorCol}</TH>
                    <TH align="left" className="max-sm:hidden">
                      {t.tierCol}
                    </TH>
                    <TH>
                      <span className="sr-only">{common.actionsCol}</span>
                    </TH>
                  </>
                }
              >
                <tbody>
                  {data.sponsors.map((s, i) => (
                    <TR key={s.id}>
                      <TD align="left" wrap>
                        <div className="flex items-center gap-3">
                          <SponsorLogo sponsor={s} className="h-10 w-16 shrink-0 text-base" />
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2 font-medium">
                              {s.name}
                              {!s.active && <Badge tone="warning">{t.hidden}</Badge>}
                            </div>
                            <div className="text-xs text-muted">
                              /sponsoren/{s.slug}
                              <span className="sm:hidden"> · {tierNames[s.tier]}</span>
                            </div>
                          </div>
                        </div>
                      </TD>
                      <TD align="left" className="text-sm max-sm:hidden">
                        {tierNames[s.tier]}
                      </TD>
                      <TD>
                        <div className="flex justify-end gap-1">
                          <Button variant="ghost" size="icon" aria-label={t.up(s.name)} disabled={i === 0 || order.isPending} onClick={() => move(data.sponsors, i, -1)}>
                            <ArrowUp />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={t.down(s.name)}
                            disabled={i === data.sponsors.length - 1 || order.isPending}
                            onClick={() => move(data.sponsors, i, 1)}
                          >
                            <ArrowDown />
                          </Button>
                        </div>
                      </TD>
                      <TD>
                        <RowMenu label={common.actionsFor(s.name)}>
                          <DropdownMenuItem onSelect={() => dialog.open("edit", s)}>{common.edit}</DropdownMenuItem>
                          <DropdownMenuItem onSelect={() => dialog.open("logo", s)}>{t.logo}</DropdownMenuItem>
                          {s.active && (
                            <DropdownMenuItem asChild>
                              <a href={`/sponsoren/${s.slug}`} target="_blank" rel="noreferrer">
                                {de.admin.pages.view}
                              </a>
                            </DropdownMenuItem>
                          )}
                          <DropdownMenuSeparator />
                          <DangerItem onSelect={() => dialog.open("delete", s)}>{common.delete}</DangerItem>
                        </RowMenu>
                      </TD>
                    </TR>
                  ))}
                </tbody>
              </AdminTable>
            )}
            <DialogSwitch
              dialog={dialog}
              views={{
                create: () => <SponsorDialog tiers={data.tiers} onDone={dialog.close} />,
                edit: (s) => <SponsorDialog tiers={data.tiers} sponsor={s} onDone={dialog.close} />,
                logo: (s) => <LogoDialog sponsor={data.sponsors.find((x) => x.id === s.id) ?? s} onDone={dialog.close} />,
                delete: (s) => <DeleteDialog sponsor={s} onDone={dialog.close} />,
              }}
            />
          </>
        )}
      </Query>
    </div>
  );
}

const toForm = (s?: AdminSponsor): SponsorInput => ({
  slug: s?.slug ?? "",
  name: s?.name ?? "",
  tier: s?.tier ?? "partner",
  tagline: s?.tagline ?? "",
  description: s?.description ?? "",
  url: s?.url ?? "",
  active: s?.active ?? true,
});

const sponsorFields = ["slug", "name", "tier", "tagline", "url"];

function SponsorDialog({ tiers, sponsor, onDone }: { tiers: SponsorTier[]; sponsor?: AdminSponsor; onDone: () => void }) {
  const create = useCreateSponsor();
  const update = useUpdateSponsor();
  const toast = useToast();
  const [initial] = useState(() => toForm(sponsor));
  const [form, setForm] = useState(initial);
  const [slugTouched, setSlugTouched] = useState(Boolean(sponsor));
  const err = sponsor ? update.error : create.error;
  const pending = create.isPending || update.isPending;
  const dirty = JSON.stringify(form) !== JSON.stringify(initial);
  const set = (key: "tagline" | "url") => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [key]: e.target.value }));

  const save = () => {
    const done = (title: string) => () => {
      toast({ title, tone: "success" });
      onDone();
    };
    if (sponsor) update.mutate({ id: sponsor.id, ...form }, { onSuccess: done(t.saved) });
    else create.mutate(form, { onSuccess: done(t.created) });
  };

  return (
    <DialogContent title={sponsor ? t.editTitle : t.createTitle} dirty={dirty} className="max-h-[calc(100dvh-2rem)] max-w-3xl overflow-y-auto">
      <form className="flex flex-col gap-4" onSubmit={onSubmit(save)}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label={t.nameLabel}
            required
            maxLength={80}
            value={form.name}
            error={fieldError(err, "name")}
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
            hint={t.slugHint}
            value={form.slug}
            error={fieldError(err, "slug")}
            onChange={(e) => {
              setSlugTouched(true);
              setForm((f) => ({ ...f, slug: e.target.value }));
            }}
          />
        </div>
        <Select
          label={t.tierLabel}
          value={form.tier}
          onValueChange={(v) => setForm((f) => ({ ...f, tier: v as SponsorTier }))}
          options={tiers.map((tier) => ({ value: tier, label: tierNames[tier] }))}
        />
        <Field label={t.taglineLabel} maxLength={160} value={form.tagline} error={fieldError(err, "tagline")} onChange={set("tagline")} />
        <Field label={t.urlLabel} type="url" inputMode="url" placeholder="https://" value={form.url} error={fieldError(err, "url")} onChange={set("url")} />
        <MarkdownEditor label={t.descriptionLabel} value={form.description} onChange={(description) => setForm((f) => ({ ...f, description }))} max={MAX_DESCRIPTION} error={err} />
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--accent)]" checked={form.active} onChange={(e) => setForm((f) => ({ ...f, active: e.target.checked }))} />
          {t.activeLabel}
        </label>
        <FormError>{formError(err, sponsorFields)}</FormError>
        <div className="flex justify-end gap-2">
          <DialogCancel>{common.cancel}</DialogCancel>
          <Button type="submit" disabled={pending}>
            {sponsor ? common.save : common.create}
          </Button>
        </div>
      </form>
    </DialogContent>
  );
}

function LogoDialog({ sponsor, onDone }: { sponsor: AdminSponsor; onDone: () => void }) {
  const upload = useUploadSponsorLogo();
  const remove = useDeleteSponsorLogo();
  const toast = useToast();
  const pick = useImagePick();
  const [inputKey, setInputKey] = useState(0);
  const error = pick.error ?? upload.error?.message ?? remove.error?.message;
  const save = () => {
    if (!pick.file) return;
    upload.mutate(
      { id: sponsor.id, file: pick.file },
      {
        onSuccess: () => {
          toast({ title: t.logoSaved, tone: "success" });
          pick.clear();
          setInputKey((k) => k + 1);
        },
      },
    );
  };
  return (
    <DialogContent title={t.logoTitle(sponsor.name)}>
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-4">
          {pick.preview ? (
            <span className="flex h-24 w-40 items-center justify-center overflow-hidden rounded-xl bg-white p-2">
              <img src={pick.preview} alt="" className="max-h-full max-w-full object-contain" />
            </span>
          ) : (
            <SponsorLogo sponsor={sponsor} className="h-24 w-40" />
          )}
        </div>
        <ImageField key={inputKey} label={t.logo} error={pick.error} onPick={pick.pick} />
        <FormError>{pick.error ? undefined : error}</FormError>
        <div className="flex flex-wrap justify-end gap-2">
          {sponsor.logoUrl && (
            <Button
              variant="secondary"
              disabled={remove.isPending}
              onClick={() => remove.mutate(sponsor.id, { onSuccess: () => toast({ title: t.logoRemoved, tone: "success" }) })}
            >
              {t.logoRemove}
            </Button>
          )}
          <Button variant="secondary" onClick={onDone}>
            {common.done}
          </Button>
          <Button disabled={!pick.file || upload.isPending} onClick={save}>
            {t.logoUpload}
          </Button>
        </div>
      </div>
    </DialogContent>
  );
}

function DeleteDialog({ sponsor, onDone }: { sponsor: AdminSponsor; onDone: () => void }) {
  const remove = useDeleteSponsor();
  const toast = useToast();
  return (
    <ConfirmDialog
      title={t.deleteConfirm(sponsor.name)}
      description={t.deleteHint}
      action={common.delete}
      pending={remove.isPending}
      error={remove.error?.message}
      onConfirm={() =>
        remove.mutate(sponsor.id, {
          onSuccess: () => {
            toast({ title: t.deleted, tone: "success" });
            onDone();
          },
        })
      }
    />
  );
}
