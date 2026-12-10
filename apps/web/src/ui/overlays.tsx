import { Dialog, DialogBackdrop, DialogContent, DialogDescription, DialogTitle } from "@ui-sdk/react/dialog";
import { Drawer as SdkDrawer, DrawerBackdrop, DrawerClose, DrawerContent, DrawerDescription, DrawerTitle } from "@ui-sdk/react/drawer";
import { Menu, MenuContent, MenuItem, MenuItemIcon, MenuItemIndicator, MenuRadioGroup, MenuRadioItem, MenuSeparator, MenuTrigger } from "@ui-sdk/react/menu";
import { Popover, PopoverContent, PopoverTrigger } from "@ui-sdk/react/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@ui-sdk/react/tooltip";
import type { ReactElement, ReactNode } from "react";
import { Button } from "./controls";
import { icons } from "./icons";

/** A full-screen layer over the app (the full player). Modal: focus stays inside it and Escape closes it. */
export function Sheet({ open, onClose, title, children }: { open: boolean; onClose: () => void; title: string; children: ReactNode }) {
  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) onClose(); }}>
      <DialogBackdrop />
      <DialogContent className="lt-sheet">
        <DialogTitle className="lt-sr">{title}</DialogTitle>
        {children}
      </DialogContent>
    </Dialog>
  );
}

/** A focused task over the page. Controlled, so the caller decides when it opens. */
export function Modal({ open, onClose, title, description, actions, children }: {
  open: boolean; onClose: () => void; title: string; description?: ReactNode; actions?: ReactNode; children?: ReactNode;
}) {
  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) onClose(); }}>
      <DialogBackdrop />
      <DialogContent className="lt-modal">
        <DialogTitle>{title}</DialogTitle>
        {description && <DialogDescription>{description}</DialogDescription>}
        {children}
        {actions && <div className="lt-modal-actions">{actions}</div>}
      </DialogContent>
    </Dialog>
  );
}

/**
 * A panel from an edge, for work that refers back to the page: searching, comparing and reviewing. The page stays
 * visible beside it. Actions go in a footer that stays in view while the body scrolls. Use a Modal for a short
 * decision that must be answered first.
 *
 * Only the grip on its inner edge and the title bar drag it toward its edge to close it. The body and footer never
 * start a drag, so text in them can be selected (`data-drawer-no-drag`).
 */
export function Drawer({ open, onClose, title, description, actions, size = "md", flush, side = "right", children }: {
  open: boolean; onClose: () => void; title: string; description?: ReactNode; actions?: ReactNode; size?: "md" | "lg" | "xl"; /** No padding or scrolling of its own: the content lays itself out in panes. */ flush?: boolean; side?: "left" | "right" | "bottom"; children: ReactNode;
}) {
  return (
    <SdkDrawer open={open} onOpenChange={(o) => { if (!o) onClose(); }} side={side}>
      <DrawerBackdrop />
      <DrawerContent className="lt-drawer" data-size={size}>
        <div className="lt-drawer-grip" aria-hidden="true" />
        <div className="lt-drawer-head">
          <DrawerTitle>{title}</DrawerTitle>
          <DrawerClose aria-label={`Close ${title}`} className="lt-btn" data-variant="subtle" data-size="sm">Close</DrawerClose>
        </div>
        <div className="lt-drawer-body" data-flush={flush || undefined} data-drawer-no-drag="">
          {description && <DrawerDescription className="lt-drawer-desc">{description}</DrawerDescription>}
          {children}
        </div>
        {actions && <div className="lt-drawer-foot" data-drawer-no-drag="">{actions}</div>}
      </DrawerContent>
    </SdkDrawer>
  );
}

/** Confirms a consequential action. Say what is lost and whether it can be undone. */
export function ConfirmDialog({ open, title, children, confirmLabel, danger, loading, onConfirm, onCancel }: {
  open: boolean; title: string; children: ReactNode; confirmLabel: string; danger?: boolean; loading?: boolean; onConfirm: () => void; onCancel: () => void;
}) {
  return (
    <Modal open={open} onClose={onCancel} title={title} description={children}
      actions={<><Button onClick={onCancel} icon={icons.close}>Cancel</Button><Button variant={danger ? "danger" : "primary"} solid={danger} loading={loading} onClick={onConfirm} icon={danger ? icons.trash : icons.check}>{confirmLabel}</Button></>} />
  );
}

export type MenuEntry = { value: string; label: string; disabled?: boolean };

/**
 * A button that opens a list of actions. With `selected` it picks one setting instead: the entries become radio
 * items, the current one carries a check, and picking one closes the menu.
 */
