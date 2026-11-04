import { lazy, Suspense } from "react";
import { Route, Routes, useLocation } from "react-router";
import Home from "./routes/Home";
import NotFound from "./routes/NotFound";
import Tabelle from "./routes/Tabelle";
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
            {Kit && <Route path="/_kit" element={<Kit />} />}
            <Route path="*" element={<NotFound />} />
          </Routes>
        </Suspense>
      </ErrorBoundary>
    </Shell>
  );
}
