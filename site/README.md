# llmpilot.dev — landing site

Static marketing site for llmpilot: the home page plus four small pages the
app and its emails link to (404, recovery, checkout confirmed, checkout
cancelled).

## Stack

- **Astro 7** — static output, no SSR adapter. Deploys to **Cloudflare Workers
  (Static Assets)** (`wrangler.jsonc` → `assets.directory: ./dist`).
- **Tailwind 4** via `@tailwindcss/vite`, bound to the tokens in
  `src/styles/global.css` (`@theme inline`). Most styling is plain scoped CSS
  in each `.astro` file.
- **React 19** for two small islands only (`client:visible`): the live price
  (`ProPricing`) and the copy-command chip (`CommandChip`).
- **@astrojs/sitemap** — `sitemap-index.xml` at build.

## Look

Warm paper (`#f7f5f1`), one typeface (Inter, self-hosted from `public/fonts`,
with its tailed lowercase l switched on so the name never reads "IImpilot"),
and a framed column drawn with hairlines: every band is a full-width
`<section class="band">` whose bottom rule crosses the viewport, with a centred
`.frame` carrying the left and right rules (`Band.astro`). Depth comes from
fills and hairlines; there are no shadows. Light only.

The two scenic photographs in `src/assets/` are original images made for
llmpilot; Astro resizes them to AVIF and WebP at build.

## Develop

```sh
pnpm install
pnpm dev        # http://localhost:4321 with HMR
pnpm build      # → dist/  (static)
pnpm preview    # serve the built dist/
```

`pnpm check` currently fails on an `@astrojs/language-server` + TypeScript 7
incompatibility (a tooling bug, not a code error); `astro build` type-checks
the pages it compiles.

The price shows its built-in fallback on localhost: the pricing API only
answers `https://llmpilot.dev`.

The social card (`public/og.jpg`, 1200×630) is a screenshot of
`scripts/og-card.html`; the comment at the top of that file says how.

## Deploy (Cloudflare Workers — Static Assets)

Live at **https://llmpilot.dev** (and `www`), served by the `llmpilot-site`
Worker (assets-only, `dist/`). The separate `llmpilot-api` Worker serves the
money API; this site only reads its public price quote. Deploy from a
maintainer's machine, not hosted CI:

```sh
pnpm build
wrangler deploy          # reads wrangler.jsonc → uploads dist/ as static assets
```

## Content laws (bind every edit)

- Every claim is something the shipped app does. No invented numbers, users,
  testimonials, logos or prices. Estimates carry "≈"; anything paid is marked
  as the autopilot, paid once.
- Product pictures show demo accounts only (kai, rin, mara, theo), never a
  real account, project name or money figure.
- Plain words. A stranger who uses Claude Code must understand each line
  without knowing llmpilot's vocabulary. Sentence case, no exclamation marks,
  "switched" not "rotated".
- The recovery page validates its token before showing it; the checkout pages
  never call the API. Restyle them freely, but keep their scripts as they are.
- No analytics, no third-party requests: fonts and images are served from this
  site.
