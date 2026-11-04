import { ArrowRight } from "lucide-react";
import { Link } from "react-router";
import { de } from "../i18n/de";
import { useTitle } from "../lib/useTitle";
import { Button } from "../ui";

export default function Home() {
  useTitle();
  return (
    <section className="py-10 sm:py-16">
      <h1 className="text-4xl sm:text-[4rem] sm:leading-none">{de.site.name}</h1>
      <p className="mt-4 font-display text-xl text-muted italic">{de.site.tagline}</p>
      <p className="mt-6 max-w-xl text-lg">{de.home.intro}</p>
      <Button asChild className="mt-8">
        <Link to="/tabelle">
          {de.home.toTable} <ArrowRight />
        </Link>
      </Button>
    </section>
  );
}
