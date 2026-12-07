import { describe, expect, it } from "vitest";
import { pickInDirection, type Box } from "./tvNavigation";

const box = (left: number, top: number, width = 100, height = 50): Box => ({
  left,
  top,
  right: left + width,
  bottom: top + height,
});

describe("pickInDirection", () => {
  // A 3x2 grid: indexes 0-2 on the top row, 3-5 below.
  const topLeft = box(0, 0);
  const topMiddle = box(120, 0);
  const topRight = box(240, 0);
  const bottomLeft = box(0, 70);
  const bottomMiddle = box(120, 70);
  const bottomRight = box(240, 70);
  const grid = [topLeft, topMiddle, topRight, bottomLeft, bottomMiddle, bottomRight];

  it("moves to the control straight ahead, not a nearer one off to the side", () => {
    expect(pickInDirection(topMiddle, grid, "down")).toBe(4);
    expect(pickInDirection(bottomMiddle, grid, "up")).toBe(1);
    expect(pickInDirection(bottomLeft, grid, "right")).toBe(4);
    expect(pickInDirection(topRight, grid, "left")).toBe(1);
  });

  it("returns -1 at the edge so the page can scroll", () => {
    expect(pickInDirection(topLeft, grid, "up")).toBe(-1);
    expect(pickInDirection(bottomRight, grid, "right")).toBe(-1);
  });

  it("reaches a wide control below from a narrow one inside its span", () => {
    const wide = box(0, 200, 400, 50);
    expect(pickInDirection(bottomMiddle, [...grid, wide], "down")).toBe(6);
  });
});
