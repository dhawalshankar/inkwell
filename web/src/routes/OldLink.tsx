import { Link, useParams } from "react-router";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button, EmptyState } from "../ui";
import NotFound from "./NotFound";

const t = de.oldLink;

// OldLink is /alter-link/:kind, where the server sends the original site's
// links with a token in the path (oldLink in spa.go).
export default function OldLink() {
  const { kind = "" } = useParams();
  const link = Object.hasOwn(t.kinds, kind) ? t.kinds[kind] : undefined;
  useTitle(link ? t.title : de.notFound.title);
  if (!link) return <NotFound />;
  return (
    <div className="py-8">
      <EmptyState titleAs="h1" title={<span className="text-2xl">{t.title}</span>}>
        <p>
          {t.body} {link.hint}
        </p>
        <Button asChild variant="secondary">
          <Link to={link.to}>{link.action}</Link>
        </Button>
      </EmptyState>
    </div>
  );
}
