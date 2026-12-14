# Libraries

A library is a folder on the server. Setup › Libraries lists the libraries you have been granted and creates new ones; creating a library gives your account access to it. Give other people access under [Users](users.md).

## Creating a library

![The New library form with name, what it holds, mode, root folder, a Browse folders button and Create library.](images/libraries-new-library.png)

- **Name**, and the **root folder on the server**, as the server sees it inside its container.
- **Holds:** books, comics and audiobooks, or podcasts.
- **Mode:** *Index only* reads the folder and never changes it; *Managed* lets Litara organize files, which the [book drop](book-drop.md) needs.

The server only opens and downloads books from folders it is allowed to serve, set by `LITARA_MEDIA_ROOT` and `LITARA_EXTRA_MEDIA_ROOTS` (see [Clean local setup](../operations/setup.md)). A library elsewhere is scanned and listed, but its books cannot be opened.

## A library's page

A library's page shows its scan runs, the storage scanned and folders skipped, and lets you start a scan, with **Also re-hash every file** to verify every file's content. You can pick an icon that shows beside the library in the sidebar. A podcast library's page offers **Scan podcast storage**, which matches the folder to the podcasts it holds.
