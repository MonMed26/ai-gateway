# Frontend — Next.js 15

```bash
npm install
npm run dev          # http://localhost:3000
```

The dashboard proxies `/api/*` to the Go backend (set `NEXT_PUBLIC_API_URL` in `.env.local`).

## Add shadcn primitives

This repo already includes a few primitives in `components/ui/`. To add more:

```bash
npx shadcn@latest add table dialog dropdown-menu select tabs badge
```

(Components.json is preconfigured: `style: new-york`, `baseColor: neutral`.)
