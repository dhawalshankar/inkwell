import { useState } from "react";
import { de } from "../i18n/de";
import { Button, FormError, useToast } from "../ui";

const t = de.photoConsent;

export function PhotoConsent({
  name,
  consent,
  pending,
  error,
  onChange,
}: {
  name: string;
  consent: boolean;
  pending: boolean;
  error?: string;
  onChange: (consent: boolean, onSuccess: () => void) => void;
}) {
  const toast = useToast();
  const [adult, setAdult] = useState(false);
  const [agreed, setAgreed] = useState(false);
  const done = (title: string) => () => {
    setAdult(false);
    setAgreed(false);
    toast({ title, tone: "success" });
  };
  return (
    <section className="flex flex-col gap-3 border-t border-border pt-4" aria-label={t.title}>
      <h3 className="text-sm font-medium">{t.title}</h3>
      <p className="text-sm text-muted">{t.intro}</p>
      {consent ? (
        <>
          <p className="text-sm font-medium">{t.given}</p>
          <div className="flex justify-end">
            <Button variant="secondary" disabled={pending} onClick={() => onChange(false, done(t.withdrawn))}>
              {t.withdraw}
            </Button>
          </div>
        </>
      ) : (
        <>
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5 size-4 accent-[var(--accent)]" checked={adult} onChange={(e) => setAdult(e.target.checked)} />
            {t.adult(name)}
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5 size-4 accent-[var(--accent)]" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
            {t.agreed(name)}
          </label>
          <p className="text-xs text-muted">{t.hint}</p>
          <div className="flex justify-end">
            <Button variant="secondary" disabled={!adult || !agreed || pending} onClick={() => onChange(true, done(t.saved))}>
              {t.give}
            </Button>
          </div>
        </>
      )}
      <FormError>{error}</FormError>
    </section>
  );
}
