// The model a task or a scheduled task runs with (decision 1094): a new
// chat's own, or one of the registry that can answer a chat.
import { useEffect, useState } from "react";
import { listModels } from "./api";
import { runsTasks } from "./schedules";

export function ModelSelect({ value, onChange, disabled }: { value: string; onChange: (name: string) => void; disabled?: boolean }) {
  const [models, setModels] = useState<{ name: string; label: string }[]>([]);
  useEffect(() => {
    let live = true;
    listModels().then(
      (reg) => {
        if (live) setModels(reg.models.filter((m) => !m.problem && runsTasks(m.entry.capabilities)).map((m) => ({ name: m.entry.name, label: m.entry.label || m.entry.name })));
      },
      () => {
        // With no list, the default model still works.
      },
    );
    return () => {
      live = false;
    };
  }, []);
  const known = value === "" || models.some((m) => m.name === value);
  return (
    <label className="field">
      <span className="field-label">Model</span>
      <select className="input" value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
        <option value="">The default for a new chat</option>
        {models.map((m) => (
          <option key={m.name} value={m.name}>
            {m.label}
          </option>
        ))}
        {!known && <option value={value}>{value}</option>}
      </select>
    </label>
  );
}
