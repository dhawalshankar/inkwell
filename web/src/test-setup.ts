import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Testing Library only cleans up by itself with Vitest's globals, which are off.
afterEach(cleanup);

// The first test of a file loads the lazy admin chunk, which can take over the
// default second on a busy machine.
configure({ asyncUtilTimeout: 3000 });

// Radix Select opens on pointer events jsdom only half implements.
Element.prototype.hasPointerCapture ??= () => false;
Element.prototype.releasePointerCapture ??= () => {};
Element.prototype.scrollIntoView ??= () => {};
