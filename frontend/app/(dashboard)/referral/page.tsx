"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { useMe } from "@/lib/hooks";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { toast } from "sonner";
import { formatIDR } from "@/lib/utils";

interface ReferralInfo {
  referral_code: string | null;
  referral_count: number;
  paid_events: number;
  reward_total_idr: number;
  config?: {
    enabled: boolean;
    reward_mode: string;
    reward_percent: number;
    reward_flat_idr: number;
    min_qualifying_topup_idr: number;
    referee_signup_bonus_idr: number;
  };
}

interface ReferralEvent {
  id: string;
  referee_id: string;
  event_kind: string;
  reward_idr: number;
  status: string;
  created_at: string;
}

export default function ReferralPage() {
  const { data: me } = useMe();
  const info = useQuery({
    queryKey: ["referral"],
    queryFn: () => api<ReferralInfo>("/referral"),
  });
  const events = useQuery({
    queryKey: ["referral-events"],
    queryFn: () => api<{ events: ReferralEvent[] }>("/referral/events"),
  });

  const link =
    typeof window !== "undefined" && me?.referral_code
      ? `${window.location.origin}/?ref=${me.referral_code}`
      : "";

  return (
    <div className="mx-auto max-w-4xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Referral</h1>
      <p className="mt-1 text-sm text-muted-foreground">
        Bagikan link kamu, dapat komisi saat orang yang kamu undang topup pertama kali.
      </p>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Link kamu</CardTitle>
          <CardDescription>
            Kode kamu: <code>{me?.referral_code ?? "—"}</code>
          </CardDescription>
        </CardHeader>
        <CardContent className="flex items-center gap-2">
          <input
            readOnly
            className="flex-1 rounded-md border bg-background px-3 py-2 text-sm"
            value={link}
            onFocus={(e) => e.currentTarget.select()}
          />
          <Button
            variant="outline"
            onClick={() => {
              navigator.clipboard.writeText(link);
              toast.success("Disalin");
            }}
          >
            Copy
          </Button>
        </CardContent>
      </Card>

      <div className="mt-6 grid gap-4 sm:grid-cols-3">
        <Card>
          <CardHeader>
            <CardDescription>Referral aktif</CardDescription>
            <CardTitle>{info.data?.referral_count ?? "—"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Reward dibayar</CardDescription>
            <CardTitle>{info.data?.paid_events ?? "—"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Total reward</CardDescription>
            <CardTitle>{formatIDR(info.data?.reward_total_idr ?? 0)}</CardTitle>
          </CardHeader>
        </Card>
      </div>

      {info.data?.config && (
        <Card className="mt-6">
          <CardHeader>
            <CardTitle>Skema reward saat ini</CardTitle>
            <CardDescription>
              {info.data.config.reward_mode === "first_topup_percent" &&
                `${info.data.config.reward_percent}% dari topup pertama referee (min Rp ${info.data.config.min_qualifying_topup_idr.toLocaleString()})`}
              {info.data.config.reward_mode === "flat_on_signup" &&
                `Rp ${info.data.config.reward_flat_idr.toLocaleString()} flat saat referee daftar`}
              {info.data.config.reward_mode === "lifetime_spend_percent" &&
                `${info.data.config.reward_percent}% dari setiap usage referee`}
              {info.data.config.referee_signup_bonus_idr > 0 && (
                <span className="ml-1 text-emerald-700">
                  · Referee dapat Rp {info.data.config.referee_signup_bonus_idr.toLocaleString()}
                </span>
              )}
            </CardDescription>
          </CardHeader>
        </Card>
      )}

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Riwayat reward</CardTitle>
        </CardHeader>
        <CardContent>
          {events.isLoading ? (
            <p className="text-sm text-muted-foreground">Loading...</p>
          ) : !events.data?.events?.length ? (
            <p className="text-sm text-muted-foreground">Belum ada reward.</p>
          ) : (
            <table className="w-full text-sm">
              <thead className="text-left text-muted-foreground">
                <tr>
                  <th className="py-2">Tanggal</th>
                  <th>Event</th>
                  <th className="text-right">Reward</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {events.data.events.map((e) => (
                  <tr key={e.id} className="border-t">
                    <td className="py-2">{new Date(e.created_at).toLocaleString()}</td>
                    <td>{e.event_kind}</td>
                    <td className="text-right">{formatIDR(e.reward_idr)}</td>
                    <td>{e.status}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
