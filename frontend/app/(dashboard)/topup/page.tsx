"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { toast } from "sonner";
import { api, ApiError } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { formatIDR } from "@/lib/utils";

interface Channel {
  code: string;
  name: string;
  type: string;
  type_label: string;
  fee?: { display: string };
}
interface ChannelsResponse {
  channels: { va: Channel[]; ewallet: Channel[]; qris: Channel[] };
}

const schema = z.object({
  amount: z.coerce.number().int().min(10000, "Minimal Rp 10.000").max(10000000, "Maksimal Rp 10.000.000"),
  channel_code: z.string().min(1, "Pilih metode pembayaran"),
  promo_code: z.string().optional(),
});
type FormValues = z.infer<typeof schema>;

export default function TopupPage() {
  const channels = useQuery({
    queryKey: ["topup-channels"],
    queryFn: () => api<ChannelsResponse>("/topup/channels"),
  });

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { amount: 50000, channel_code: "", promo_code: "" },
  });

  const [bonusPreview, setBonusPreview] = useState<number | null>(null);
  const watchPromo = form.watch("promo_code");
  const watchAmount = form.watch("amount");

  useEffect(() => {
    setBonusPreview(null);
  }, [watchPromo, watchAmount]);

  const validatePromo = useMutation({
    mutationFn: (v: { code: string; amount: number }) =>
      api<{ bonus_amount_idr: number }>("/promo/validate", { method: "POST", body: v }),
    onSuccess: (d) => {
      setBonusPreview(d.bonus_amount_idr);
      toast.success(`Bonus ${formatIDR(d.bonus_amount_idr)}`);
    },
    onError: (err: unknown) => {
      setBonusPreview(null);
      toast.error(err instanceof ApiError ? err.message : "Promo tidak valid");
    },
  });

  const create = useMutation({
    mutationFn: (v: FormValues) =>
      api<{ id: string; pay_url: string }>("/topup", { method: "POST", body: v }),
    onSuccess: (data) => {
      window.location.href = data.pay_url;
    },
    onError: (err: unknown) => {
      toast.error(err instanceof ApiError ? err.message : "Gagal membuat topup");
    },
  });

  const allChannels: Channel[] = channels.data
    ? [
        ...(channels.data.channels.va ?? []),
        ...(channels.data.channels.ewallet ?? []),
        ...(channels.data.channels.qris ?? []),
      ]
    : [];

  return (
    <div className="mx-auto max-w-2xl px-6 py-10">
      <h1 className="text-2xl font-semibold tracking-tight">Topup</h1>
      <p className="mt-1 text-sm text-muted-foreground">
        Tambah saldo IDR. Setelah berhasil bayar, saldo otomatis bertambah.
      </p>

      <Card className="mt-6">
        <CardHeader>
          <CardTitle>Buat topup</CardTitle>
          <CardDescription>Pilih nominal dan metode pembayaran.</CardDescription>
        </CardHeader>
        <CardContent>
          <form
            onSubmit={form.handleSubmit((v) => create.mutate(v))}
            className="space-y-4"
          >
            <div className="space-y-2">
              <Label htmlFor="amount">Nominal (IDR)</Label>
              <Input id="amount" type="number" min={10000} {...form.register("amount")} />
              {form.formState.errors.amount && (
                <p className="text-xs text-destructive">{form.formState.errors.amount.message}</p>
              )}
            </div>

            <div className="space-y-2">
              <Label htmlFor="channel_code">Metode pembayaran</Label>
              <select
                id="channel_code"
                className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-sm"
                {...form.register("channel_code")}
              >
                <option value="">— Pilih —</option>
                {channels.isLoading && <option>Loading channels...</option>}
                {allChannels.map((ch) => (
                  <option key={ch.code} value={ch.code}>
                    {ch.name} {ch.fee?.display ? `(${ch.fee.display})` : ""}
                  </option>
                ))}
              </select>
              {form.formState.errors.channel_code && (
                <p className="text-xs text-destructive">
                  {form.formState.errors.channel_code.message}
                </p>
              )}
            </div>

            <div className="space-y-2">
              <Label htmlFor="promo_code">
                Kode promo <span className="text-muted-foreground">(opsional)</span>
              </Label>
              <div className="flex gap-2">
                <Input id="promo_code" {...form.register("promo_code")} placeholder="TOPUP10" />
                <Button
                  type="button"
                  variant="outline"
                  disabled={!watchPromo || !watchAmount}
                  onClick={() =>
                    validatePromo.mutate({ code: watchPromo!, amount: Number(watchAmount) })
                  }
                >
                  Cek
                </Button>
              </div>
              {bonusPreview !== null && (
                <p className="text-xs text-emerald-700">
                  Kamu akan dapat bonus {formatIDR(bonusPreview)}
                </p>
              )}
            </div>

            <Button type="submit" className="w-full" disabled={create.isPending}>
              {create.isPending ? "Membuat..." : "Lanjut bayar"}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
