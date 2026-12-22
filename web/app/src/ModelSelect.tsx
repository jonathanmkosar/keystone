// The model a task, a scheduled task (decision 1094) or a skill's work
// (decision 1098) runs with: none named, or one of the registry that can answer a chat.
import { useEffect, useState } from "react";
import { listModels } from "./api";
import { runsTasks } from "./schedules";

export function ModelSelect({ value, onChange, disabled, label = "Model", none = "The default for a new chat" }: { value: string; onChange: (name: string) => void; disabled?: boolean; label?: string; none?: string }) {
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
      <span className="field-label">{label}</span>
      <select className="input" value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
        <option value="">{none}</option>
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
