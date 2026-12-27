import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useLayout } from "../components/Layout";
import { loadHealthCache } from "../health-scan";
import { generatePassword } from "../api";
import { passwordStrength, formatCrackTime } from "../strength";
import { pwnedCount } from "../pwned";
import { Button } from "../components/Button";
import { IconButton } from "../components/IconButton";
import { PasswordInput } from "../components/PasswordInput";
import { EventCalendar } from "../components/EventCalendar";
import { copySecret } from "../clipboard";
import { FaHeartbeat, FaMoneyBillWave, FaSyncAlt, FaShieldAlt, FaCopy } from "react-icons/fa";
import type { AccountListItem } from "../api";

function rotationDue(a: AccountListItem): Date | null {
  if (!a.rotate_every_days) return null;
  const d = new Date(a.password_changed_at);
  d.setDate(d.getDate() + a.rotate_every_days);
  return d;
}

function daysUntil(d: Date): number {
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const due = new Date(d);
  due.setHours(0, 0, 0, 0);
  return Math.round((due.getTime() - today.getTime()) / 86_400_000);
}

type TFunc = (key: string, opts?: Record<string, unknown>) => string;

function countdownLabel(t: TFunc, days: number): string {
  if (days < 0) return t("home.overdue", { count: Math.abs(days) });
  if (days === 0) return t("home.today");
  return t("home.inDays", { count: days });
}

export function HomePage() {
  const { accounts, weekStart, displayName } = useLayout();
  const { t } = useTranslation();
  const navigate = useNavigate();
  const health = loadHealthCache()?.report ?? null;

  // A deactivated account has been dealt with (like a paid one), so only active accounts
  // are flagged. Each list is soonest (most overdue) first.
  const active = accounts.filter((a) => a.status === "active");
  const payments: DueItem[] = active
    .filter((a) => a.next_payment_date)
    .map((a) => ({ a, date: a.next_payment_date!.slice(0, 10), days: daysUntil(new Date(a.next_payment_date!.slice(0, 10) + "T00:00:00")) }))
    .sort((x, y) => x.days - y.days || x.a.service.localeCompare(y.a.service));
  const rotations: DueItem[] = active
    .filter((a) => a.rotate_every_days)
    .map((a) => {
      const due = rotationDue(a)!;
      return { a, date: due.toISOString().slice(0, 10), days: daysUntil(due) };
    })
    .sort((x, y) => x.days - y.days || x.a.service.localeCompare(y.a.service));

  return (
    <>
      <header className="topbar home-greeting"><h1>{displayName ? t("home.greeting", { name: displayName }) : t("home.title")}</h1></header>

      <div className="tiles">
        <Tile
          icon={<FaHeartbeat />}
          label={t("home.vaultHealth")}
          value={health ? <><span className={`score-${scoreBand(health.score)}`}>{health.score}</span><span className="tile-value-sub">/100</span></> : "—"}
          hint={health ? t("home.viewReport") : t("home.notScanned")}
          onClick={() => navigate("/health")}
        />
        <DueTile
          icon={<FaMoneyBillWave />}
          label={t("home.nextPayment")}
          items={payments}
          emptyHint={t("home.noDatedPayments")}
          onOpenDue={() => navigate("/accounts?payment=due")}
          onOpenDate={(date) => navigate(`/accounts?paydate=${date}`)}
        />
        <DueTile
          icon={<FaSyncAlt />}
          label={t("home.nextRotation")}
          items={rotations}
          emptyHint={t("home.noRotationPolicies")}
          onOpenDue={() => navigate("/accounts?rotation=due")}
          onOpenDate={(date) => navigate(`/accounts?rotdate=${date}`)}
        />
        <Tile
          icon={<FaShieldAlt />}
          label={t("home.breached")}
          value={health ? String(health.pwnedCount) : "—"}
          hint={t("home.viewReport")}
          danger={!!health && health.pwnedCount > 0}
          onClick={() => navigate("/health")}
        />
      </div>

      <PasswordTool />

      <EventCalendar accounts={accounts} weekStart={weekStart} onOpen={(id) => navigate(`/account/${id}`)} />
    </>
  );
}

function Tile({
  icon, label, value, hint, onClick, danger,
}: {
  icon: React.ReactNode;
  label: string;
  value: React.ReactNode;
  hint?: string;
  onClick?: () => void;
  danger?: boolean;
}) {
  return (
    <div className={`tile card ${onClick ? "clickable" : ""}`} onClick={onClick}>
      <div className="tile-head"><span className="tile-icon">{icon}</span> {label}</div>
      <div className={`tile-value ${danger ? "danger-text" : ""}`}>{value}</div>
      {hint && <div className="muted tile-hint">{hint}</div>}
    </div>
  );
}

type DueItem = { a: AccountListItem; date: string; days: number };

