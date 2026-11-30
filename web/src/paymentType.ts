import type { TFunction } from "i18next";

// What a payment was for. Stored as "subscription", "top_up" or "other"; empty = not set.
export const PAYMENT_TYPES = ["subscription", "top_up", "other"] as const;

export function paymentTypeLabel(t: TFunction, type?: string | null): string {
  switch (type) {
    case "subscription": return t("payments.typeSubscription");
    case "top_up": return t("payments.typeTopUp");
    case "other": return t("payments.typeOther");
    default: return "";
  }
}
