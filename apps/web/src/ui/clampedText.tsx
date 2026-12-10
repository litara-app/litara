import { useLayoutEffect, useRef, useState } from "react";
import { Button } from "./controls";
import { icons } from "./icons";
import { Text } from "./text";

/**
 * Long text cut to `lines` lines, with a toggle that opens the rest. The toggle only appears when the text is really
 * cut at the current width (measured, not guessed from its length), and it is measured again when the width changes.
 */
export function ClampedText({ text, lines, size, more = "Show more", less = "Show less", className, "data-testid": testId }: {
  text: string; lines: number; size?: "xs" | "sm" | "lg"; more?: string; less?: string; className?: string; "data-testid"?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current?.firstElementChild;
    if (!el || open) return;
    const measure = () => setCut(el.scrollHeight > el.clientHeight + 1);
    measure();
    const ro = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    ro?.observe(el);
    return () => ro?.disconnect();
  }, [text, open, lines]);
  return (
    <div className={["lt-clamped", className].filter(Boolean).join(" ")} ref={ref}>
      <Text size={size} clamp={open ? undefined : lines} data-testid={testId}>{text}</Text>
      {(cut || open) && <Button variant="subtle" size="sm" icon={icons.chevDown} aria-expanded={open} onClick={() => setOpen(!open)}>{open ? less : more}</Button>}
    </div>
  );
}
