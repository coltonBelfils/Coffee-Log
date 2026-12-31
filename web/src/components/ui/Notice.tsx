import type { ReactNode } from "react";
import "./ui.css";

export type NoticeTone = "info" | "error" | "success";

export function Notice({ tone = "info", children }: { tone?: NoticeTone; children: ReactNode }) {
  const role = tone === "error" ? "alert" : "status";
  return (
    <div className={`ui-notice ui-notice--${tone}`} role={role}>
      {children}
    </div>
  );
}
