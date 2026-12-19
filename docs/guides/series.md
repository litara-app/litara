# Series

The Series page lists every series among the books you can open. Each one opens in reading order.

![The Series page: a search box, filters and a grid of series, each showing a stack of its covers, how many books it has and how many you have finished.](images/series-list.png)

## A series page

A series page shows:

- **Progress:** how many books in the series you have finished, and **Continue reading** for the next one.
- **Reading order:** every book in order. When the series is matched with an online record (from Hardcover, or Open Library when there is no Hardcover key), books missing from your libraries are listed too, with faded covers, marked as missing, new or coming. The source of that list is named.
- **About this series**, from the same source.
- **Check for new books** looks the series up again now; Litara also checks matched series on its own schedule.

![A series page's reading order: the four books of a series in order, each with its cover, title, format and reading status.](images/series-reading-order.png)

A book can be in more than one series. Its main series comes from the book's file; others show as *Also in*. When an administrator uses **Search online** or **Auto-fill** on the book's Metadata tab and Hardcover lists the book in several series, the other series are offered under *Also in*: the picked ones are filed beside the main series when the result is applied.

A book with several files (say an EPUB and an audiobook) has one series. Changing Series or Series number on any file's Metadata tab changes it on every file of the book, and the tab says which series the book is listed under when that file names a different one or none. A series that becomes the main series is no longer listed under *Also in*.

**Follow** adds the series to [Coming soon](coming-soon.md). Administrators confirm series Litara could not match by itself under [Series to confirm](upkeep/series.md).

## Renaming and merging series

The same series is sometimes written two ways, for example "The Children of Time Novels" and "Children of Time". An administrator fixes that on the series' **Edit series** tab:

- **Rename** gives the series a new name. If that name is a series you already have, the two are merged.
- **Possible duplicates** lists series whose names differ only by "The", punctuation or words such as "Series", "Novels" or "Trilogy". **Merge here** moves that series' books into this one; **Merge into** moves this series' books there.
- **Merge into another series** finds any series by name.

Every book moves with its number. The new name is saved as an edit on each of the book's files, so a rescan keeps it and writing to disk can fix the files. A book whose series is locked stays where it is. The old name is remembered under **Also listed as**: a book added later under it joins the series it was merged into, until you choose **Forget**.
