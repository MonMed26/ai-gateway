"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { formatIDR } from "@/lib/utils";

interface TopupRow {
  id: string;
  reference_id: string;
  trx_id: string | null;
  amount_idr: number;
  bonus_amount_idr: number;
  channel_code: string;
  status: string;
  pay_url: string | null;
  paid_at: string | null;
  created_at: string;
}

const STATUS_COLORS: Record<string, string> = {
  pending: "bg-yellow-100 text-yellow-800",
  paid: "bg-emerald-100 text-emerald-800",
  expired: "bg-zinc-100 text-zinc-700",
  failed: "bg-red-100 text-red-800",
  cancelled: "bg-zinc-100 text-zinc-700",
};

export default function BillingPage() {
  const { data, isLoading } = useQuery({
    queryKey: ["topups"],
    queryFn: () => api<{ topups: TopupRow[] }>("/topup"),
  });

  return (
    <div className="mx-auto max-w-5xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Billing</h1>
      <p className="mt-1 text-sm text-muted-foreground">Riwayat topup dan pembayaran.</p>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Topup</CardTitle>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <p className="text-sm text-muted-foreground">Loading...</p>
          ) : !data?.topups?.length ? (
            <p className="text-sm text-muted-foreground">Belum ada topup.</p>
          ) : (
            <table className="w-full text-sm">
              <thead className="text-left text-muted-foreground">
                <tr>
                  <th className="py-2">Tanggal</th>
                  <th>Reference</th>
                  <th>Channel</th>
                  <th className="text-right">Nominal</th>
                  <th className="text-right">Bonus</th>
                  <th>Status</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {data.topups.map((t) => (
                  <tr key={t.id} className="border-t">
                    <td className="py-3">{new Date(t.created_at).toLocaleString()}</td>
                    <td className="font-mono text-xs">{t.reference_id}</td>
                    <td>{t.channel_code}</td>
                    <td className="text-right">{formatIDR(t.amount_idr)}</td>
                    <td className="text-right">
                      {t.bonus_amount_idr ? formatIDR(t.bonus_amount_idr) : "—"}
                    </td>
                    <td>
                      <span
                        className={`rounded px-2 py-0.5 text-xs ${
                          STATUS_COLORS[t.status] ?? "bg-zinc-100"
                        }`}
                      >
                        {t.status}
                      </span>
                    </td>
                    <td className="text-right">
                      {t.status === "pending" && t.pay_url && (
                        <a
                          className="text-xs text-primary underline"
                          href={t.pay_url}
                          target="_blank"
                          rel="noreferrer"
                        >
                          Bayar
                        </a>
                      )}
                    </td>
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