export function MenuButton({ label, entries, onAction, size = "md", variant = "default", icon, iconOnly, selected }: {
  label: string; entries: MenuEntry[]; onAction: (value: string) => void; size?: "sm" | "md"; variant?: "default" | "subtle";
  /** Shown before the label; with `iconOnly` it replaces the label (which then names the button). */
  icon?: ReactNode; iconOnly?: boolean;
  /** The entry value currently chosen, for a menu that picks one setting. */
  selected?: string;
}) {
  if (selected !== undefined) {
    return (
      <Menu>
        <MenuTrigger className={iconOnly ? "lt-btn lt-icon-btn" : "lt-btn"} data-variant={variant} data-size={size} aria-label={iconOnly ? label : undefined} title={iconOnly ? label : undefined}>
          {icon && <span className="lt-btn-icon" aria-hidden="true">{icon}</span>}
          {!iconOnly && label}
        </MenuTrigger>
        <MenuContent className="lt-pick-menu">
          <MenuRadioGroup value={selected} onValueChange={(v) => { if (v !== selected) onAction(String(v)); }}>
            {entries.map((e) => (
              <MenuRadioItem key={e.value} value={e.value} disabled={e.disabled} closeOnSelect>
                <MenuItemIndicator>{icons.check}</MenuItemIndicator>
                {e.label}
              </MenuRadioItem>
            ))}
          </MenuRadioGroup>
        </MenuContent>
      </Menu>
    );
  }

  return (
    <Menu onAction={(v) => onAction(v)}>
      <MenuTrigger className={iconOnly ? "lt-btn lt-icon-btn" : "lt-btn"} data-variant={variant} data-size={size} aria-label={iconOnly ? label : undefined} title={iconOnly ? label : undefined}>
        {icon && <span className="lt-btn-icon" aria-hidden="true">{icon}</span>}
        {!iconOnly && label}
      </MenuTrigger>
      <MenuContent>
        {entries.map((e) => (<MenuItem key={e.value} value={e.value} disabled={e.disabled}>{e.label}</MenuItem>))}
      </MenuContent>
    </Menu>
  );
}

/**
 * Picks one of a few states, each with its own small icon, shown on the button with the state's name (the reading
 * status, ADR-0162). `reset` adds one action under a rule, such as going back to an automatic value.
 */
export function PickMenu({ label, entries, selected, onPick, reset, disabled }: {
  label: string; entries: { value: string; label: string; icon: ReactNode }[]; selected: string; onPick: (value: string) => void;
  reset?: { value: string; label: string; disabled?: boolean }; disabled?: boolean;
}) {
  const current = entries.find((e) => e.value === selected);
  return (
    <Menu onAction={(v) => { if (reset && v === reset.value) onPick(reset.value); }}>
      <MenuTrigger className="lt-btn lt-pick-btn" data-variant="default" data-size="sm" aria-label={`${label}: ${current?.label ?? selected}`} disabled={disabled}>
        {current && <span className="lt-btn-icon" aria-hidden="true">{current.icon}</span>}
        {current?.label ?? selected}
        <span className="lt-btn-icon lt-pick-caret" aria-hidden="true">{icons.chevDown}</span>
      </MenuTrigger>
      <MenuContent className="lt-pick-menu lt-pick-icons" data-has-icons>
        <MenuRadioGroup value={selected} onValueChange={(v) => onPick(String(v))}>
          {entries.map((e) => (
            <MenuRadioItem key={e.value} value={e.value} closeOnSelect data-has-icon>
              <MenuItemIcon>{e.icon}</MenuItemIcon>
              {e.label}
              <MenuItemIndicator>{icons.check}</MenuItemIndicator>
            </MenuRadioItem>
          ))}
        </MenuRadioGroup>
        {reset && <>
          <MenuSeparator />
          <MenuItem value={reset.value} disabled={reset.disabled}>{reset.label}</MenuItem>
        </>}
      </MenuContent>
    </Menu>
  );
}

/** Names an icon-only control. Plain text only; a tooltip cannot hold links. */
export function Tip({ label, children }: { label: string; children: ReactElement }) {
  return (
    <Tooltip>
      <TooltipTrigger render={children} />
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}

/** A small panel that opens under its own button, for settings that should not cover the page. Controlled. */
export function AnchoredPanel({ open, onOpenChange, label, icon, text, children }: {
  open: boolean; onOpenChange: (o: boolean) => void; label: string; icon?: ReactNode; text?: string; children: ReactNode;
}) {
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger className="lt-btn" data-size="sm" aria-label={label} title={label}>
        {icon && <span className="lt-btn-icon" aria-hidden="true">{icon}</span>}{text}
      </PopoverTrigger>
      <PopoverContent className="lt-anchored" align="end">{children}</PopoverContent>
    </Popover>
  );
}
