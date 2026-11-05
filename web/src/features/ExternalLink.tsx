import { ExternalLink as Icon } from "lucide-react";
import { Button } from "../ui";

// Stream, VOD and Discord URLs are typed in by hand (or imported), so only web
// links become links.
export function ExternalLink({ href, label, primary }: { href: string; label: string; primary?: boolean }) {
  if (!/^https?:\/\//i.test(href.trim())) return null;
  return (
    <Button asChild size="sm" variant={primary ? "primary" : "secondary"}>
      <a href={href} target="_blank" rel="noopener noreferrer">
        {label} <Icon />
      </a>
    </Button>
  );
}
