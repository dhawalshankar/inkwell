import { expect, test } from "vitest";
import { parseResults } from "./parseResults";

test("reads CSV with a header in any column order", () => {
  const { rows, errors } = parseResults("Name;Platz;Siege;Niederlagen;Unentschieden;Punkte\nMira K.;1;3;0;1;10\n Lumen ;2;2;1;0;\n");
  expect(errors).toEqual([]);
  expect(rows).toEqual([
    { name: "Mira K.", place: 1, wins: 3, losses: 0, draws: 1, points: 10 },
    { name: "Lumen", place: 2, wins: 2, losses: 1, draws: 0, points: null },
  ]);
});

test("reads lines without a header as place, name, wins, losses, draws, points", () => {
  const { rows, errors } = parseResults("1,Mira K.,3,0,1\n2\tLumen\t2\t1\t0\t6\n\n3, Pixelfuchs");
  expect(errors).toEqual([]);
  expect(rows).toEqual([
    { name: "Mira K.", place: 1, wins: 3, losses: 0, draws: 1, points: null },
    { name: "Lumen", place: 2, wins: 2, losses: 1, draws: 0, points: 6 },
    { name: "Pixelfuchs", place: 3, wins: 0, losses: 0, draws: 0, points: null },
  ]);
});

test("reads a JSON array or the API's results object", () => {
  const list = '[{"name":"Mira K.","place":1,"wins":3},{"player":"Lumen","rank":2,"losses":1,"points":3}]';
  expect(parseResults(list).rows).toEqual([
    { name: "Mira K.", place: 1, wins: 3, losses: 0, draws: 0, points: null },
    { name: "Lumen", place: 2, wins: 0, losses: 1, draws: 0, points: 3 },
  ]);
  expect(parseResults('{"results":[{"name":"Mira K.","place":1}]}').rows).toHaveLength(1);
});

test("names the lines it can't read", () => {
  const { rows, errors } = parseResults("1;Mira K.;3\nzwei;Lumen\n3;;1\n4;Ole;-1");
  expect(rows).toHaveLength(1);
  expect(errors).toEqual(["Zeile 2: Platz fehlt oder ist keine Zahl.", "Zeile 3: Name fehlt.", "Zeile 4: Ungültige Zahl."]);
  expect(parseResults("[{").errors).toEqual(["Das ist kein gültiges JSON."]);
});
