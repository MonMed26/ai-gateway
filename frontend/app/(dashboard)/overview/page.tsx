"use client";

import Link from "next/link";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { useMe, useWallet } from "@/lib/hooks";
import { microToIDR } from "@/lib/utils";

export default function OverviewPage() {
  const { data: me } = useMe();
  const { data: wallet, isLoading } = useWallet();

  const referralLink =
    typeof window !== "undefined" && me?.referral_code
      ? `${window.location.origin}/?ref=${me.referral_code}`
      : "";

  return (
    <div className="mx-auto max-w-5xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Overview</h1>
      <p className="mt-1 text-sm text-muted-foreground">
        Halo {me?.name ?? me?.email}, ini ringkasan akun kamu.
      </p>

      <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <Card>
          <CardHeader>
            <CardDescription>Saldo</CardDescription>
            <CardTitle>{isLoading ? "—" : microToIDR(wallet?.balance_micro ?? 0)}</CardTitle>
          </CardHeader>
          <CardContent>
            <Button asChild size="sm">
              <Link href="/topup">Topup</Link>
            </Button>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Bonus saldo</CardDescription>
            <CardTitle>{isLoading ? "—" : microToIDR(wallet?.bonus_balance_micro ?? 0)}</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-xs text-muted-foreground">
              Dari promo & referral. Tidak bisa di-withdraw, tapi bisa dipakai untuk request.
            </p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>On hold</CardDescription>
            <CardTitle>{isLoading ? "—" : microToIDR(wallet?.hold_micro ?? 0)}</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-xs text-muted-foreground">
              Saldo di-reserve sementara untuk request yang sedang berjalan.
            </p>
          </CardContent>
        </Card>
      </div>

      {me?.referral_code && (
        <Card className="mt-6">
          <CardHeader>
            <CardTitle>Link referral</CardTitle>
            <CardDescription>
              Bagikan link ini. Kamu dapat komisi saat orang yang kamu undang topup pertama kali.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex items-center gap-2">
            <input
              readOnly
              className="flex-1 rounded-md border bg-background px-3 py-2 text-sm"
              value={referralLink}
              onFocus={(e) => e.currentTarget.select()}
            />
            <Button
              size="sm"
              variant="outline"
              onClick={() => navigator.clipboard.writeText(referralLink)}
            >
              Copy
            </Button>
          </CardContent>
        </Card>
      )}
    </div>
  );
}
