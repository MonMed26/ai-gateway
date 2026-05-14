"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { microToIDR } from "@/lib/utils";

interface Rollup {
  req_count: number;
  in_tokens: number;
  out_tokens: number;
  cost_micro: number;
}

interface UsageLog {
  id: number;
  request_id: string;
  endpoint: string;
  model: string;
  provider: string;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  cost_user_idr: number;
  status_code: number;
  duration_ms: number;
  is_stream: boolean;
  created_at: string;
}

export default function UsagePage() {
  const rollup = useQuery({
    queryKey: ["usage-rollup"],
    queryFn: () => api<Rollup>("/usage"),
  });
  const logs = useQuery({
    queryKey: ["usage-logs"],
    queryFn: () => api<{ logs: UsageLog[] }>("/usage/logs"),
  });

  return (
    <div className="mx-auto max-w-6xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Usage</h1>
      <p className="mt-1 text-sm text-muted-foreground">30 hari terakhir.</p>

      <div className="mt-6 grid gap-4 sm:grid-cols-3">
        <Card>
          <CardHeader>
            <CardDescription>Request</CardDescription>
            <CardTitle>{rollup.data?.req_count ?? "—"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Input / Output tokens</CardDescription>
            <CardTitle>
              {(rollup.data?.in_tokens ?? 0).toLocaleString()} /{" "}
              {(rollup.data?.out_tokens ?? 0).toLocaleString()}
            </CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Total biaya</CardDescription>
            <CardTitle>{microToIDR(rollup.data?.cost_micro ?? 0)}</CardTitle>
          </CardHeader>
        </Card>
      </div>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Riwayat request</CardTitle>
        </CardHeader>
        <CardContent>
          {logs.isLoading ? (
            <p className="text-sm text-muted-foreground">Loading...</p>
          ) : !logs.data?.logs?.length ? (
            <p className="text-sm text-muted-foreground">Belum ada request.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="text-left text-muted-foreground">
                  <tr>
                    <th className="py-2">Waktu</th>
                    <th>Model</th>
                    <th>Provider</th>
                    <th className="text-right">In</th>
                    <th className="text-right">Out</th>
                    <th className="text-right">Biaya</th>
                    <th>Status</th>
                    <th className="text-right">Latency</th>
                  </tr>
                </thead>
                <tbody>
                  {logs.data.logs.map((l) => (
                    <tr key={l.id} className="border-t">
                      <td className="py-2">{new Date(l.created_at).toLocaleString()}</td>
                      <td className="font-mono text-xs">{l.model}</td>
                      <td>{l.provider}</td>
                      <td className="text-right">{l.prompt_tokens}</td>
                      <td className="text-right">{l.completion_tokens}</td>
                      <td className="text-right">{microToIDR(l.cost_user_idr)}</td>
                      <td>{l.status_code}</td>
                      <td className="text-right">{l.duration_ms}ms</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
