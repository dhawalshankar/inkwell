// What a season calls its levels: the 2027 concept says Liga, older seasons say Division.
export const levels = (dach: boolean | undefined) =>
  dach
    ? { one: "Liga", many: "Ligen", all: "Alle Ligen", name: (n: string | number) => `Liga ${n}` }
    : { one: "Division", many: "Divisionen", all: "Alle Divisionen", name: (n: string | number) => `Division ${n}` };
