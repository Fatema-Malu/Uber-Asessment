# AI use

## Tools

| Tool | Used for |
|---|---|
| **Claude Code** (desktop app; Claude Sonnet and Opus models) | Reading the brief and turning it into a plan, probing the data APIs, writing the Go backend, SQL, React frontend, tests and docs, and running builds and tests in the terminal. |

I worked with Claude Code as a pair programmer: I set the product direction and
constraints, it proposed and wrote code, and I reviewed, redirected and
verified the results by running them.

## Suggestions I accepted

- **The product framing:** "pre-position drivers where weather will push demand
  above normal". It uses both required sources for a real decision, and has
  an honest *hold* state for most hours.
- **Learning the weather effect from data** (Open-Meteo historical archive
  joined to trips in SQL) instead of a hard-coded multiplier. More work, but
  defensible in review.
- **Densifying the hourly calendar** in SQL (`CROSS JOIN` + `LEFT JOIN` +
  `COALESCE 0`), so missing hours count as zero trips, and **ranking by
  absolute extra trips** rather than percent.
- **Shrinking sparse areas' lift toward the city lift**, a simple empirical-Bayes
  blend, and showing sample counts so uncertainty is visible.
- **A pure `Decide` function** separated from I/O, which made the business
  rules easy to test.
- **Explicit degraded states** for the weather API (live, cached, unavailable)
  rather than silently falling back.

## Suggestions I rejected or substantially changed

- **Database: SQLite → Postgres.** The first plan used SQLite for a zero-setup
  run. I switched to Postgres (Neon) so the analytics could use
  `percentile_cont` and window functions properly, and kept a one-command path
  for reviewers through `docker compose`.
- **Code structure.** The first version of the decision engine was one long
  file with repeated caching code and an inline string hack in the UI (a regex
  stripping "Stand down if" off a backend sentence). I asked for clean,
  non-redundant, modular code. The engine was split into types, decision,
  explanation and evidence files; caching became one generic `memo` type; the
  backend now returns a sentence fragment so the UI needs no string surgery;
  and the frontend became small reusable components (`Panel`, `Badge`, `Stat`,
  `BulletList`) composed by feature components.
- **Dataset.** The brief suggests the 2018–2022 TNP dataset. Probing showed it
  ends in December 2022, and a newer City dataset (`6dvr-xwnh`, 2025 onward)
  runs to October 2026. We used the newer one so "normal" reflects current
  demand.

## How I reviewed and validated AI output

- **Ran everything.** Every API was probed live before code depended on it, and
  every component was built, vetted (`go vet`, `tsc`) and exercised in the
  browser.
- **Hand-computed SQL fixture.** The SQL test's expected numbers (medians,
  ratios, shrunk lift, the zero-filled 10th percentile) were worked out by hand
  in the test's comment and checked against real Postgres, not against the
  query's own output.
- **Spot-checked data** against the source (row counts per week, totals) and
  sanity-checked the learned weather effects for direction and size.
- **Read the code for edge cases.** Review caught, for example, an index into
  an empty slice in the dry-weather branch of the first engine draft.

## Incorrect assumptions and risks the tools introduced

- **A SoQL function that doesn't exist.** The first aggregation query used
  `date_trunc_ymdh`; Socrata rejected it, and it was rewritten with
  `date_trunc_ymd` + `date_extract_hh`.
- **Underestimated API cost.** Aggregating a week from the old dataset timed
  out after 3 minutes. The fetch tool now goes week by week with retries and
  fails loudly if any week is missing, rather than silently leaving a gap that
  would bias baselines.
- **Time zones.** Postgres `TIMESTAMP` values come back as UTC-labelled wall
  times. Left alone they would display five or six hours off, so they are
  re-labelled as Chicago time in one place (`engine.wallClock`).
- **Secrets.** The database URL was provided in chat; it lives only in the
  git-ignored `.env`, and the repo ships `.env.example` with placeholders.

## Most technically challenging parts

1. **Getting usable history out of a huge public dataset** without downloading
   raw trips: server-side aggregation, week-sized windows, concurrency,
   retries and a committed, offline seed.
2. **Making the weather effect statistically honest with modest data:**
   comparing each wet hour with its own dry normal, restricting to nearby
   hours, and shrinking sparse areas toward the city effect.
3. **Turning uncertainty into product:** confidence penalties that each carry a
   readable reason, a stand-down trigger, and degraded states that change what
   the app is willing to recommend.
