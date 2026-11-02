import { Link } from "react-router";

export default function Home() {
  return (
    <section className="hero">
      <h1>Inkwell</h1>
      <p className="tagline">Ink well, play well.</p>
      <p>Die Lorcana-Teamliga: Spieltage, Tabelle, Teams und Decklisten an einem Ort.</p>
      <p>
        <Link className="button" to="/tabelle">
          Zur Tabelle
        </Link>
      </p>
    </section>
  );
}
