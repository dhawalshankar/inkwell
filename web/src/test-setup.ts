import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Testing Library only cleans up by itself with Vitest's globals, which are off.
afterEach(cleanup);

// The first test of a file loads the lazy admin chunk, which takes over the
// default second on a busy machine, and on the CI runner with several jobs at
// once has taken over three (AdminPlayers, 29.11.2026). Only a failing wait
// gets slower by this; half the test timeout leaves room for the rest of a test.
configure({ asyncUtilTimeout: 10_000 });

// Radix Select opens on pointer events jsdom only half implements.
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.releasePointerCapture ??= () => {};
Element.prototype.scrollIntoView ??= () => {};
