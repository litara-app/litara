/** Hardcover first and Goodreads last (ADR-0156): sources turned on during setup keep this order. */
export const PROVIDERS: { value: string; label: string; note: string }[] = [
  { value: "hardcover", label: "Hardcover", note: "Recommended. Books with series, editions, genres and ratings, and the first choice for most fields. Series completion, upcoming books and series suggestions need it. Needs a free Hardcover API token." },
  { value: "open_library", label: "Open Library", note: "Books by title, author and ISBN. No account needed." },
  { value: "google_books", label: "Google Books", note: "Books by title, author and ISBN. An API key avoids a shared rate limit." },
  { value: "audnexus", label: "Audnexus", note: "Audiobook details by ASIN." },
  { value: "goodreads", label: "Goodreads", note: "Books by title and ISBN, with ratings and covers. Unofficial: Goodreads does not offer this to apps, its terms disallow automated collection, and it can stop working at any time." },
];

export const providerLabel = (value: string) => PROVIDERS.find((p) => p.value === value)?.label ?? value;
