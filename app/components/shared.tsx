import type { ReactNode } from "react";
import { CircleHelp } from "lucide-react";
import type { Workspace } from "./console";

export function SampleNotice({ workspace }: { workspace: Workspace }) {
  return workspace.sample ? <div className="notice"><CircleHelp /> You’re browsing example data. <button className="link-button" onClick={() => workspace.go("settings")}>Open a live workspace</button> to make changes.</div> : null;
}

export function ViewHeader({ title, subtitle, children }: { title: string; subtitle: string; children?: ReactNode }) {
  return <div className="view-header"><div><h1>{title}</h1><p>{subtitle}</p></div><div className="actions">{children}</div></div>;
}

export function Field({ name, help, children }: { name: string; help?: string; children: ReactNode }) {
  return <label className="field"><span>{name}</span>{children}{help && <small>{help}</small>}</label>;
}

export function Value({ label, children }: { label: string; children: ReactNode }) {
  return <div className="label-value"><dt>{label}</dt><dd>{children}</dd></div>;
}

export function CardButton({ label, detail, children, onClick, selected }: { label: string; detail: string; children?: ReactNode; onClick: () => void; selected?: boolean }) {
  return <button type="button" className="record-row" onClick={onClick} aria-pressed={selected}><span><strong>{label}</strong><small>{detail}</small></span>{children}</button>;
}

export function external(value: string) {
  try {
    return new URL(value).protocol === "https:" ? value : undefined;
  } catch {
    return undefined;
  }
}

export function download(name: string, body: string, mime = "text/plain") {
  const url = URL.createObjectURL(new Blob([body], { type: mime }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
