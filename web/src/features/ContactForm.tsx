import { useId, useState, type ComponentProps } from "react";
import { Link } from "react-router";
import type { ContactTopic } from "../api/adminAnalytics";
import { fieldError, formError } from "../api/client";
import { useSendContact } from "../api/contact";
import { de } from "../i18n/de";
import { cn } from "../lib/cn";
import { Button, Card, CardBody, Field, FormError, Select } from "../ui";
import { onSubmit } from "./AuthCard";

const t = de.contact;

const topics = Object.keys(t.topics) as ContactTopic[];
const fields = ["name", "email", "team", "message"];

// ContactForm sends a message to the league's inbox (/admin/postfach).
export function ContactForm() {
  const send = useSendContact();
  const [topic, setTopic] = useState<ContactTopic>("team");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [team, setTeam] = useState("");
  const [message, setMessage] = useState("");
  const [website, setWebsite] = useState("");
  const err = send.error;

  if (send.isSuccess) {
    return (
      <Card role="status">
        <CardBody className="flex flex-col items-start gap-3">
          <h2 className="text-xl">{t.sentTitle}</h2>
          <p>{t.sentBody}</p>
          <Button
            variant="secondary"
            onClick={() => {
              setMessage("");
              send.reset();
            }}
          >
            {t.another}
          </Button>
        </CardBody>
      </Card>
    );
  }

  return (
    <Card>
      <CardBody>
        <h2 className="text-xl">{t.title}</h2>
        <p className="mt-1 mb-4 text-sm text-muted">{t.intro}</p>
        <form
          className="relative flex flex-col gap-4"
          noValidate
          onSubmit={onSubmit(() => send.mutate({ topic, name, email, team: topic === "team" ? team : "", message, website }))}
        >
          <Select
            label={t.topicLabel}
            value={topic}
            onValueChange={(v) => setTopic(v as ContactTopic)}
            options={topics.map((v) => ({ value: v, label: t.topics[v] }))}
            className="w-full sm:w-72"
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label={t.nameLabel} autoComplete="name" required maxLength={80} value={name} error={fieldError(err, "name")} onChange={(e) => setName(e.target.value)} />
            <Field
              label={t.emailLabel}
              type="email"
              autoComplete="email"
              required
              value={email}
              error={fieldError(err, "email")}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>
          {topic === "team" && (
            <Field
              label={t.teamLabel}
              hint={t.teamHint}
              autoComplete="organization"
              maxLength={80}
              value={team}
              error={fieldError(err, "team")}
              onChange={(e) => setTeam(e.target.value)}
            />
          )}
          <TextArea
            label={t.messageLabel}
            hint={t.messageHint}
            required
            minLength={10}
            maxLength={5000}
            rows={6}
            value={message}
            error={fieldError(err, "message")}
            onChange={(e) => setMessage(e.target.value)}
          />
          <div aria-hidden className="absolute -left-[9999px] size-px overflow-hidden">
            <label>
              {t.honeypot}
              <input type="text" name="website" tabIndex={-1} autoComplete="off" value={website} onChange={(e) => setWebsite(e.target.value)} />
            </label>
          </div>
          <p className="text-sm text-muted">
            {t.privacy} <Link to="/datenschutz">{t.privacyLink}</Link>.
          </p>
          <FormError>{formError(err, fields)}</FormError>
          <div>
            <Button type="submit" disabled={send.isPending} aria-busy={send.isPending || undefined}>
              {send.isPending ? t.sending : t.send}
            </Button>
          </div>
        </form>
      </CardBody>
    </Card>
  );
}

function TextArea({ label, hint, error, className, ...props }: Omit<ComponentProps<"textarea">, "id"> & { label: string; hint?: string; error?: string }) {
  const id = useId();
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ") || undefined;
  return (
    <div className={cn("flex flex-col gap-1", className)}>
      <label htmlFor={id} className="text-sm font-medium">
        {label}
      </label>
      <textarea
        id={id}
        aria-describedby={describedBy}
        aria-invalid={error ? true : undefined}
        className={cn(
          "w-full rounded-lg border bg-surface px-3 py-2 placeholder:text-muted hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent",
          error ? "border-danger" : "border-border",
        )}
        {...props}
      />
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted">
          {hint}
        </p>
      )}
      {error && (
        <p id={`${id}-error`} role="alert" className="text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  );
}
