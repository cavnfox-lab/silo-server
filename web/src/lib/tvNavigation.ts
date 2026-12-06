// Arrow-key focus movement for TV browsers, where the remote's direction pad
// is the only input a person may have. A browser moves focus with Tab alone,
// so on a TV the arrows did nothing outside the few controls that handle them.
//
// The handler listens on window, after every document listener, and skips an
// event another handler has claimed (`defaultPrevented`). Carousels, menus,
// sliders and the player keep their own arrow keys; this fills the rest.
//
// One case is taken first, in the capture phase: a closed select or menu
// button. Those open on an arrow key, so a person moving down a page fell
// into every picker on the way. On a TV the arrows pass them and Enter opens.

import { detectFormFactor } from "@/player/form-factor";

export type Direction = "up" | "down" | "left" | "right";

export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

const FOCUSABLE =
  'a[href], button, input:not([type="hidden"]), select, textarea, [tabindex]:not([tabindex="-1"])';
const CLOSED_POPUP_BUTTON =
  'button[aria-expanded="false"][aria-haspopup], button[aria-expanded="false"][role="combobox"]';
const MODAL =
  '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"], dialog[open]';
// The remote's Back button on webOS. Tizen and others send a key name instead.
const WEBOS_BACK_KEYCODE = 461;
// How much a sideways miss costs against distance travelled, so the control
// straight ahead wins over a nearer one off to the side.
const SIDEWAYS_COST = 3;

const KEY_DIRECTION: Record<string, Direction> = {
  ArrowUp: "up",
  ArrowDown: "down",
  ArrowLeft: "left",
  ArrowRight: "right",
};

/**
 * The index of the box to move to from `origin`, or -1 when nothing lies that
 * way. A box qualifies when both its centre and its far edge are past the
 * origin's; the nearest wins, with a sideways gap costing more than distance.
 */
export function pickInDirection(origin: Box, boxes: Box[], direction: Direction): number {
  const horizontal = direction === "left" || direction === "right";
  const forward = direction === "right" || direction === "down";
  // Fold the four directions into one: `near`/`far` run along the direction
  // of travel, `sideStart`/`sideEnd` across it.
  const along = (b: Box) => {
    const [start, end] = horizontal ? [b.left, b.right] : [b.top, b.bottom];
    return forward ? { near: start, far: end } : { near: -end, far: -start };
  };
  const across = (b: Box) =>
    horizontal ? { start: b.top, end: b.bottom } : { start: b.left, end: b.right };

  const from = along(origin);
  const fromSide = across(origin);
  let best = -1;
  let bestScore = Infinity;
  boxes.forEach((box, index) => {
    const to = along(box);
    if (to.far <= from.far || to.near + to.far <= from.near + from.far) return;
    const side = across(box);
    const sideways = Math.max(0, side.start - fromSide.end, fromSide.start - side.end);
    const score = Math.max(0, to.near - from.far) + sideways * SIDEWAYS_COST;
    if (score < bestScore) {
      bestScore = score;
      best = index;
    }
  });
  return best;
}

function isVisible(element: HTMLElement): boolean {
  if (element.closest('[inert], [aria-hidden="true"]')) return false;
  if ((element as HTMLButtonElement).disabled) return false;
  // Opacity is left out: hover-revealed controls sit at opacity 0 until focused.
  if (typeof element.checkVisibility === "function") {
    return element.checkVisibility({ visibilityProperty: true });
  }
  return element.getClientRects().length > 0;
}

function candidates(current: Element | null): HTMLElement[] {
  // An open dialog owns the keys: do not walk out of it to the page behind.
  const modals = document.querySelectorAll<HTMLElement>(MODAL);
  const scope: ParentNode = modals[modals.length - 1] ?? document;
  return Array.from(scope.querySelectorAll<HTMLElement>(FOCUSABLE)).filter(
    (element) => element !== current && isVisible(element),
  );
}

/** Whether the focused control uses this arrow itself: a caret, a list, a slider. */
function keepsArrow(element: Element | null, direction: Direction): boolean {
  if (!(element instanceof HTMLElement)) return false;
  if (element.isContentEditable) return true;
  if (element instanceof HTMLTextAreaElement || element instanceof HTMLSelectElement) return true;
  if (element instanceof HTMLInputElement) {
    if (element.type === "checkbox" || element.type === "radio" || element.type === "button") {
      return false;
    }
    // A one-line field moves its caret sideways; up and down leave it.
    return direction === "left" || direction === "right" || element.type === "range";
  }
  return false;
}

function move(direction: Direction): boolean {
  const active = document.activeElement;
  const focused = active instanceof HTMLElement && active !== document.body ? active : null;
  if (keepsArrow(focused, direction)) return false;

  const options = candidates(focused);
  let origin: Box;
  let reachable = options;
  if (focused === null) {
    // Nothing focused yet: come in from the screen edge the arrow points away
    // from, so Down lands on the control nearest the top centre rather than
    // the first in the document, which is often a corner utility.
    const { innerWidth: width, innerHeight: height } = window;
    const x = direction === "right" ? 0 : direction === "left" ? width : width / 2;
    const y = direction === "down" ? 0 : direction === "up" ? height : height / 2;
    origin = { left: x, right: x, top: y, bottom: y };
    reachable = options.filter((element) => {
      const box = element.getBoundingClientRect();
      return box.bottom > 0 && box.top < height && box.right > 0 && box.left < width;
    });
  } else {
    origin = focused.getBoundingClientRect();
  }

  const index = pickInDirection(
    origin,
    reachable.map((element) => element.getBoundingClientRect()),
    direction,
  );
  // Nothing that way: leave the key alone so the page scrolls, which may
  // bring more controls in.
  const next = reachable[index];
  if (!next) return false;
  next.focus();
  return true;
}

function goBack() {
  // Offer Back to whatever is open as Escape first: dialogs, menus and the
  // player's prompts close on it and claim the event.
  const target = document.activeElement ?? document.body;
  const unclaimed = target.dispatchEvent(
    new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }),
  );
  if (unclaimed && window.history.length > 1) window.history.back();
}

function handleKeyDown(event: KeyboardEvent) {
  if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
  if (event.keyCode === WEBOS_BACK_KEYCODE || event.key === "GoBack") {
    event.preventDefault();
    goBack();
    return;
  }
  const direction = KEY_DIRECTION[event.key];
  if (direction && move(direction)) event.preventDefault();
}

function passClosedPopupButton(event: KeyboardEvent) {
  if (event.altKey || event.ctrlKey || event.metaKey) return;
  const direction = KEY_DIRECTION[event.key];
  if (!direction || !document.activeElement?.matches(CLOSED_POPUP_BUTTON)) return;
  if (move(direction)) {
    event.preventDefault();
    event.stopPropagation();
  }
}

/** Turns on arrow-key navigation when the browser is a TV. */
export function installTvNavigation() {
  if (typeof window === "undefined" || detectFormFactor() !== "tv") return;
  window.addEventListener("keydown", passClosedPopupButton, true);
  window.addEventListener("keydown", handleKeyDown);
}
