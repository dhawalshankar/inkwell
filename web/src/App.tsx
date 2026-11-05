import { lazy, Suspense } from "react";
import { Route, Routes, useLocation } from "react-router";
import Deck from "./routes/Deck";
import Decklisten from "./routes/Decklisten";
import Home from "./routes/Home";
import Kalender from "./routes/Kalender";
import Match from "./routes/Match";
import NotFound from "./routes/NotFound";
import Player from "./routes/Player";
import Players from "./routes/Players";
import Ranking from "./routes/Ranking";
import Statistik from "./routes/Statistik";
import Tabelle from "./routes/Tabelle";
import Team from "./routes/Team";
import Teamuebersicht from "./routes/Teamuebersicht";
import { Shell } from "./shell/Shell";
import { ErrorBoundary } from "./ui";

const showKit = import.meta.env.DEV || import.meta.env.VITE_KIT === "1";
const Kit = showKit ? lazy(() => import("./routes/Kit")) : null;

export default function App() {
  const { pathname } = useLocation();
  return (
    <Shell>
      <ErrorBoundary key={pathname}>
        <Suspense>
          <Routes>
            <Route path="/" element={<Home />} />
            <Route path="/tabelle" element={<Tabelle />} />
            <Route path="/kalender" element={<Kalender />} />
            <Route path="/match/:id" element={<Match />} />
            <Route path="/teamuebersicht" element={<Teamuebersicht />} />
            <Route path="/team/:slug" element={<Team />} />
            <Route path="/players" element={<Players />} />
            <Route path="/player/:slug" element={<Player />} />
            <Route path="/decklisten" element={<Decklisten />} />
            <Route path="/deck/:id" element={<Deck />} />
            <Route path="/statistik" element={<Statistik />} />
            <Route path="/ranking" element={<Ranking />} />
            {Kit && <Route path="/_kit" element={<Kit />} />}
            <Route path="*" element={<NotFound />} />
          </Routes>
        </Suspense>
      </ErrorBoundary>
    </Shell>
  );
}
