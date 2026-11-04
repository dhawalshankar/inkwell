import { Link } from "react-router";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, EmptyState } from "../ui";

export default function NotFound() {
  useTitle(de.notFound.title);
  return (
    <div className="py-8">
      <EmptyState titleAs="h1" title={<span className="text-2xl">{de.notFound.title}</span>}>
        <p>{de.notFound.body}</p>
        <Button asChild variant="secondary">
          <Link to="/">{de.notFound.home}</Link>
        </Button>
      </EmptyState>
    </div>
  );
}
