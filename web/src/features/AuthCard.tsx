import { useState, type FormEvent, type ReactNode } from "react";
import { de } from "../i18n/de";
import { Card, CardBody, Field } from "../ui";

// AuthCard is the narrow card the login, reset and signup pages share.
export function AuthCard({ title, intro, children }: { title: string; intro?: ReactNode; children: ReactNode }) {
  return (
    <div className="mx-auto w-full max-w-md">
      <h1 className="mb-2 text-3xl">{title}</h1>
      {intro && <p className="mb-6 text-muted">{intro}</p>}
      <Card>
        <CardBody className="flex flex-col gap-4">{children}</CardBody>
      </Card>
    </div>
  );
}

// usePasswordPair is a new password typed twice; check returns the error to show, if any.
export function usePasswordPair() {
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const fields = (
    <>
      <Field
        label={de.auth.newPassword}
        type="password"
        autoComplete="new-password"
        required
        minLength={10}
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        hint={de.auth.passwordHint}
      />
      <Field
        label={de.auth.repeatPassword}
        type="password"
        autoComplete="new-password"
        required
        value={repeat}
        onChange={(e) => setRepeat(e.target.value)}
      />
    </>
  );
  const check = () => (password !== repeat ? de.auth.mismatch : null);
  const reset = () => {
    setPassword("");
    setRepeat("");
  };
  return { password, fields, check, reset };
}

// onSubmit wraps a form handler so the browser doesn't navigate.
export function onSubmit(fn: () => void) {
  return (e: FormEvent) => {
    e.preventDefault();
    fn();
  };
}
