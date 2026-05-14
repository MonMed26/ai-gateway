import { type ClassValue, clsx } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatIDR(amount: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(amount);
}

/** micro-IDR (×1_000_000) -> IDR display */
export function microToIDR(micro: number | bigint): string {
  const m = typeof micro === "bigint" ? Number(micro) : micro;
  return formatIDR(Math.round(m / 1_000_000));
}
