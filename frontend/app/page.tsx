import Link from "next/link";
import { Button } from "@/components/ui/button";

export default function LandingPage() {
  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-6">
          <Link href="/" className="font-semibold tracking-tight">
            AI Gateway
          </Link>
          <nav className="flex items-center gap-2">
            <Button asChild variant="ghost" size="sm">
              <Link href="/login">Sign in</Link>
            </Button>
            <Button asChild size="sm">
              <Link href="/register">Get started</Link>
            </Button>
          </nav>
        </div>
      </header>

      <main className="flex-1">
        <section className="mx-auto max-w-6xl px-6 py-24 text-center">
          <p className="mb-3 text-xs font-medium uppercase tracking-widest text-muted-foreground">
            Indonesian-friendly LLM gateway
          </p>
          <h1 className="mx-auto max-w-3xl text-4xl font-semibold tracking-tight sm:text-5xl">
            One API for OpenAI, Anthropic, Gemini, and more — pay in IDR.
          </h1>
          <p className="mx-auto mt-5 max-w-2xl text-balance text-muted-foreground">
            Drop-in OpenAI- and Anthropic-compatible endpoints. Top up your wallet via local
            payment channels, get accurate per-token billing in Rupiah, and switch providers
            without changing a line of code.
          </p>
          <div className="mt-8 flex justify-center gap-3">
            <Button asChild size="lg">
              <Link href="/register">Create account</Link>
            </Button>
            <Button asChild size="lg" variant="outline">
              <Link href="/login">Sign in</Link>
            </Button>
          </div>
        </section>

        <section className="mx-auto grid max-w-6xl gap-6 px-6 pb-24 sm:grid-cols-3">
          <FeatureCard
            title="Drop-in compatibility"
            body="Use the OpenAI or Anthropic SDK — just change base URL and API key. Streaming included."
          />
          <FeatureCard
            title="IDR wallet"
            body="Pre-paid Rupiah wallet with topup via QRIS, BCA VA, DANA, OVO, ShopeePay, and more."
          />
          <FeatureCard
            title="Token-accurate billing"
            body="Real usage from each provider, marked up transparently. See every request in your dashboard."
          />
        </section>
      </main>

      <footer className="border-t">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-3 px-6 py-6 text-xs text-muted-foreground sm:flex-row">
          <span>© {new Date().getFullYear()} AI Gateway</span>
          <div className="flex gap-4">
            <Link href="/login">Sign in</Link>
            <Link href="/register">Register</Link>
          </div>
        </div>
      </footer>
    </div>
  );
}

function FeatureCard({ title, body }: { title: string; body: string }) {
  return (
    <div className="rounded-xl border p-6">
      <h3 className="font-medium">{title}</h3>
      <p className="mt-2 text-sm text-muted-foreground">{body}</p>
    </div>
  );
}
