"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { useMutation } from "@tanstack/react-query";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { api, ApiError } from "@/lib/api";

const schema = z.object({
  name: z.string().min(2, "Nama minimal 2 karakter"),
  email: z.string().email("Email tidak valid"),
  password: z.string().min(8, "Password minimal 8 karakter"),
  promo_code: z.string().optional(),
});

type FormValues = z.infer<typeof schema>;

function RegisterForm() {
  const router = useRouter();
  const sp = useSearchParams();

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { name: "", email: "", password: "", promo_code: "" },
  });

  // Persist ?ref=xxx into a cookie (30 days) so the backend can attribute on submit.
  useEffect(() => {
    const ref = sp.get("ref");
    if (ref) {
      const maxAge = 30 * 24 * 3600;
      document.cookie = `ref_code=${encodeURIComponent(ref)}; path=/; max-age=${maxAge}; samesite=lax`;
    }
  }, [sp]);

  const mutation = useMutation({
    mutationFn: (v: FormValues) => api("/auth/register", { method: "POST", body: v }),
    onSuccess: () => {
      toast.success("Akun berhasil dibuat. Cek email untuk verifikasi.");
      router.push("/login");
    },
    onError: (err: unknown) => {
      const msg = err instanceof ApiError ? err.message : "Gagal mendaftar";
      toast.error(msg);
    },
  });

  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
      noValidate
    >
      <div className="space-y-2">
        <Label htmlFor="name">Nama</Label>
        <Input id="name" autoComplete="name" {...form.register("name")} />
        {form.formState.errors.name && (
          <p className="text-xs text-destructive">{form.formState.errors.name.message}</p>
        )}
      </div>
      <div className="space-y-2">
        <Label htmlFor="email">Email</Label>
        <Input id="email" type="email" autoComplete="email" {...form.register("email")} />
        {form.formState.errors.email && (
          <p className="text-xs text-destructive">{form.formState.errors.email.message}</p>
        )}
      </div>
      <div className="space-y-2">
        <Label htmlFor="password">Password</Label>
        <Input
          id="password"
          type="password"
          autoComplete="new-password"
          {...form.register("password")}
        />
        {form.formState.errors.password && (
          <p className="text-xs text-destructive">{form.formState.errors.password.message}</p>
        )}
      </div>
      <div className="space-y-2">
        <Label htmlFor="promo_code">
          Kode promo <span className="text-muted-foreground">(opsional)</span>
        </Label>
        <Input id="promo_code" {...form.register("promo_code")} />
      </div>
      <Button type="submit" className="w-full" disabled={mutation.isPending}>
        {mutation.isPending ? "Mendaftar..." : "Daftar"}
      </Button>
    </form>
  );
}

export default function RegisterPage() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-muted/40 px-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle>Buat akun</CardTitle>
          <CardDescription>Mulai pakai semua model AI dengan saldo IDR.</CardDescription>
        </CardHeader>
        <CardContent>
          <Suspense fallback={<div className="h-72 animate-pulse rounded-md bg-muted" />}>
            <RegisterForm />
          </Suspense>

          <div className="my-4 flex items-center gap-2">
            <div className="h-px flex-1 bg-border" />
            <span className="text-xs text-muted-foreground">atau</span>
            <div className="h-px flex-1 bg-border" />
          </div>

          <Button
            type="button"
            variant="outline"
            className="w-full"
            onClick={() => {
              window.location.href = "/api/auth/google";
            }}
          >
            Lanjut dengan Google
          </Button>

          <p className="mt-6 text-center text-sm text-muted-foreground">
            Sudah punya akun?{" "}
            <Link href="/login" className="font-medium text-foreground hover:underline">
              Masuk
            </Link>
          </p>
        </CardContent>
      </Card>
    </div>
  );
}
