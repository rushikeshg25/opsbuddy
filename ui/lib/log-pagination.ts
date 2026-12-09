// Treat malformed API pagination as a single page instead of rendering Infinity/NaN.
export function logPagination(total: number, limit: number, page: number) {
  const pages =
    Number.isSafeInteger(total) &&
    total >= 0 &&
    Number.isSafeInteger(limit) &&
    limit > 0
      ? Math.max(1, Math.ceil(total / limit))
      : 1;
  return {
    pages,
    page: Number.isSafeInteger(page) ? Math.max(1, Math.min(page, pages)) : 1,
  };
}
