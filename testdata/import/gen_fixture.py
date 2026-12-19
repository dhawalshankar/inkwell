"""Writes the synthetic importer fixture (testdata/import/site) in the NewDir layout.

Usage: python3 -I gen_fixture.py <repo root>
"""
import hashlib, json, math, os, shutil, sys
from datetime import datetime, timezone, timedelta

ROOT = sys.argv[1]
OUT = os.path.join(ROOT, "testdata/import/site")
GEN = 1793905419877
BERLIN_SUMMER = timedelta(hours=2)  # all fixture dates fall in CEST

PNG = bytes.fromhex(
    "89504e470d0a1a0a0000000d4948445200000001000000010802000000907753de0000001049444154789c62fabf9f01100000ffff"
    "048701c11b716b280000000049454e44ae426082")

def name_file(path):
    p = path.lstrip("/")
    for c in "/?=&":
        p = p.replace(c, "_")
    return p + ".json"

def write(path, obj):
    with open(os.path.join(OUT, name_file(path)), "w", encoding="utf-8") as f:
        json.dump(obj, f, ensure_ascii=False, separators=(",", ":"))
        f.write("\n")

def write_file(url, data):
    os.makedirs(os.path.join(OUT, "files"), exist_ok=True)
    with open(os.path.join(OUT, "files", hashlib.sha256(url.encode()).hexdigest()), "wb") as f:
        f.write(data)

# --- teams -----------------------------------------------------------------
TEAMS = {  # key: (api id or None, name, short, logoSlug, logoScale, sortOrder)
    "owls": (1, "Amber Owls", "AO", "owls", 1, 0),
    "foxes": (2, "Copper Foxes", "CF", "copper-fox", 1.2, 1),
    "turtles": (3, "Tide Turtles", "TT", "turtles", 1, 2),
    "elks": (4, "Ember's Elks", "EE", "embers-elks", 1, 3),
    "wolves": (5, "Velvet Wolves", "VW", "velvet-wolves", 1, 4),
    "geese": (6, "Glimmer Geese", "GG", "geese", 1, 5),
    "ferrets": (7, "Frost Ferrets", "FF", "frost-ferrets", 1, 6),
    "lynx": (8, "Lantern Lynx", "LL", "lynx", 1, 7),
    "moths": (None, "Paper Moths", None, None, 1, 0),      # only known by name (S1 Div 2)
    "quokkas": (None, "Quill Quokkas", None, None, 1, 0),  # only in relegation (qualifier)
}

def tname(k): return TEAMS[k][1]
def tlogo(k): return TEAMS[k][3]
def tslug(k):
    import re
    s = tname(k).lower().replace("'", "").replace("’", "")
    return re.sub(r"[^a-z0-9]+", "-", s).strip("-")

DIVS = {
    1: {1: ["owls", "foxes", "geese", "wolves"], 2: ["turtles", "elks", "ferrets", "moths"]},
    2: {1: ["owls", "elks", "turtles", "foxes"], 2: ["ferrets", "geese", "wolves", "lynx"]},
}
def division_of(season, team):
    for d, ts in DIVS[season].items():
        if team in ts:
            return d
    return 2  # quokkas (qualifier)

# --- players ---------------------------------------------------------------
# slug, name, image
def img(slug): return f"https://lh3.googleusercontent.com/d/fixture-{slug}"
ROSTERS1 = {
    "owls": [("nova", "Nova"), ("hoot", "Hoot"), ("pip", "Pip"), ("sable", "Sable")],
    "foxes": [("kit", "Kit"), ("vixen", "Vixen"), ("tod", "Tod"), ("saffron", "Saffron")],
    "geese": [("honk", "Honk"), ("gander", "Gander"), ("plume", "Plume"), ("wren", "Wren")],
    "wolves": [("lupa", "Lupa"), ("fang", "Fang"), ("howl", "Howl"), ("grey", "Grey")],
    "turtles": [("shelly", "Shelly"), ("tortuga", "Tortuga"), ("drift", "Drift"), ("coral", "Coral")],
    "elks": [("antler", "Antler"), ("moose", "Moose"), ("bramble", "Bramble"), ("fern", "Fern")],
    "ferrets": [("frost", "Frost"), ("slink", "Slink"), ("weasel", "Weasel"), ("sleet", "Sleet")],
    "moths": [("dusty", "Dusty"), ("lumen", "Lumen"), ("flicker", "Flicker"), ("gauze", "Gauze")],
}
ROSTERS1["quokkas"] = [("quill", "Quill"), ("wombat", "Wombat"), ("pouch", "Pouch")]  # lineup only, no ELO row
ROSTERS2 = {k: list(v) for k, v in ROSTERS1.items() if k not in ("moths", "quokkas")}
ROSTERS2["owls"][0] = ("owl-nova", "Owl Nova")  # renamed: nova (S1) -> owl-nova (S2)
ROSTERS2["lynx"] = [("tufts", "Tufts"), ("lynxy", "Lynxy"), ("bobcat", "Bobcat"), ("zoe", "Zoë")]
ROSTERS = {1: ROSTERS1, 2: ROSTERS2}
IDENTITY = {"nova": "owl-nova"}  # the same person
def person(slug): return IDENTITY.get(slug, slug)

