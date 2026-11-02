import { Link } from "react-router";

export default function NotFound() {
  return (
    <section>
      <h1>Seite nicht gefunden</h1>
      <p>
        <Link to="/">Zur Startseite</Link>
      </p>
    </section>
  );
}