// A card is red when something is overdue or due within this many days.
const RED_DAYS = 7;

// DueTile shows the most urgent item, naming how many others are also in the red. Clicking
// opens the account list filtered to all of them (or to the soonest day when none is red).
function DueTile({ icon, label, items, emptyHint, onOpenDue, onOpenDate }: {
  icon: React.ReactNode;
  label: string;
  items: DueItem[];
  emptyHint: string;
  onOpenDue: () => void;
  onOpenDate: (date: string) => void;
}) {
  const { t } = useTranslation();
  const first = items[0];
  const red = items.filter((x) => x.days <= RED_DAYS).length;
  // In the red: everything red. Otherwise: whatever else falls on the soonest day.
  const shown = red > 0 ? red : items.filter((x) => x.date === first?.date).length;
  let hint = emptyHint;
  if (first) hint = shown > 1 ? t("home.andOthers", { service: first.a.service, count: shown - 1 }) : first.a.service;
  return (
    <Tile
      icon={icon}
      label={label}
      value={first ? countdownLabel(t, first.days) : t("common.none")}
      hint={hint}
      danger={red > 0}
      onClick={first ? () => (red > 0 ? onOpenDue() : onOpenDate(first.date)) : undefined}
    />
  );
}

function scoreBand(score: number): "weak" | "fair" | "good" {
  if (score < 50) return "weak";
  if (score < 80) return "fair";
  return "good";
}

const PCT: Record<string, number> = { weak: 25, fair: 50, strong: 75, excellent: 100 };

function Donut({ pct, label, size = 140 }: { pct: number; label: string; size?: number }) {
  const sw = 14;
  const r = (size - sw) / 2 - 1;
  const c = 2 * Math.PI * r;
  const mid = size / 2;
  return (
    <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="donut">
      <circle cx={mid} cy={mid} r={r} className="donut-track" fill="none" strokeWidth={sw} />
      <circle
        cx={mid} cy={mid} r={r} fill="none" strokeWidth={sw}
        className={`donut-val sb-${label}`}
        strokeDasharray={`${(pct / 100) * c} ${c}`}
        transform={`rotate(-90 ${mid} ${mid})`}
      />
      <text x={mid} y={mid + 6} textAnchor="middle" className="donut-text" style={{ fontSize: size * 0.18 }}>
        {pct ? `${pct}%` : ""}
      </text>
    </svg>
  );
}

function PasswordTool() {
  const { t } = useTranslation();
  const { clipboardClear } = useLayout();
  const [length, setLength] = useState(20);
  const [pw, setPw] = useState("");
  const [pwned, setPwned] = useState<number | null>(null);

  // Debounced breach check (same k-anonymity call as the entry fields).
  useEffect(() => {
    if (!pw) { setPwned(null); return; }
    setPwned(null);
    const t = setTimeout(async () => setPwned(await pwnedCount(pw)), 500);
    return () => clearTimeout(t);
  }, [pw]);

  async function gen() {
    try { setPw((await generatePassword(length)).password); } catch { /* ignore */ }
  }

  function copy() {
    if (!pw) return;
    copySecret(pw, clipboardClear).catch(() => {});
  }

  const s = pw ? passwordStrength(pw) : null;
  const pct = s ? PCT[s.label] : 0;

  return (
    <div className="card pw-tool">
      <h2 className="section-title">{t("home.passwordTool")}</h2>

      <div className="pw-tool-grid">
        <div className="pw-tool-left">
          <div className="pw-tool-row">
            <PasswordInput value={pw} onChange={setPw} placeholder={t("home.typeOrGenerate")} />
            <IconButton title={t("common.copied")} onClick={copy}><FaCopy /></IconButton>
            <Button type="button" onClick={gen}>{t("home.generate")}</Button>
          </div>

          <label className="gen-len" style={{ marginTop: 16 }}>
            <span>{t("home.length", { count: length })}</span>
            <input type="range" min={8} max={64} value={length}
              style={{ ["--pct" as string]: `${((length - 8) / (64 - 8)) * 100}%` }}
              onChange={(e) => setLength(Number(e.target.value))} />
          </label>
        </div>

        <div className="pw-tool-right">
          <Donut pct={pct} label={s?.label ?? "none"} size={120} />
          <div className="pw-tool-meta">
            {s ? (
              <><span className={`pw-tool-strength strength-${s.label}`}>{t(`strength.${s.label}`)}</span> <span className="muted">· {t("home.cracksIn", { time: formatCrackTime(t, s.crackSeconds) })}</span></>
            ) : (
              <span className="muted">{t("home.enterPassword")}</span>
            )}
          </div>
          <div className="pw-tool-breach">
            {pwned !== null && pwned > 0 && (
              <span className="field-hint strength-weak">{t("home.foundInBreaches", { count: pwned.toLocaleString() })}</span>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
