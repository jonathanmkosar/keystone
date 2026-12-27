// The month so far on the new chat screen (P30): one press opens the Money
// page. Nothing is drawn for a person with no account, or when it cannot be
// read: the page says why.

import { useEffect, useState } from "react";
import { Link } from "react-router";
import { Icon } from "./Icon";
import { getMoney, type Overview } from "./moneyCalls";
import { about, beforeWords, dayName, nextPayment } from "./moneyWords";
import { useViews } from "./viewsCalls";
import "./money.css";

export function MoneyCard() {
  const [o, setO] = useState<Overview>();
  // Hidden from the menu is hidden here too: the screen others see first.
  const hidden = useViews()?.views.find((v) => v.id === "money")?.hidden === true;
  useEffect(() => {
    let live = true;
    getMoney().then(
      (got) => live && setO(got),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, []);
  if (hidden || !o || o.accounts.length === 0) return null;
  const due = nextPayment(o);
  const under = [beforeWords(o), due ? `${due.name} due ${dayName(due.due!, o.today).replace("Today", "today")}` : "", o.accounts.some((a) => a.stale) ? "Some accounts are out of date" : ""].filter(Boolean);
  return (
    <Link to="/money" className="money-card">
      <Icon name="money" />
      <span className="money-card-words">
        <span className="money-card-main">{about(o.spent_cents, o.currency)} spent this month</span>
        {under.length > 0 && <span className="money-line-under">{under.join(" · ")}</span>}
      </span>
    </Link>
  );
}
