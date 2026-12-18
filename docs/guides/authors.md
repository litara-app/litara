# Authors

The Authors page lists everyone who wrote a book you can open, with a count of their books and series. Names that differ only in order, spacing or capital letters, such as "Campbell, Jack" and "Jack Campbell", count as one author.

![The Authors page: a name search, a sort picker and a grid of author cards, each with a portrait or initials and counts of books and series.](images/authors-directory.png)

Search by name, change the sort, or use the letter rail at the right edge to jump to a letter.

## An author's page

![An author's page with a portrait, a works list and an On the shelf row of their covers.](images/authors-page.png)

An author's page shows their books on a shelf row, *About the author* with a portrait and a short biography where a metadata source has one (the source is named beside it), and their works in series. **Follow** adds the author to [Coming soon](coming-soon.md), so you hear about new books.

Administrators can edit an author's details and merge two names that are the same person. An edited field is locked, so a later metadata lookup does not overwrite it.

## Merging authors

On an author's **Edit** tab, **Possible duplicates** lists names that are likely the same person, each with **Merge here**, and **Merge into another author** finds any author by name.

A merge renames the author on every book: each book that lists the merged name lists the other one in its place, with its other authors kept in order. The new name is saved as an edit on each of the book's files, so a rescan keeps it and writing to disk can fix the files. A book whose authors are locked keeps its spelling but is still listed under the merged author. Details the author lacks, such as a biography or photo, are copied from the merged name.

The old name is remembered under **Also listed as**: a book added later under it gets the merged author's name, until you choose **Forget**. Forget doesn't move renamed books back; edit a book to change its author again.
