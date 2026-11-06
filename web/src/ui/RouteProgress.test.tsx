import { act, render, screen } from "@testing-library/react";
import { Suspense, startTransition, useState } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { lazyRoute } from "../lib/lazyRoute";
import { RouteProgress } from "./RouteProgress";

afterEach(() => vi.useRealTimers());

test("the bar shows while a page's code loads, after a moment", async () => {
  vi.useFakeTimers();
  let arrive: (m: { default: () => React.JSX.Element }) => void = () => {};
  const Page = lazyRoute(() => new Promise<{ default: () => React.JSX.Element }>((r) => (arrive = r)));
  let open: () => void = () => {};
  function App() {
    const [shown, setShown] = useState(false);
    open = () => startTransition(() => setShown(true));
    return (
      <>
        <RouteProgress />
        <Suspense>{shown ? <Page /> : <p>Alte Seite</p>}</Suspense>
      </>
    );
  }
  render(<App />);
  await act(async () => open());
  expect(screen.getByText("Alte Seite")).toBeInTheDocument();
  expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
  await act(async () => vi.advanceTimersByTime(200));
  expect(screen.getByRole("progressbar", { name: "Seite lädt" })).toBeInTheDocument();
  await act(async () => arrive({ default: () => <p>Neue Seite</p> }));
  expect(screen.getByText("Neue Seite")).toBeInTheDocument();
  expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
});
