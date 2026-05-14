"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect } from "react";
import { useMe } from "@/lib/hooks";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";

const NAV = [
  { href: "/overview", label: "Overview" },
  { href: "/api-keys", label: "API Keys" },
  { href: "/usage", label: "Usage" },
  { href: "/topup", label: "Topup" },
  { href: "/billing", label: "Billing" },
  { href: "/referral", label: "Referral" },
  { href: "/settings", label: "Settings" },
];

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { data: me, isLoading } = useMe();

  useEffect(() => {
    if (!isLoading && me === null) {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [isLoading, me, router, pathname]);

  if (isLoading || !me) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-muted-foreground">
        Loading...
      </div>
    );
  }

  return (
    <div className="flex min-h-screen">
      <aside className="hidden w-56 shrink-0 border-r p-4 sm:block">
        <Link href="/overview" className="block px-2 pb-4 text-base font-semibold tracking-tight">
          AI Gateway
        </Link>
        <nav className="space-y-1">
          {NAV.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className={cn(
                "block rounded-md px-3 py-2 text-sm transition-colors hover:bg-accent hover:text-accent-foreground",
                pathname?.startsWith(item.href) && "bg-accent text-accent-foreground"
              )}
            >
              {item.label}
            </Link>
          ))}
          {me.role === "admin" && (
            <Link
              href="/admin"
              className={cn(
                "mt-4 block rounded-md px-3 py-2 text-sm font-medium",
                pathname?.startsWith("/admin")
                  ? "bg-accent text-accent-foreground"
                  : "text-muted-foreground hover:bg-accent hover:text-accent-foreground"
              )}
            >
              Admin
            </Link>
          )}
        </nav>
      </aside>

      <div className="flex flex-1 flex-col">
        <header className="flex h-14 items-center justify-between border-b px-6">
          <span className="text-sm text-muted-foreground">
            {me.name ?? me.email}
            {!me.email_verified && (
              <span className="ml-2 rounded-md bg-yellow-100 px-2 py-0.5 text-xs text-yellow-800">
                belum verifikasi
              </span>
            )}
          </span>
          <Button
            variant="ghost"
            size="sm"
            onClick={async () => {
              try {
                await api("/auth/logout", { method: "POST" });
              } catch {
                /* ignore */
              }
              router.push("/login");
            }}
          >
            Sign out
          </Button>
        </header>
        <main className="flex-1 bg-muted/30">{children}</main>
      </div>
    </div>
  );
}
