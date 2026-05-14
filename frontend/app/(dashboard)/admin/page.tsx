"use client";

import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import { useMe } from "@/lib/hooks";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { microToIDR, formatIDR } from "@/lib/utils";

interface Stats {
  active_users: number;
  topup_total_idr: number;
  usage_total_micro: number;
  requests_24h: number;
  referral_total_idr: number;
}

interface ReferralCfg {
  enabled: boolean;
  reward_mode: string;
  reward_percent: number;
  reward_flat_idr: number;
  min_qualifying_topup_idr: number;
  referee_signup_bonus_idr: number;
}

export default function AdminPage() {
  const router = useRouter();
  const { data: me, isLoading } = useMe();

  useEffect(() => {
    if (!isLoading && me && me.role !== "admin") {
      router.replace("/overview");
    }
  }, [isLoading, me, router]);

  const stats = useQuery({
    queryKey: ["admin-stats"],
    queryFn: () => api<Stats>("/admin/stats"),
    enabled: me?.role === "admin",
  });

  const refCfg = useQuery({
    queryKey: ["admin-referral"],
    queryFn: () => api<ReferralCfg>("/admin/referral"),
    enabled: me?.role === "admin",
  });

  const qc = useQueryClient();
  const updateRef = useMutation({
    mutationFn: (v: Partial<ReferralCfg>) =>
      api<ReferralCfg>("/admin/referral", { method: "PATCH", body: v }),
    onSuccess: () => {
      toast.success("Tersimpan");
      qc.invalidateQueries({ queryKey: ["admin-referral"] });
    },
    onError: (err: unknown) => toast.error(err instanceof ApiError ? err.message : "Gagal simpan"),
  });

  const promoForm = useForm({
    defaultValues: {
      code: "",
      kind: "topup_bonus",
      value_mode: "percent",
      value_num: 10,
      min_topup_idr: 10000,
      max_per_user: 1,
      enabled: true,
    },
  });
  const createPromo = useMutation({
    mutationFn: (v: Record<string, unknown>) =>
      api<{ id: string }>("/admin/promo-codes", { method: "POST", body: v }),
    onSuccess: () => {
      toast.success("Promo dibuat");
      promoForm.reset();
    },
    onError: (err: unknown) => toast.error(err instanceof ApiError ? err.message : "Gagal"),
  });

  if (me?.role !== "admin") return null;

  return (
    <div className="mx-auto max-w-5xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Admin</h1>

      <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <Card>
          <CardHeader>
            <CardDescription>Active users</CardDescription>
            <CardTitle>{stats.data?.active_users ?? "—"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Topup terbayar</CardDescription>
            <CardTitle>{formatIDR(stats.data?.topup_total_idr ?? 0)}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Usage charged</CardDescription>
            <CardTitle>{microToIDR(stats.data?.usage_total_micro ?? 0)}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Request 24 jam</CardDescription>
            <CardTitle>{stats.data?.requests_24h ?? "—"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader>
            <CardDescription>Referral expense</CardDescription>
            <CardTitle>{formatIDR(stats.data?.referral_total_idr ?? 0)}</CardTitle>
          </CardHeader>
        </Card>
      </div>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Referral config</CardTitle>
          <CardDescription>Default: first_topup_percent 10% capped Rp 25.000.</CardDescription>
        </CardHeader>
        <CardContent>
          {refCfg.data && (
            <form
              className="grid gap-4 sm:grid-cols-2"
              onSubmit={(e) => {
                e.preventDefault();
                const fd = new FormData(e.currentTarget);
                updateRef.mutate({
                  enabled: fd.get("enabled") === "on",
                  reward_mode: String(fd.get("reward_mode")),
                  reward_percent: Number(fd.get("reward_percent")),
                  reward_flat_idr: Number(fd.get("reward_flat_idr")),
                  min_qualifying_topup_idr: Number(fd.get("min_qualifying_topup_idr")),
                  referee_signup_bonus_idr: Number(fd.get("referee_signup_bonus_idr")),
                });
              }}
            >
              <div className="space-y-2">
                <Label>Reward mode</Label>
                <select
                  name="reward_mode"
                  defaultValue={refCfg.data.reward_mode}
                  className="flex h-9 w-full rounded-md border bg-transparent px-3 text-sm"
                >
                  <option value="first_topup_percent">first_topup_percent</option>
                  <option value="flat_on_signup">flat_on_signup</option>
                  <option value="lifetime_spend_percent">lifetime_spend_percent</option>
                </select>
              </div>
              <div className="space-y-2">
                <Label>Reward percent</Label>
                <Input name="reward_percent" type="number" step="0.01" defaultValue={refCfg.data.reward_percent} />
              </div>
              <div className="space-y-2">
                <Label>Reward flat (IDR)</Label>
                <Input name="reward_flat_idr" type="number" defaultValue={refCfg.data.reward_flat_idr} />
              </div>
              <div className="space-y-2">
                <Label>Min qualifying topup (IDR)</Label>
                <Input name="min_qualifying_topup_idr" type="number" defaultValue={refCfg.data.min_qualifying_topup_idr} />
              </div>
              <div className="space-y-2">
                <Label>Referee signup bonus (IDR)</Label>
                <Input name="referee_signup_bonus_idr" type="number" defaultValue={refCfg.data.referee_signup_bonus_idr} />
              </div>
              <div className="flex items-end gap-2">
                <input type="checkbox" name="enabled" defaultChecked={refCfg.data.enabled} className="size-4" />
                <span className="text-sm">enabled</span>
              </div>
              <div className="sm:col-span-2">
                <Button type="submit" disabled={updateRef.isPending}>
                  Simpan
                </Button>
              </div>
            </form>
          )}
        </CardContent>
      </Card>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Buat promo code</CardTitle>
        </CardHeader>
        <CardContent>
          <form
            className="grid gap-4 sm:grid-cols-2"
            onSubmit={promoForm.handleSubmit((v) => createPromo.mutate(v as never))}
          >
            <div className="space-y-2">
              <Label>Code</Label>
              <Input {...promoForm.register("code")} placeholder="TOPUP10" />
            </div>
            <div className="space-y-2">
              <Label>Kind</Label>
              <select
                {...promoForm.register("kind")}
                className="flex h-9 w-full rounded-md border bg-transparent px-3 text-sm"
              >
                <option value="topup_bonus">topup_bonus</option>
                <option value="signup_credit">signup_credit</option>
              </select>
            </div>
            <div className="space-y-2">
              <Label>Value mode</Label>
              <select
                {...promoForm.register("value_mode")}
                className="flex h-9 w-full rounded-md border bg-transparent px-3 text-sm"
              >
                <option value="percent">percent</option>
                <option value="flat">flat (IDR)</option>
              </select>
            </div>
            <div className="space-y-2">
              <Label>Value</Label>
              <Input type="number" step="0.01" {...promoForm.register("value_num", { valueAsNumber: true })} />
            </div>
            <div className="space-y-2">
              <Label>Min topup IDR</Label>
              <Input type="number" {...promoForm.register("min_topup_idr", { valueAsNumber: true })} />
            </div>
            <div className="space-y-2">
              <Label>Max per user</Label>
              <Input type="number" {...promoForm.register("max_per_user", { valueAsNumber: true })} />
            </div>
            <div className="sm:col-span-2">
              <Button type="submit" disabled={createPromo.isPending}>
                Buat
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
