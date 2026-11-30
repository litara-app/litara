import type { ReactNode } from "react";

/** A horizontally scrollable region that keyboard users can focus and scroll (WCAG 2.1.1). */
export function ScrollRegion({ label, className, children }: { label: string; className?: string; children: ReactNode }) {
  return <div className={className ? `lt-scroll ${className}` : "lt-scroll"} role="region" aria-label={label} tabIndex={0}>{children}</div>;
}
