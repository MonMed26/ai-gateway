"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

interface APIKeyRow {
  id: string;
  name: string;
  prefix: string;
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
}

interface CreateResponse {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  secret: string;
}

const schema = z.object({ name: z.string().min(1, "Nama wajib diisi") });

export default function APIKeysPage() {
  const qc = useQueryClient();
  const [revealed, setRevealed] = useState<CreateResponse | null>(null);

  const form = useForm({
    resolver: zodResolver(schema),
    defaultValues: { name: "" },
  });

  const list = useQuery({
    queryKey: ["api-keys"],
    queryFn: () => api<{ keys: APIKeyRow[] }>("/api-keys"),
  });

  const create = useMutation({
    mutationFn: (v: { name: string }) =>
      api<CreateResponse>("/api-keys", { method: "POST", body: v }),
    onSuccess: (data) => {
      setRevealed(data);
      form.reset();
      qc.invalidateQueries({ queryKey: ["api-keys"] });
      toast.success("API key dibuat");
    },
    onError: (err: unknown) => {
      const msg = err instanceof ApiError ? err.message : "Gagal membuat key";
      toast.error(msg);
    },
  });

  const revoke = useMutation({
    mutationFn: (id: string) => api(`/api-keys/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["api-keys"] });
      toast.success("Key di-revoke");
    },
  });

  return (
    <div className="mx-auto max-w-5xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">API Keys</h1>
      <p className="mt-1 text-sm text-muted-foreground">
        Pakai key ini sebagai Bearer token saat memanggil <code>/v1/*</code> atau{" "}
        <code>/v1/messages</code>.
      </p>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Buat key baru</CardTitle>
          <CardDescription>
            Beri nama yang membantu kamu mengingat tempat key dipakai (misal: production-app).
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={form.handleSubmit((v) => create.mutate(v))}
            className="flex flex-col gap-3 sm:flex-row sm:items-end"
          >
            <div className="flex-1 space-y-2">
              <Label htmlFor="name">Nama</Label>
              <Input id="name" {...form.register("name")} placeholder="production-app" />
            </div>
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? "Membuat..." : "Buat key"}
            </Button>
          </form>

          {revealed && (
            <div className="mt-4 rounded-md border border-yellow-300 bg-yellow-50 p-4 text-sm">
              <p className="font-medium text-yellow-900">
                Simpan key ini sekarang — hanya akan ditampilkan satu kali:
              </p>
              <div className="mt-2 flex items-center gap-2">
                <code className="flex-1 break-all rounded bg-white px-2 py-1 text-xs">
                  {revealed.secret}
                </code>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    navigator.clipboard.writeText(revealed.secret);
                    toast.success("Disalin");
                  }}
                >
                  Copy
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setRevealed(null)}>
                  Tutup
                </Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Daftar key</CardTitle>
        </CardHeader>
        <CardContent>
          {list.isLoading ? (
            <p className="text-sm text-muted-foreground">Loading...</p>
          ) : !list.data?.keys?.length ? (
            <p className="text-sm text-muted-foreground">Belum ada key.</p>
          ) : (
            <table className="w-full text-sm">
              <thead className="text-left text-muted-foreground">
                <tr>
                  <th className="py-2">Nama</th>
                  <th>Prefix</th>
                  <th>Dibuat</th>
                  <th>Status</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {list.data.keys.map((k) => (
                  <tr key={k.id} className="border-t">
                    <td className="py-3">{k.name}</td>
                    <td>
                      <code className="rounded bg-muted px-1.5 py-0.5 text-xs">{k.prefix}…</code>
                    </td>
                    <td>{new Date(k.created_at).toLocaleDateString()}</td>
                    <td>
                      {k.revoked_at ? (
                        <span className="text-xs text-destructive">revoked</span>
                      ) : (
                        <span className="text-xs text-emerald-600">active</span>
                      )}
                    </td>
                    <td className="text-right">
                      {!k.revoked_at && (
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            if (confirm("Yakin revoke key ini?")) revoke.mutate(k.id);
                          }}
                        >
                          Revoke
                        </Button>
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
