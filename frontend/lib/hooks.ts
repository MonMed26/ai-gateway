"use client";

import { api } from "@/lib/api";
import { useQuery } from "@tanstack/react-query";

export interface Me {
  id: string;
  email: string;
  name?: string | null;
  role: "user" | "admin";
  email_verified: boolean;
  status: string;
  referral_code?: string | null;
  created_at: string;
}

export interface Wallet {
  balance_micro: number;
  bonus_balance_micro: number;
  hold_micro: number;
}

export function useMe() {
  return useQuery({
    queryKey: ["me"],
    queryFn: async () => {
      try {
        const res = await api<{ user: Me }>("/me");
        return res.user;
      } catch (err) {
        // 401 → not signed in
        return null;
      }
    },
  });
}

export function useWallet() {
  return useQuery({
    queryKey: ["wallet"],
    queryFn: () => api<Wallet>("/wallet"),
  });
}
