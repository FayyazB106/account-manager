import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useLayout } from "../components/Layout";
import { Pagination, usePagination } from "../components/Pagination";
import { AmountText, billingLabel } from "../account-ui";
import { Icon } from "../icons";
import { Modal } from "../components/Modal";
import { Button } from "../components/Button";
import { setVariableRange, type AccountListItem } from "../api";
import { errorAlert, toast } from "../alerts";

// The range used by an account that hasn't been given its own (matches the server default).
const DEFAULT_COUNT = 6;
const DEFAULT_UNIT = "cycles";

// "Set range" dialog: this account's own "last N cycles/months/years", or back to the default.
function RangeModal({ account, onClose, onSaved }: {
  account: AccountListItem;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const [count, setCount] = useState(String(account.variable_count ?? DEFAULT_COUNT));
  const [unit, setUnit] = useState(account.variable_unit ?? DEFAULT_UNIT);
  const [busy, setBusy] = useState(false);

  async function save(range: { count: number; unit: string } | null) {
    setBusy(true);
    try {
      await setVariableRange(account.id, range);
      toast(t("config.saved"));
      onSaved();
    } catch (e) {
      errorAlert((e as Error).message);
      setBusy(false);
    }
  }
  function submit(e: React.FormEvent) {
    e.preventDefault();
    const n = Number(count);
    if (!Number.isInteger(n) || n < 1 || n > 120) { errorAlert(t("config.variableInvalid")); return; }
    save({ count: n, unit });
  }

  return (
    <Modal onClose={onClose}>
      <form className="add-form" onSubmit={submit}>
        <h1 style={{ fontSize: 16 }}>{t("finance.variableRangeTitle", { service: account.service })}</h1>
        <p className="muted" style={{ marginTop: 0 }}>{t("finance.variableRangeHint")}</p>
          <div className="inline-field">
            <span>{t("config.variableLast")}</span>
            <input dir="ltr" type="number" min={1} max={120} value={count} style={{ width: 90 }}
              onChange={(e) => setCount(e.target.value)} required />
            <select dir="ltr" value={unit} aria-label={t("config.variableUnit")} onChange={(e) => setUnit(e.target.value)}>
              <option value="cycles">{t("config.variableUnitCycles")}</option>
              <option value="months">{t("config.variableUnitMonths")}</option>
              <option value="years">{t("config.variableUnitYears")}</option>
            </select>
          </div>
        <div className="form-actions">
          <Button type="submit" disabled={busy}>{t("accounts.saveChanges")}</Button>
          <Button type="button" variant="ghost" onClick={onClose}>{t("common.cancel")}</Button>
        </div>
      </form>
    </Modal>
  );
}

// Finance → Variable billing: the active recurring accounts that have a billing period but no
// amount, each with its average cost per billing cycle (worked out on the server from the
// subscription payments in its range: its own, or the last 6 cycles by default).
export function FinanceVariable() {
  const { accounts, currencies, refresh } = useLayout();
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [editing, setEditing] = useState<AccountListItem | null>(null);

  const rows = useMemo(
    () => accounts
      .filter((a) => a.status === "active" && a.billing_period_months > 0 && !(a.amount && a.amount > 0))
      .sort((x, y) => x.service.localeCompare(y.service, "en", { sensitivity: "base" }) || (x.login ?? "").localeCompare(y.login ?? "")),
    [accounts],
  );
  const pager = usePagination(rows, "");

  return (
    <div className="card">
      <h2 className="section-title" style={{ margin: 0 }}>{t("finance.variable")}</h2>
      <p className="muted" style={{ margin: "4px 0 12px" }}>
        {t("finance.variableIntro")}
      </p>

      <div className="table-scroll">
        <table className="accounts">
          <thead>
            <tr>
              <th>{t("finance.service")}</th>
              <th>{t("finance.login")}</th>
              <th>{t("finance.billing")}</th>
              <th>{t("finance.variableRange")}</th>
              <th>{t("finance.variableAverage")}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {pager.items.map((a) => (
              <tr key={a.id} className="clickable-row" onClick={() => navigate(`/account/${a.id}`)}>
                <td>
                  <span className="svc">
                    {a.category_name && <span className="cat-tag"><Icon name={a.category_icon} size={13} /></span>}
                    {a.service}
                  </span>
                </td>
                <td className="nowrap">{a.login ?? "\u2014"}</td>
                <td className="nowrap">{billingLabel(t, a.billing_period_months, a.amount)}</td>
                <td className="nowrap">
                  {t("finance.variableLastN", { window: t(`config.vb_${a.variable_unit ?? DEFAULT_UNIT}`, { count: a.variable_count ?? DEFAULT_COUNT }) })}
                </td>
                <td>
                  {a.variable_amount
                    ? (
                      <>
                        <bdi dir="ltr">~</bdi><AmountText amount={a.variable_amount} code={a.currency || "USD"} currencies={currencies} />
                        {!a.variable_recent && <span className="muted" style={{ fontSize: "0.85em" }}> {t("finance.variableLatest")}</span>}
                      </>
                    )
                    : <span className="muted">{t("finance.variableNone")}</span>}
                </td>
                <td className="nowrap" onClick={(e) => e.stopPropagation()}>
                  <Button type="button" variant="ghost" onClick={() => setEditing(a)}>{t("finance.variableSetRange")}</Button>
                </td>
              </tr>
            ))}
            {rows.length === 0 && (
              <tr><td colSpan={5} className="muted">{t("finance.variableEmpty")}</td></tr>
            )}
          </tbody>
        </table>
      </div>
      <Pagination p={pager} />
      {editing && (
        <RangeModal
          account={editing}
                  onClose={() => setEditing(null)}
          onSaved={() => { setEditing(null); refresh(); }}
        />
      )}
    </div>
  );
}