IMAGES = {}
for s in ROSTERS.values():
    for ps in s.values():
        for slug, _ in ps:
            IMAGES[slug] = img(slug)
# The original keeps ELO per team and season: a sub's games for another team, and a
# player without a roster spot, count on rows its ELO list doesn't show.
SUB_LINEUPS = {(23, "b", 0): ("tufts", "Tufts"),  # Lantern Lynx's Tufts subs for Frost Ferrets
               (19, "a", 2): ("bandit", "Bandit")}  # on no roster
IMAGES["bandit"] = img("bandit")
IMAGES["hoot"] = "/player-image/7"   # on the base host; the fixture has this file
IMAGES["kit"] = "/player-image/12"   # on the base host; no file recorded
IMAGES["grey"] = None
IMAGES["nova"] = IMAGES["owl-nova"] = img("owl-nova")
NICKNAMES = {"hoot": "Hooty", "owl-nova": "Novs", "tortuga": "Tortu"}
MISSING_PAGES = {"dusty"}  # /api/player/dusty answers 404

# Lineups: the first three of the roster, except where rotated. sable and grey never play.
def lineup(season, team, match_id):
    r = ROSTERS[season][team]
    if team in ("foxes", "elks"):
        drop = match_id % 4
        return [p for i, p in enumerate(r) if i != drop][:3]
    if team == "owls" and season == 1 and match_id == 15:
        return [("owl-nova", "Owl Nova")] + r[1:3]  # both of nova's slugs in season-1 lineups
    return r[:3]

INKS = ["amber_steel", "ruby_amethyst", "sapphire_amethyst", "emerald_sapphire", "amber_emerald",
        "amethyst_steel", "ruby_amber", "emerald_ruby", "sapphire_steel"]
LABEL = {"amber": "Amber", "amethyst": "Amethyst", "emerald": "Emerald", "ruby": "Ruby",
         "sapphire": "Sapphire", "steel": "Steel"}
def ink_label(c): return " / ".join(LABEL[p] for p in c.split("_"))

# --- matches ---------------------------------------------------------------
# id, season, stage, matchday, a, b, tables ("AB" per table; "-" = empty table), date (Berlin), extra
def M(id, season, stage, md, a, b, tables, date, **kw):
    return dict(id=id, season=season, stage=stage, md=md, a=a, b=b, tables=tables, date=date, **kw)

MATCHES = [
    M(1, 1, "regular", 1, "owls", "foxes", ["AA", "AB", "BA"], "2026-06-03T20:00", list_swapped=True),
    M(2, 1, "regular", 1, "geese", "wolves", ["AA", "AB", "BA"], "2026-06-04T20:00", stream=""),
    M(3, 1, "regular", 1, "turtles", "elks", ["AB", "AA", "BA"], "2026-06-05T19:30"),
    M(4, 1, "regular", 1, "ferrets", "moths", ["AA", "BB", "AB"], "2026-06-08T20:00"),
    M(5, 1, "regular", 2, "owls", "geese", ["AA", "BB", "AA"], "2026-06-16T20:00"),
    M(6, 1, "regular", 2, "foxes", "wolves", ["AA", "BD", "AB"], "2026-06-17T20:00"),  # OT draw
    M(7, 1, "regular", 2, "turtles", "ferrets", ["AA", "AB", "A"], "2026-06-18T20:00"),  # one-game table
    M(8, 1, "regular", 2, "elks", "moths", ["AB", "AA", "BA"], "2026-06-22T20:00"),
    M(9, 1, "regular", 3, "owls", "wolves", ["AA", "AA", "AB"], "2026-06-30T20:00"),
    M(10, 1, "regular", 3, "foxes", "geese", ["AA", "BA", "AB"], "2026-07-01T20:00"),
    M(11, 1, "regular", 3, "turtles", "moths", ["AA", "AB", "AA"], "2026-07-02T20:00"),
    M(12, 1, "regular", 3, "elks", "ferrets", ["AA", "AB", "BA"], "2026-07-06T20:00"),
    M(13, 1, "semi1", None, "owls", "wolves", ["AB", "BA", "AB", "A"], "2026-07-25T17:30"),  # decider
    M(14, 1, "semi2", None, "foxes", "geese", ["BB", "AB", "BA"], "2026-07-25T15:00"),
    M(15, 1, "final", None, "owls", "geese", ["AA", "AB", "BA"], "2026-07-26T17:30", featured=True),
    M(16, 1, "third", None, "wolves", "foxes", ["AA", "-", "-"], "2026-07-26T15:00"),  # only table 1
    # relegation:1:2 played as match 29: not in /api/public/matches, only its decks refer to it
    M(29, 1, "qualifier_relegation", None, "ferrets", "quokkas", ["AA", "AB", "BA"], "2026-08-02T16:00"),
    M(17, 2, "regular", 1, "owls", "foxes", ["AA", "BA", "AB"], "2026-10-14T20:00"),
    M(18, 2, "regular", 1, "turtles", "elks", ["AB", "AB", "BA"], "2026-10-15T20:00"),
    M(19, 2, "regular", 1, "wolves", "geese", ["AB", "BB", "BA"], "2026-10-16T20:00"),
    M(20, 2, "regular", 1, "ferrets", "lynx", ["AA", "AB", "AA"], "2026-10-20T20:00"),
    M(21, 2, "regular", 2, "owls", "turtles", ["AA", "AB", "BA"], "2026-10-28T20:00", featured=True),
    M(22, 2, "regular", 2, "foxes", "elks", [], "2026-11-05T20:00", live=True),
    M(23, 2, "regular", 2, "wolves", "ferrets", ["AA", "BB", "AB"], "2026-10-29T20:00"),
    M(24, 2, "regular", 2, "geese", "lynx", [], "2026-11-06T20:00"),
    M(25, 2, "regular", 3, "owls", "elks", [], "2026-11-10T20:00"),
    M(26, 2, "regular", 3, "foxes", "turtles", [], None),  # unplayed, no date
    M(27, 2, "regular", 3, "wolves", "lynx", [], "2026-11-12T20:00"),
    M(28, 2, "regular", 3, "geese", "ferrets", [], "2026-11-13T19:30"),
]
STAGE_LABEL = {"semi1": "Halbfinale 1", "semi2": "Halbfinale 2", "final": "Finale", "third": "Spiel um Platz 3"}
DECKS_FOR = {15, 17, 18, 21, 29}
UNLISTED = {29}
# Relegation games don't count for ELO on the original (Saison 2: exactly match 236's games are missing).
RELEGATION_COUNTS_IN_ELO = False
NO_DETAIL = {27, 28}  # unplayed; their detail answers 404
STALE_DECK_TEAM = {(17, "b"): "Copper-Fox"}  # the deck listing's old name (its logo slug)
NO_DETAIL_SLOTS = {(17, "b")}  # the detail lists these decks on no side
SUBMITTED_BY = {(21, "b", "Drift"): "Coral"}  # a teammate submitted Drift's deck under their own name

