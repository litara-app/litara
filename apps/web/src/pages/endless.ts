/**
 * Whether the marker below an endless list is in view now. An observer may deliver several reports in one call, oldest
 * first, so only the last one counts.
 */
export const reachedEnd = (reports: IntersectionObserverEntry[]): boolean => reports[reports.length - 1]?.isIntersecting === true;
