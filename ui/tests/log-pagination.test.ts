import { test } from "bun:test";
import assert from "node:assert/strict";
import { logPagination } from "../lib/log-pagination";
test("pagination bounds partial pages and out-of-range selections", () => {
  assert.deepEqual(logPagination(21, 10, 3), { pages: 3, page: 3 });
  assert.deepEqual(logPagination(21, 10, 8), { pages: 3, page: 3 });
  assert.deepEqual(logPagination(0, 10, 0), { pages: 1, page: 1 });
});
test("invalid totals, limits, and page numbers never render nonfinite values", () => {
  for (const values of [
    [1, 0, 1],
    [Infinity, 10, 1],
    [5, NaN, 1],
    [-1, 10, 1],
    [2, 1, NaN],
    [2, 1, 1.5],
  ]) {
    const result = logPagination(values[0], values[1], values[2]);
    assert.ok(
      Number.isSafeInteger(result.pages) && Number.isSafeInteger(result.page),
    );
    assert.ok(result.page >= 1 && result.page <= result.pages);
  }
});
