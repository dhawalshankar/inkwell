import { useLinkToken } from "../api/auth";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { SignupForm } from "./Signup";

const t = de.manager.signup;

// ManagerSignup is /manager-signup#<token>: an invited team manager sets up
// the account and lands in the team area.
export default function ManagerSignup() {
  useTitle(t.title);
  const token = useLinkToken();
  return (
    <SignupForm
      key={token}
      token={token}
      title={t.title}
      heading={(link) => (link.teams?.length ? t.titleFor(link.teams.map((x) => x.name)) : t.title)}
      intro={(link) => t.intro(link.email)}
      next="/manager"
    />
  );
}
