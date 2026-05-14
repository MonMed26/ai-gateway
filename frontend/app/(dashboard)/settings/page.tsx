"use client";

import { useMe } from "@/lib/hooks";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

export default function SettingsPage() {
  const { data: me } = useMe();
  return (
    <div className="mx-auto max-w-3xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Settings</h1>
      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Profil</CardTitle>
          <CardDescription>Informasi akun.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-2 text-sm">
          <div>
            <span className="text-muted-foreground">Nama: </span>
            {me?.name ?? "—"}
          </div>
          <div>
            <span className="text-muted-foreground">Email: </span>
            {me?.email}
            {me?.email_verified ? (
              <span className="ml-2 text-xs text-emerald-700">terverifikasi</span>
            ) : (
              <span className="ml-2 text-xs text-yellow-800">belum verifikasi</span>
            )}
          </div>
          <div>
            <span className="text-muted-foreground">Role: </span>
            {me?.role}
          </div>
          <div>
            <span className="text-muted-foreground">Referral code: </span>
            <code>{me?.referral_code ?? "—"}</code>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