def played(m): return bool(m["tables"])
def score(m):
    a = sum(t.count("A") for t in m["tables"] if t != "-")
    b = sum(t.count("B") for t in m["tables"] if t != "-")
    return a, b

def stream(m):
    if "stream" in m:
        return m["stream"]
    return f"https://www.twitch.tv/inkwell_fixture{1 + m['id'] % 2}"

# --- streamers -------------------------------------------------------------
def streamer(id, name, slug, bio=None, twitch=None, youtube=None, instagram=None, twitterX=None, facebook=None):
    return {"id": id, "name": name, "slug": slug, "bio": bio, "twitch": twitch, "youtube": youtube,
            "instagram": instagram, "twitterX": twitterX, "facebook": facebook, "streamUrl": twitch}
STREAMERS = [  # (streamer, its stream count)
    (streamer(3, "Inky Fox", "inky-fox", bio="Streams every league night.", twitch="https://www.twitch.tv/inky_fixture",
              youtube="https://www.youtube.com/@inky_fixture"), 2),
    (streamer(5, "Quill Cast", "quill-cast", instagram="https://www.instagram.com/quill_fixture"), 1),
    (streamer(8, "Paper Lantern", "paper-lantern", twitch="https://www.twitch.tv/lantern_fixture"), 2),
]
# id, date, match id (None: unmatched), team names (None: the match's), main streamer, co-streamer, channel, has a VOD
STREAMS = [
    (1, "2026-10-14", 17, ("Amber Owls", "Copper-Fox"), "inky fox", "Echo", "ltd1", True),  # an old team name
    (2, "2026-10-15", 18, ("Ember's Elks", "Tide Turtles"), "Quill Cast", None, "own", True),  # sides swapped
    (3, "2026-06-04", 2, None, "Paper Lantern", None, None, False),  # the match lists no stream
    (4, "2026-10-16", 19, None, "Ghost Caster", None, "ltd2", False),  # not a listed streamer
    (5, "2026-10-22", None, (None, None), None, None, "ltd2", False),  # a show match without teams
    (6, "2026-10-15", None, ("Amber Owls", "Copper Foxes"), "Inky Fox", None, "ltd1", False),  # no match that day
    (7, "2026-08-02", 29, None, "Paper Lantern", None, "ltd1", True),  # relegation
]

# Teams' links on their pages; the original stores what the team typed, not only URLs.
SOCIALS = {
    "owls": {"homepage": "https://amber-owls.example", "instagram": "https://www.instagram.com/amber_owls_fixture",
             "twitch": "  https://www.twitch.tv/amber_owls_fixture  ", "youtube": None, "twitter": None},
    "foxes": {"homepage": None, "instagram": "@copper_foxes_fixture", "twitch": None,
              "youtube": "https://www.youtube.com/@copper_foxes_fixture", "twitter": "https://x.com/copper_fixture"},
    "geese": {"homepage": "glimmer-geese.example", "instagram": "glimmer.geese_fixture",
              "twitch": "http://twitch.tv/geese_fixture", "youtube": "GlimmerGeese", "twitter": "Glimmer Geese"},
}

# --- qualifier --------------------------------------------------------------
# The original's qualifier for the season after season 1, held the day before
# season 1's relegation. Rust Ravens play only here; "Tide turtles" is Tide
# Turtles spelled differently.
QUALI_TEAMS = [  # participant id, name
    (11, "Quill Quokkas"), (12, "Lantern Lynx"), (13, "Tide turtles"), (14, "Paper Moths"), (15, "Rust Ravens")]
