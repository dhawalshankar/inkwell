// A classic script in <head>, so a chosen theme applies before the first paint.
// Without a choice the page is dark (tokens.css). Keep the storage key in sync
// with src/lib/theme.ts.
try {
  var t = localStorage.getItem("inkwell.theme");
  if (t === "light" || t === "system") document.documentElement.dataset.theme = t;
} catch (e) {}
