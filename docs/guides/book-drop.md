# Book drop

The book drop is one server folder where books wait to be imported. Nothing is imported on its own: you choose files and a managed library, review the plan, and each file leaves the folder once its copy is verified.

## Turning it on

The switch starts off, even when the server has a book drop folder (`LITARA_BOOK_DROP_PATH`; see [Clean local setup](../operations/setup.md)). Turning it on shows **Book drop** in the sidebar, with a count of the files waiting. Turning it off hides it and leaves the folder's files alone. The page says when the folder is missing.

## Importing

Upload books on the page, or copy them into the folder. Then pick the files, choose **Import into** a managed library (create one under [Libraries](libraries.md) first), and check the plan. Each row can be matched with an online record: the **Search with** terms come from the file and can be edited, **Choose** picks a match, and **Auto-match** matches the chosen rows. A match is applied after the scan that adds the book.