QUALI_DROPPED = {15}  # after round 2
# round: [(pairing id, table, a, b, games a, games b, intentional draw)]; b None is a bye
QUALI_ROUNDS = {
    1: [(1, 1, 11, 12, 4, 2, False), (2, 2, 13, 14, 3, 3, False), (3, None, 15, None, 6, 0, False)],
    2: [(4, 1, 11, 13, 2, 3, False), (5, 2, 15, 12, 0, 0, True), (6, None, 14, None, 6, 0, False)],
    3: [(7, 1, 13, 12, 4, 2, False), (8, 2, 11, 14, 5, 1, False)],
}
QUALI_TIMER_ENDS = "2026-08-01T21:40"

def quali_standings():
    """The original's standings, computed as internal/swiss does."""
    floor = 1 / 3
    rec = {pid: dict(wins=0, losses=0, draws=0, byes=0, mp=0, pts=0, matches=0, gw=0, gp=0, opp=[]) for pid, _ in QUALI_TEAMS}
    for pairings in QUALI_ROUNDS.values():
        for _, _, a, b, ga, gb, _ in pairings:
            if b is None:
                rec[a]["wins"] += 1; rec[a]["byes"] += 1; rec[a]["mp"] += 3
                continue
            for me, other, won, lost in ((a, b, ga, gb), (b, a, gb, ga)):
                r = rec[me]
                pts = 3 if won > lost else 0 if won < lost else 1
                r["wins" if won > lost else "losses" if won < lost else "draws"] += 1
                r["mp"] += pts; r["pts"] += pts; r["matches"] += 1
                r["gw"] += won; r["gp"] += won + lost; r["opp"].append(other)
    mwp = lambda r: floor if r["matches"] == 0 else max(floor, r["pts"] / (3 * r["matches"]))
    gwp = lambda r: floor if r["gp"] == 0 else max(floor, r["gw"] / r["gp"])
    rows = []
    for seed, (pid, name) in enumerate(QUALI_TEAMS, 1):
        r = rec[pid]
        n = len(r["opp"])
        rows.append({"id": pid, "name": name, "seed": seed, "wins": r["wins"], "losses": r["losses"], "draws": r["draws"],
                     "byes": r["byes"], "matchPoints": r["mp"],
                     "omw": sum(mwp(rec[o]) for o in r["opp"]) / n if n else 0, "gw": gwp(r),
                     "ogw": sum(gwp(rec[o]) for o in r["opp"]) / n if n else 0,
                     "played": r["wins"] + r["losses"] + r["draws"], "dropped": pid in QUALI_DROPPED})
    rows.sort(key=lambda s: (-s["matchPoints"], -round(s["omw"], 9), -round(s["gw"], 9), -round(s["ogw"], 9), s["seed"]))
    for i, s in enumerate(rows, 1):
        s["rank"] = i
    return rows

def quali_pairing(p):
    pid, table, a, b, ga, gb, intentional = p
    name = dict(QUALI_TEAMS)
    outcome = "bye" if b is None else "a" if ga > gb else "b" if ga < gb else "draw"
    return {"reportConflict": False, "id": pid, "table": table, "teamA": name[a], "aParticipantId": a,
            "bParticipantId": b, "teamB": name.get(b), "aGameWins": ga, "bGameWins": gb, "intentionalDraw": intentional,
            "resultStatus": "confirmed", "outcome": outcome, "matchId": None, "draftPhase": None, "spectator": None}

def stream_entry(id, date, match_id, names, main, co, channel, vod):
    m = next((m for m in MATCHES if m["id"] == match_id), None)
    a, b = names or (tname(m["a"]), tname(m["b"]))
    division = None
    if m and m["stage"].endswith("relegation"):
        division = "Relegation"
    elif a:
        division = str(division_of(m["season"] if m else 2, m["a"] if m else "owls"))
    url = "https://www.twitch.tv/quill_fixture" if channel == "own" else \
        f"https://www.twitch.tv/inkwell_fixture{1 if channel == 'ltd1' else 2}"
    return {"id": id, "streamDate": date, "division": division,
            "spieltag": str(m["md"]) if m and m["md"] else None, "teamAName": a, "teamBName": b,
            "pairing": f"{a} - {b}" if a else "Show match // casted by Inky Fox",
            "mainStreamer": main, "coStreamer": co, "channelType": channel, "streamUrl": url,
            "vodUrl": f"https://www.twitch.tv/videos/{9000 + id}" if vod else None}

# --- decks -----------------------------------------------------------------
def load_cards():
    cards = {}
    base = os.path.join(ROOT, "testdata/lorcast/sets")
    for code in sorted(os.listdir(base)):
        for c in json.load(open(os.path.join(base, code, "cards.json"), encoding="utf-8")):
            inks = c.get("inks") or ([c["ink"]] if c.get("ink") else [])
            if len(inks) != 1:
                continue
            name = c["name"] + (" - " + c["version"] if c.get("version") else "")
            cards.setdefault(inks[0], {})[name] = (c["cost"], c["inkwell"], c["type"][0])
    return cards
CARDS = load_cards()

