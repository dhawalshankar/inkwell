import { useEffect } from "react";
import { useApi, type TableResponse } from "../api";

export default function Tabelle() {
  const table = useApi<TableResponse>("/api/public/table");
  useEffect(() => {
    document.title = "Tabelle · Inkwell";
  }, []);

  if (table.state === "loading") return <p className="empty">Lädt …</p>;
  if (table.state === "error") return <p className="error">Tabelle konnte nicht geladen werden ({table.message}).</p>;

  const { season, divisions } = table.data;
  return (
    <>
      <h1>
        Tabelle {season && <small>{season.name}</small>}
      </h1>
      {season === null && <p className="empty">Noch keine Saison angelegt.</p>}
      {season !== null && divisions.length === 0 && <p className="empty">Noch keine Teams in dieser Saison.</p>}
      {divisions.map((d) => (
        <section key={d.division}>
          <h2>Division {d.division}</h2>
          <div className="scroll">
            <table className="standings">
              <thead>
                <tr>
                  <th>#</th>
                  <th className="team">Team</th>
                  <th title="Spiele">Sp</th>
                  <th title="Siege">S</th>
                  <th title="Unentschieden">U</th>
                  <th title="Niederlagen">N</th>
                  <th>Games</th>
                  <th title="Differenz">+/−</th>
                  <th title="Punkte">Pkt</th>
                </tr>
              </thead>
              <tbody>
                {d.rows.map((r) => (
                  <tr key={r.team.slug}>
                    <td>{r.rank}</td>
                    <td className="team">{r.team.name}</td>
                    <td>{r.played}</td>
                    <td>{r.wins}</td>
                    <td>{r.draws}</td>
                    <td>{r.losses}</td>
                    <td>
                      {r.gameWins}:{r.gameLosses}
                    </td>
                    <td>{r.gameWins - r.gameLosses}</td>
                    <td>
                      <strong>{r.points}</strong>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      ))}
    </>
  );
}
