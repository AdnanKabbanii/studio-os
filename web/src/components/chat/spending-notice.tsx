import { useMe } from "../../api/queries";
import { useI18n } from "../../i18n";
import { StatusDot } from "../ui/status";

const warnAt = 0.8;

// Shows once a person has used most of their monthly AI limit, and says what happens when they reach it.
export function SpendingNotice() {
  const { t, formatUSD } = useI18n();
  const me = useMe();
  const sp = me.data?.ai_spending;
  if (!sp?.cap_usd) return null;
  const spent = Number(sp.spent_usd);
  const cap = Number(sp.cap_usd);
  if (!sp.reached && spent < cap * warnAt) return null;
  return (
    <p
      role="status"
      className="flex items-start gap-2 rounded-md bg-recessed px-3 py-2.5 text-[13px] text-fg-secondary"
    >
      <span className="pt-1">
        <StatusDot tone={sp.reached ? "red" : "orange"} />
      </span>
      <span>
        {sp.reached
          ? t("spending.reached", { cap: formatUSD(sp.cap_usd) })
          : t("spending.near", { spent: formatUSD(sp.spent_usd), cap: formatUSD(sp.cap_usd) })}
      </span>
    </p>
  );
}