def deck_groups(combo):
    inks = [LABEL[p] for p in combo.split("_")]
    pool = []
    for ink in inks:
        pool += [(n, ink) + v for n, v in sorted(CARDS[ink].items())][:8]
    pool = pool[:15]
    counts = [4] * 15
    total = 4 * len(pool)
    i = 0
    while total < 60:  # pools may be short
        counts[i % len(pool)] += 1
        total += 1
        i += 1
    groups = {}
    for (name, ink, cost, inkable, typ), n in zip(pool, counts):
        groups.setdefault(typ, []).append({"name": name, "count": n, "cost": cost, "ink": ink,
                                           "inkable": inkable, "imageUrl": None})
    order = ["Character", "Action", "Item", "Location"]
    return [{"type": t, "cards": sorted(groups[t], key=lambda c: (c["cost"], c["name"]))}
            for t in order if t in groups]

# --- build -----------------------------------------------------------------
def main():
    if os.path.isdir(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)

    ink_n = 0
    def next_ink():
        nonlocal ink_n
        ink_n += 1
        return INKS[ink_n % len(INKS)]

    details, decks, deck_id = {}, [], 101
    for m in MATCHES:
        s = m["season"]
        div_no = division_of(s, m["a"])
        m["division"] = div_no
        regular = m["stage"] == "regular"
        relegation = m["stage"].endswith("relegation")
        spieltag = str(m["md"]) if regular else None if relegation else STAGE_LABEL[m["stage"]]
        division = str(div_no) if regular else "Relegation" if relegation else f"Division {div_no}"
        m["spieltag"], m["div_text"] = spieltag, division
        published = played(m)
        m["published"] = published
        if not played(m):
            details[m["id"]] = {
                "mode": "preview", "id": m["id"], "teamA": tname(m["a"]), "teamB": tname(m["b"]),
                "logoA": tlogo(m["a"]), "logoB": tlogo(m["b"]), "division": division, "spieltag": spieltag,
                "matchDate": m["date"], "streamUrl": stream(m), "spectatorUrl": None, "isLive": bool(m.get("live")),
            }
            continue
        la, lb = lineup(s, m["a"], m["id"]), lineup(s, m["b"], m["id"])
        for (mid, key, i), p in SUB_LINEUPS.items():
            if mid == m["id"]:
                (la if key == "a" else lb)[i] = p
        tables, inks_at = [], {}
        for i, res in enumerate(m["tables"]):
            tisch = i + 1
            if res == "-":
                empty = {"player": "", "playerSlug": None, "imageUrl": None, "ink": None, "inkLabel": None, "wins": 0}
                tables.append({"tisch": tisch, "isDecider": False, "a": dict(empty), "b": dict(empty),
                               "games": [], "hasResult": False})
                continue
            pa, pb = la[i % 3], lb[i % 3]  # a decider is played by table 1's players
            ia, ib = next_ink(), next_ink()
            inks_at[("a", pa[0])], inks_at[("b", pb[0])] = ia, ib
            games = [{"gameNumber": g + 1, "winner": w, "overtime": w == "D"} for g, w in enumerate(res)]
            side = lambda p, ink, wins: {"player": p[1], "playerSlug": p[0], "imageUrl": IMAGES[p[0]],
                                         "ink": ink, "inkLabel": ink_label(ink), "wins": wins}
            tables.append({"tisch": tisch, "isDecider": tisch > 3,
                           "a": side(pa, ia, res.count("A")), "b": side(pb, ib, res.count("B")),
                           "games": games, "hasResult": True})
        sa, sb = score(m)
        md = {"a": [], "b": []}
        if m["id"] in DECKS_FOR:
            for key, team, lu in (("a", m["a"], la), ("b", m["b"], lb)):
                order = list(reversed(lu)) if (m["id"], key) == (17, "a") else lu
                for slot, p in enumerate(order, 1):
                    combo = inks_at[(key, p[0])]
                    inks = [LABEL[x] for x in combo.split("_")]  # the original's order, e.g. Ruby, Amber
                    name = None if deck_id % 3 == 0 else f"{p[1]}'s {inks[0]} Deck"
                    submitter = SUBMITTED_BY.get((m["id"], key, p[1]), p[1])
                    md[key].append({"slotIndex": slot, "playerName": submitter, "deckName": name, "inks": inks,
                                    "cardCount": 60, "imageUrl": f"/api/deck-image/{deck_id}",
                                    "pdfUrl": f"/api/deck-pdf/{deck_id}"})
                    decks.append(dict(id=deck_id, player=submitter, team=team, deckName=name, inks=inks, match=m,
                                      image=IMAGES[p[0]], combo=combo,
                                      teamName=STALE_DECK_TEAM.get((m["id"], key), tname(team))))
                    deck_id += 1
                if (m["id"], key) in NO_DETAIL_SLOTS:
                    md[key] = []
        details[m["id"]] = {
            "mode": "recap", "id": m["id"],
            "teamA": {"name": tname(m["a"]), "slug": tslug(m["a"]), "logoSlug": tlogo(m["a"])},
            "teamB": {"name": tname(m["b"]), "slug": tslug(m["b"]), "logoSlug": tlogo(m["b"])},
            "division": division, "divisionLabel": f"Division {div_no}", "spieltag": spieltag,
            "matchDate": m["date"], "isPlayoff": not regular and not relegation, "scoreA": sa, "scoreB": sb, "tables": tables,
            "streamUrl": stream(m), "isLive": False, "decks": md, "generatedAt": GEN,
        }
        m["lineups"] = (la, lb)

    for id, d in details.items():
        if id not in NO_DETAIL:
            write(f"/api/public/match/{id}", d)

    listing = []
    for m in MATCHES:
        if m["id"] in UNLISTED:
            continue
        sa, sb = score(m)
        a, b = m["a"], m["b"]
        if m.get("list_swapped"):
            a, b, sa, sb = b, a, sb, sa
        listing.append({"id": m["id"], "teamA": tname(a), "teamB": tname(b), "division": m["div_text"],
                        "logoA": tlogo(a), "logoB": tlogo(b), "matchDate": m["date"], "published": m["published"],
                        "spieltag": m["spieltag"], "isPlayoff": m["stage"] != "regular",
                        "stageLabel": STAGE_LABEL.get(m["stage"]), "streamUrl": stream(m),
                        "isLive": bool(m.get("live")), "featured": bool(m.get("featured")),
                        "winsA": sa, "winsB": sb, "hasResult": played(m), "season": m["season"]})
    write("/api/public/matches", {"matches": listing, "generatedAt": GEN})

    # decks
    write("/api/public/decks", {"decks": [
        {"id": d["id"], "player": d["player"], "team": d["teamName"], "deckName": d["deckName"],
         "inks": d["inks"], "cardCount": 60, "playerImage": d["image"], "matchId": d["match"]["id"],
         "teamA": tname(d["match"]["a"]), "teamB": tname(d["match"]["b"]), "spieltag": d["match"]["spieltag"],
         "division": "relegation" if d["match"]["id"] in UNLISTED else str(d["match"]["division"])} for d in sorted(decks, key=lambda d: -d["id"])]})
    for d in decks:
        m = d["match"]
        write(f"/api/public/deck/{d['id']}", {
            "id": d["id"], "player": d["player"], "team": tname(d["team"]), "deckName": d["deckName"],
            "playerImage": d["image"], "inks": d["inks"],
            "match": {"id": m["id"], "teamA": tname(m["a"]), "teamB": tname(m["b"]),
                      "spieltag": m["spieltag"], "division": str(m["division"])},
            "counts": {"total": 60}, "groups": deck_groups(d["combo"])})

    # standings
    tables = {}
    for s in (1, 2):
        for div in (1, 2):
            rows = {t: dict(team=tname(t), played=0, wins=0, draws=0, losses=0, gameWins=0, gameLosses=0, points=0)
                    for t in DIVS[s][div]}
            for m in MATCHES:
                if m["season"] != s or m["stage"] != "regular" or not played(m) or m["a"] not in rows:
                    continue
                sa, sb = score(m)
                for t, w, l in ((m["a"], sa, sb), (m["b"], sb, sa)):
                    r = rows[t]
                    r["played"] += 1
                    r["gameWins"] += w
                    r["gameLosses"] += l
                    if w > l: r["wins"] += 1; r["points"] += 3
                    elif w == l: r["draws"] += 1; r["points"] += 1
                    else: r["losses"] += 1
            ordered = sorted(rows.items(), key=lambda kv: (-kv[1]["points"], -(kv[1]["gameWins"] - kv[1]["gameLosses"])))
            keys = [(r["points"], r["gameWins"] - r["gameLosses"]) for _, r in ordered]
            assert len(set(keys)) == len(keys), f"tie in season {s} div {div}: {ordered}"
            out = []
            for rank, (t, r) in enumerate(ordered, 1):
                out.append(dict(r, rank=rank, logoSlug=tlogo(t)))
            assert [t for t, _ in ordered] == DIVS[s][div], (s, div, [t for t, _ in ordered])
            tables[(s, div)] = out
            write(f"/api/table/{div}?season={s}", {"division": f"Division {div}", "rows": out, "season": s,
                                                   "currentSeason": 2, "seasons": [2, 1], "generatedAt": GEN})
    write("/api/table/1", {"division": "Division 1", "rows": tables[(2, 1)], "season": 2, "currentSeason": 2,
                           "seasons": [2, 1], "generatedAt": GEN})

    def elo_row(season, team, slug):
        if any(person(sl) == person(slug) for sl, _ in ROSTERS[season].get(team, [])):
            return person(slug)
        return (slug, team)

    # elo (our replay: draws score half and count as games; ordered by date, match, table, game)
    for s in (1, 2):
        games = []
        counted = (m for m in MATCHES if m["season"] == s and played(m)
                   and (RELEGATION_COUNTS_IN_ELO or not m["stage"].endswith("relegation")))
        for m in sorted(counted, key=lambda m: (m["date"], m["id"])):
            la, lb = m["lineups"]
            for i, res in enumerate(m["tables"]):
                if res == "-":
                    continue
                ka, kb = elo_row(s, m["a"], la[i % 3][0]), elo_row(s, m["b"], lb[i % 3][0])
                for w in res:
                    games.append((ka, kb, {"A": 1, "B": 0, "D": 0.5}[w]))
        rt = {}
        def get(p):
            return rt.setdefault(p, dict(r=1200.0, peak=1200.0, games=0, wins=0, losses=0, draws=0))
        for a, b, sc in games:
            ra, rb = get(a), get(b)
            exp = 1 / (1 + 10 ** ((rb["r"] - ra["r"]) / 400))
            delta = 32 * (sc - exp)
            ra["r"] += delta
            rb["r"] -= delta
            for r in (ra, rb):
                r["games"] += 1
                r["peak"] = max(r["peak"], r["r"])
            if sc == 1: ra["wins"] += 1; rb["losses"] += 1
            elif sc == 0: ra["losses"] += 1; rb["wins"] += 1
            else: ra["draws"] += 1; rb["draws"] += 1
        divisions, row_id = [], 1000 * s
        for div in (1, 2):
            entries = []
            teams = list(DIVS[s][div])
            if div == 2 and RELEGATION_COUNTS_IN_ELO:
                teams += [m["b"] for m in MATCHES if m["season"] == s and m["stage"] == "qualifier_relegation"]
            for t in teams:
                for slug, name in ROSTERS[s][t]:
                    if t not in DIVS[s][div] and person(slug) not in rt:
                        continue
                    r = rt.get(person(slug)) or dict(r=1200.0, peak=1200.0, games=0, wins=0, losses=0)
                    row_id += 1
                    entries.append(dict(playerId=row_id, name=name, teamName=tname(t), slug=slug,
                                        division=f"Division {div}", imageUrl=IMAGES[slug], exact=r["r"],
                                        elo=math.floor(r["r"] + 0.5), games=r["games"], wins=r["wins"],
                                        losses=r["losses"], peak=math.floor(r["peak"] + 0.5), logoSlug=tlogo(t)))
            entries.sort(key=lambda e: (-e["elo"], -e["games"], e["name"].lower(), e["slug"]))
            for rank, e in enumerate(entries, 1):
                del e["exact"]
                e["rank"] = rank
            divisions.append({"division": f"Division {div}", "players": entries})
        write(f"/api/public/elo?season={s}", {
            "season": s, "currentSeason": 2, "isCurrent": s == 2, "availableSeasons": [2, 1] if s == 2 else [2],
            "startElo": 1200, "kFactor": 32, "prizes": [25, 15, 10] if s == 2 else None,
            "includesPlayoffs": True, "divisions": divisions, "generatedAt": GEN})

    # postseason
    def ko(id):
        m = next(m for m in MATCHES if m["id"] == id)
        sa, sb = score(m)
        winner = None
        if m["stage"] != "third":
            winner = tname(m["a"]) if sa > sb else tname(m["b"])
        return {"teamA": tname(m["a"]), "teamB": tname(m["b"]), "logoA": tlogo(m["a"]), "logoB": tlogo(m["b"]),
                "winner": winner, "published": True, "matchDate": m["date"], "streamUrl": stream(m), "isLive": False}
    def top4(s):
        return [{"rank": r["rank"], "team": r["team"], "points": r["points"], "logoSlug": r["logoSlug"]}
                for r in tables[(s, 1)]]
    def epoch_ms(berlin):
        dt = datetime.fromisoformat(berlin).replace(tzinfo=timezone(BERLIN_SUMMER))
        return int(dt.timestamp() * 1000)
    write("/api/public/postseason?season=1", {
        "season": 1,
        "divisions": [{"division": "Division 1", "top4": top4(1), "semi1": ko(13), "semi2": ko(14),
                       "final": ko(15), "third": ko(16), "hasPlayoffs": True}],
        "relegation": [
            {"id": 1, "type": "div1_relegation", "teamA": tname("geese"), "teamB": tname("elks"),
             "logoA": tlogo("geese"), "logoB": tlogo("elks"), "winner": "B", "winnerTeam": tname("elks"),
             "scheduledAt": epoch_ms("2026-08-02T18:00"), "resolvedAt": epoch_ms("2026-08-02T20:31") + 417,
             "notes": "Div1-3. vs Div2-2. — Sieger Div1"},
            {"id": 2, "type": "qualifier_relegation", "teamA": tname("ferrets"), "teamB": tname("quokkas"),
             "logoA": tlogo("ferrets"), "logoB": None, "winner": "A", "winnerTeam": tname("ferrets"),
             "scheduledAt": epoch_ms("2026-08-02T16:00"), "resolvedAt": epoch_ms("2026-08-02T18:12") + 803,
             "notes": "Div2 vs Quali-1. — Sieger Div2"},
        ],
        "generatedAt": GEN})
    write("/api/public/postseason?season=2", {
        "season": 2,
        "divisions": [{"division": "Division 1", "top4": top4(2), "semi1": None, "semi2": None,
                       "final": None, "third": None, "hasPlayoffs": False}],
        "relegation": [], "generatedAt": GEN})

    # stats
    sets = {1: [(5, [1, 2]), (6, [3])], 2: [(6, [1]), (7, [2, 3])]}
    for s, ss in sets.items():
        write(f"/api/public/stats?season={s}", {
            "division": "all", "spieltag": "all", "set": "all", "season": s, "availableSeasons": [1, 2],
            "currentSeason": 2, "availableSpieltage": [1, 2, 3],
            "availableSets": [{"setNumber": n, "label": f"Set {n}", "spieltage": sp} for n, sp in ss],
            "generatedAt": GEN})

    # calendar: season 1 matchday 1 is missing, season 2 matchday 2 is split
    def md_event(s, n, start, end):
        return {"date": start, "endDate": end, "type": "matchday", "season": s, "spieltag": n,
                "title": f"Saison {s} · Spieltag {n}"}
    def league_event(date, title, typ="league"):
        return {"date": date, "endDate": None, "type": typ, "season": None, "spieltag": None, "title": title}
    write("/api/public/calendar-events", {"events": [
        md_event(1, 2, "2026-06-15", "2026-06-28"),
        md_event(1, 3, "2026-06-29", "2026-07-12"),
        league_event("2026-07-25", "Playoffs"),
        league_event("2026-08-01", "Quali-Turnier"),
        league_event("2026-08-02", "Relegation"),
        league_event("2026-09-12", "Set 7", "external"),
        md_event(2, 1, "2026-10-12", "2026-10-25"),
        md_event(2, 2, "2026-10-26", "2026-11-01"),
        md_event(2, 2, "2026-11-02", "2026-11-08"),
        md_event(2, 3, "2026-11-09", "2026-11-22"),
        league_event("2026-12-19", "Playoffs"),
    ], "generatedAt": GEN})

    # teams (today's)
    api_teams = []
    for k, (id, name, short, logo, scale, sort) in TEAMS.items():
        if id is None:
            continue
        api_teams.append({"id": id, "name": name, "short": short, "division": f"Division {division_of(2, k)}",
                          "logoSlug": logo, "logoScale": scale, "active": 1, "sortOrder": sort})
    api_teams.append({"id": 21, "name": "Demo 1", "short": "D1", "division": "Freundschaft", "logoSlug": None,
                      "logoScale": 1, "active": 1, "sortOrder": 999})
    write("/api/teams", api_teams)

    def brief(t, s):
        return {"name": tname(t), "short": TEAMS[t][2], "logoSlug": tlogo(t), "division": f"Division {division_of(s, t)}"}

    # players index (current season)
    index = []
    for t, ps in ROSTERS2.items():
        for slug, name in ps:
            index.append({"slug": slug, "name": name, "role": None, "imageUrl": IMAGES[slug],
                          "team": {k: v for k, v in brief(t, 2).items() if k != "division"}})
    index.sort(key=lambda p: p["slug"])
    write("/api/players/index", {"season": 2, "players": index})

    # player pages
    history = {}
    for s in (2, 1):
        for t, ps in ROSTERS[s].items():
            for slug, name in ps:
                history.setdefault(person(slug), []).append((s, t))
    slugs = set()
    for s in (1, 2):
        for ps in ROSTERS[s].values():
            slugs |= {slug for slug, _ in ps}
    for slug in sorted(slugs - MISSING_PAGES):
        name = next(n for s in (2, 1) for ps in ROSTERS[s].values() for sl, n in ps if sl == slug)
        seasons = history[person(slug)]
        if slug == "nova":
            seasons = [(1, "owls")]
        current = next((t for s, t in seasons if s == 2), None)
        write(f"/api/player/{slug}", {
            "slug": slug, "playedDecks": [],
            "player": {"name": name, "nickname": NICKNAMES.get(slug), "discord": None, "imageUrl": IMAGES[slug],
                       "role": None},
            "currentTeam": brief(current, 2) if current else None,
            "teamHistory": [{"season": s, "team": brief(t, s), "role": None, "isCurrent": s == 2}
                            for s, t in seasons],
            "generatedAt": GEN})

    # team pages (current season)
    captains = {"owls": "Owl Nova", "foxes": "Vixen", "turtles": "Shelly", "elks": "Moose",
                "wolves": "Lupa", "geese": "Honk", "ferrets": "Frost"}
    for t, ps in ROSTERS2.items():
        cap = captains.get(t)
        cap_slug = next((sl for sl, n in ps if n == cap), None)
        write(f"/api/public/team/{tslug(t)}", {
            "team": dict(brief(t, 2), slug=tslug(t)), "season": 2,
            "captain": {"name": cap, "imageUrl": IMAGES[cap_slug]} if cap else None,
            "players": [{"slug": sl, "name": n, "role": None, "imageUrl": IMAGES[sl]} for sl, n in ps],
            "socials": SOCIALS.get(t, {"homepage": None, "instagram": None, "twitch": None, "youtube": None, "twitter": None}),
            "generatedAt": GEN})

    write_file("/team-logo/owls", PNG)
    write_file("/player-image/7", PNG)

    write("/api/public/streamers", {"streamers": [
        dict(s, photoUrl=f"/streamer-photo/{s['id']}", streams=n, ltdStreams=n) for s, n in STREAMERS]})
    for s, _ in STREAMERS:
        write_file(f"/streamer-photo/{s['id']}", PNG)
    write("/api/public/streams", {"streams": [stream_entry(*s) for s in STREAMS]})

    write("/api/public/tournament-current", {
        "tournament": {"id": 4, "name": "Qualifikation S2", "slug": "qualifikation-s2", "status": "complete",
                       "currentRound": len(QUALI_ROUNDS), "roundsTotal": len(QUALI_ROUNDS), "gamesPerMatch": 6,
                       "publicVisible": True, "timerEndsAt": epoch_ms(QUALI_TIMER_ENDS), "decksPublished": True},
        "standings": quali_standings(),
        "rounds": [{"round": n, "status": "complete", "pairings": [quali_pairing(p) for p in ps]}
                   for n, ps in QUALI_ROUNDS.items()],
        "generatedAt": GEN})

main()
