// A classic script in <head>, so a pinned theme applies before the first paint.
// Keep the storage key in sync with src/lib/theme.ts.
try {
  var t = localStorage.getItem("inkwell.theme");
  if (t === "light" || t === "dark") document.documentElement.dataset.theme = t;
} catch (e) {}
