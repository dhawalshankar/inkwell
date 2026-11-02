import { NavLink, Route, Routes } from "react-router";
import Home from "./pages/Home";
import Tabelle from "./pages/Tabelle";
import NotFound from "./pages/NotFound";

export default function App() {
  return (
    <>
      <header className="site">
        <NavLink className="brand" to="/">
          Inkwell
        </NavLink>
        <nav>
          <NavLink to="/tabelle">Tabelle</NavLink>
        </nav>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/tabelle" element={<Tabelle />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </main>
      <footer className="site">Inkwell · Lorcana Teamliga</footer>
    </>
  );
}
