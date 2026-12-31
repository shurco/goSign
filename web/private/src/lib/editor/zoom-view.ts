// Scrolling and zooming of the column with the pages.
import { scrollToKeep, toFraction, type Point } from "./geometry";

/** The page under a point, or the nearest one. */
function pageAt(scroller: HTMLElement, point: Point): HTMLElement | undefined {
  const pages = [...scroller.querySelectorAll<HTMLElement>("[data-page]")];
  const distance = (page: HTMLElement) => {
    const box = page.getBoundingClientRect();
    return Math.max(box.top - point.y, point.y - box.bottom, 0);
  };
  return pages.sort((a, b) => distance(a) - distance(b))[0];
}

/**
 * Remembers what is under the pointer and returns what puts it back there, once the pages have
 * their new size.
 */
export function keepUnder(scroller: HTMLElement, pointer: Point | null): () => void {
  const box = scroller.getBoundingClientRect();
  const point = pointer ?? { x: box.left + box.width / 2, y: box.top + box.height / 2 };
  const page = pageAt(scroller, point);
  if (!page) {
    return () => {};
  }
  const part = toFraction(point, page.getBoundingClientRect());
  return () => {
    const move = scrollToKeep(part, page.getBoundingClientRect(), point);
    scroller.scrollLeft += move.x;
    scroller.scrollTop += move.y;
  };
}

/** The page that crosses the middle of the column. */
export function middlePage(scroller: HTMLElement): string {
  const box = scroller.getBoundingClientRect();
  return pageAt(scroller, { x: box.left, y: box.top + box.height / 2 })?.dataset.page ?? "";
}

/** Scrolls to a field or a page unless it is on the screen already. */
export function scrollToShow(scroller: HTMLElement, selector: string, block: "start" | "center"): void {
  const target = scroller.querySelector<HTMLElement>(selector);
  if (!target) {
    return;
  }
  const box = target.getBoundingClientRect();
  const view = scroller.getBoundingClientRect();
  if (block === "start" || box.top < view.top || box.bottom > view.bottom) {
    target.scrollIntoView({ block, inline: "nearest" });
  }
}
