package com.litara.feature.litara

import android.graphics.Bitmap
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import androidx.media3.common.util.UnstableApi
import androidx.test.platform.app.InstrumentationRegistry
import com.litara.app.MainActivity
import com.litara.core.auth.SecureStorage
import com.litara.core.litara.LLocator
import com.litara.core.litara.LocalAnnotation
import com.litara.core.litara.PendingAnnotationOp
import com.litara.core.litara.PersonalEdits
import com.litara.feature.litara.browse.BrowseTags
import dagger.hilt.android.EntryPointAccessors
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.ExternalResource
import org.junit.rules.RuleChain
import java.io.ByteArrayOutputStream
import java.io.File
import java.time.Instant
import java.util.UUID

/**
 * What an administrator can change from the phone, against a RUNNING server, through the real launcher activity: search
 * rules, a smart shelf, a manual shelf's order, shared author and series details, and a note sent without its book
 * being open. The server is the one `scripts/t007/stack.py` seeds, with "Synthetic Tale" and "Second Tale" put in
 * "Stack Series". Arguments: litaraBookUrl, litaraAdminUser, litaraAdminPassword. Reported as skipped without them.
 */
@UnstableApi
@OptIn(ExperimentalTestApi::class)
class LitaraEditingTest {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val context = instrumentation.targetContext
    private val args = InstrumentationRegistry.getArguments()
    private val deps by lazy { EntryPointAccessors.fromApplication(context, LitaraTestDependencies::class.java) }

    private val signIn = object : ExternalResource() {
        override fun before() {
            val url = args.getString("litaraBookUrl")
            val user = args.getString("litaraAdminUser")
            val password = args.getString("litaraAdminPassword")
            assumeTrue("litaraBookUrl/litaraAdminUser/litaraAdminPassword not provided; editing test not run",
                url != null && user != null && password != null)
            deps.repository().allowProcessRestart = false
            deps.dataScope().active = null
            runCatching { runBlocking { deps.repository().signOut() } }
            LitaraSessionStore(SecureStorage(context)).forgetIdentity()
            File(context.filesDir, "litara-offline").deleteRecursively()
            runBlocking { deps.repository().signIn(url!!, true, user!!, password!!, "Editing test") }
            deps.dataScope().active = null
        }
    }
    private val compose = createAndroidComposeRule<MainActivity>()

    @get:Rule val chain: RuleChain = RuleChain.outerRule(signIn).around(compose)

    private fun count(tag: String) = compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().size
    private fun textShown(text: String) = compose.onAllNodes(hasText(text, substring = true)).fetchSemanticsNodes().isNotEmpty()

    private fun await(label: String, predicate: () -> Boolean) {
        try {
            compose.waitUntil(30_000) { predicate() }
        } catch (e: androidx.compose.ui.test.ComposeTimeoutException) {
            shot("failed")
            throw AssertionError("Timed out: $label", e)
        }
    }

    private fun waitTag(tag: String) = await("tag $tag") { count(tag) > 0 }
    private fun gone(tag: String) = await("tag $tag gone") { count(tag) == 0 }
    private fun waitText(text: String) = await("text $text") { textShown(text) }
    private fun waitDescription(text: String) = await("description $text") { compose.onAllNodes(hasContentDescription(text)).fetchSemanticsNodes().isNotEmpty() }
    /** A part of the Library, chosen from the Library bar's section menu. */
    private fun section(name: String) { click(BrowseTags.SECTION_MENU); click(BrowseTags.section(name)) }
    private fun node(tag: String, index: Int = 0) = compose.onAllNodes(hasTestTag(tag))[index]
    private fun click(tag: String, index: Int = 0) { await("tag $tag #$index") { count(tag) > index }; node(tag, index).performClick() }
    private fun scrollClick(tag: String, index: Int = 0) { waitTag(tag); node(tag, index).performScrollTo().performClick() }
    private fun type(tag: String, text: String, index: Int = 0) {
        await("field $tag #$index") { count(tag) > index }
        node(tag, index).performTextClearance()
        node(tag, index).performTextInput(text)
    }

    /** A button or menu entry by its words; a menu is drawn last, over a button with the same words. */
    private fun clickText(text: String) {
        waitText(text)
        compose.onAllNodes(hasText(text) and hasClickAction()).onLast().performClick()
    }

    private fun shot(name: String) {
        compose.waitForIdle()
        Thread.sleep(700)
        val bitmap = instrumentation.uiAutomation.takeScreenshot() ?: return
        File(context.getExternalFilesDir(null), "editing-$name.png").outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 90, it) }
    }

    private fun client() = deps.repository().clientOrNull()!!
    private fun <T> server(block: suspend () -> T): T = runBlocking { block() }

    @Test
    fun searchRulesAndShelves() = runBlocking<Unit> {
        val titles = client().listAllTitles().associateBy { it.title }
        val tale = titles.getValue("Synthetic Tale").id
        val second = titles.getValue("Second Tale").id
        val comic = titles.getValue("Synthetic Comic").id

        // Search: author is "Synthetic Author" OR title is "Synthetic Comic".
        click(ShellTags.TAB_LIBRARY)
        waitTag(BrowseTags.title(tale))
        click(BrowseTags.FILTERS)
        click(BrowseTags.RULES_OPEN)
        type(BrowseTags.RULE_VALUE, "Synthetic Author")
        click(BrowseTags.RULES_SAVE)
        waitText("2 titles")
        click(BrowseTags.FILTERS)
        click(BrowseTags.RULES_OPEN)
        scrollClick(BrowseTags.ruleAdd(1))
        node(BrowseTags.RULE_FIELD, 1).performScrollTo().performClick()
        clickText("Title")
        type(BrowseTags.RULE_VALUE, "Synthetic Comic", 1)
        click(BrowseTags.ruleJoin(1, "OR"))
        shot("rules")
        click(BrowseTags.RULES_SAVE)
        waitText("3 titles")
        waitTag(BrowseTags.title(comic))
        waitDescription("Filters (2)")
        click(BrowseTags.FILTERS)
        waitText("Clear filters")
        compose.onAllNodes(hasText("Clear filters") and hasClickAction()).onLast().performScrollTo().performClick()
        click(BrowseTags.FILTER_APPLY)
        waitText("4 titles")

        // A smart shelf, written on the phone and then changed there.
        val stamp = System.currentTimeMillis() % 100000
        val smart = "Phone rules $stamp"
        section("shelves")
        click(BrowseTags.NEW_SHELF)
        type(BrowseTags.SHELF_NAME, smart)
        click(BrowseTags.SHELF_SMART)
        click(BrowseTags.SHELF_CONFIRM)
        type(BrowseTags.RULE_VALUE, "Synthetic Author")
        click(BrowseTags.RULES_SAVE)
        waitTag(BrowseTags.title(tale))
        waitTag(BrowseTags.title(second))
        assertEquals(0, count(BrowseTags.title(comic)))
        click(BrowseTags.SHELF_RULES)
        node(BrowseTags.RULE_FIELD).performClick()
        clickText("Title")
        type(BrowseTags.RULE_VALUE, "Synthetic Comic")
        click(BrowseTags.RULES_SAVE)
        waitTag(BrowseTags.title(comic))
        gone(BrowseTags.title(tale))
        shot("smart-shelf")
        val savedSmart = server { client().shelves(0, 200, "mine") }.items.first { it.data?.name == smart }
        assertEquals("smart", savedSmart.data!!.kind)
        click(BrowseTags.SHELF_DELETE)
        click(BrowseTags.SHELF_CONFIRM)
        waitTag(BrowseTags.NEW_SHELF)

        // A manual shelf's order, changed on the phone.
        val edits = PersonalEdits()
        val name = "Phone order $stamp"
        var shelf = edits.createShelf(client(), name, false)
        for (id in listOf(tale, second, comic)) shelf = edits.addToShelf(client(), shelf, id)
        suspend fun order() = client().shelfTitles(shelf.id, 0, 200).items.map { it.id }
        assertEquals(listOf(tale, second, comic), order())
        click(BrowseTags.REFRESH)
        click(BrowseTags.shelf(name))
        click(BrowseTags.moveDown(tale))
        await("moved down") { server { order() } == listOf(second, tale, comic) }
        await("buttons usable again") { runCatching { node(BrowseTags.moveUp(comic)).assertIsEnabled() }.isSuccess }
        click(BrowseTags.moveUp(comic))
        await("moved up") { server { order() } == listOf(second, comic, tale) }
        shot("ordered-shelf")
        edits.deleteShelf(client(), client().shelf(shelf.id))
    }

    @Test
    fun authorAndSeriesDetails() = runBlocking<Unit> {
        val author = "Synthetic Author"
        val series = "Stack Series"
        suspend fun details(kind: String, name: String) = client().directoryDetails(kind, name)
        val edits = PersonalEdits()
        // Start from nothing saved so the run can be repeated.
        for ((kind, name) in listOf("authors" to author, "series" to series)) {
            for (field in details(kind, name).fields) {
                if (field.locked) edits.saveDirectory(client(), kind, name, details(kind, name).revision, com.litara.core.litara.LDirectoryChange(field.field, "unlock"))
                if (field.source == "user") edits.saveDirectory(client(), kind, name, details(kind, name).revision, com.litara.core.litara.LDirectoryChange(field.field, "reset"))
            }
        }
        fun value(kind: String, name: String, field: String) = server { details(kind, name) }.text(field)

        click(ShellTags.TAB_LIBRARY)
        section("authors")
        click(BrowseTags.author(author))
        // Find online and Edit details sit in the author page's menu (ADR-0177).
        click(BrowseTags.AUTHOR_MENU)
        click(BrowseTags.DIRECTORY_EDIT)
        scrollClick(BrowseTags.directoryEdit("introduction"))
        type(BrowseTags.DIRECTORY_VALUE, "Written on a phone.")
        scrollClick(BrowseTags.DIRECTORY_SAVE)
        await("introduction saved") { value("authors", author, "introduction") == "Written on a phone." }
        gone(BrowseTags.DIRECTORY_VALUE)

        scrollClick(BrowseTags.directoryEdit("last_name"))
        type(BrowseTags.DIRECTORY_VALUE, "Maker")
        scrollClick(BrowseTags.DIRECTORY_SAVE)
        await("last name saved") { value("authors", author, "last_name") == "Maker" }
        scrollClick(BrowseTags.directoryReset("last_name"))
        await("last name guessed again") { value("authors", author, "last_name") == "Author" }

        // Locked: the edit button goes away until it is unlocked.
        scrollClick(BrowseTags.directoryLock("introduction"))
        await("locked") { server { details("authors", author) }.fields.first { it.field == "introduction" }.locked }
        gone(BrowseTags.directoryEdit("introduction"))
        scrollClick(BrowseTags.directoryLock("introduction"))
        waitTag(BrowseTags.directoryEdit("introduction"))

        // Changed elsewhere while the editor is open: refused, refreshed, and the next try works.
        edits.saveDirectory(client(), "authors", author, details("authors", author).revision,
            com.litara.core.litara.directorySet("biography", "Changed on the web.")!!)
        scrollClick(BrowseTags.directoryEdit("introduction"))
        type(BrowseTags.DIRECTORY_VALUE, "Second try.")
        scrollClick(BrowseTags.DIRECTORY_SAVE)
        waitText("This changed elsewhere")
        assertEquals("Written on a phone.", value("authors", author, "introduction"))
        scrollClick(BrowseTags.DIRECTORY_SAVE)
        await("saved on the second try") { value("authors", author, "introduction") == "Second try." }
        shot("author")

        // The photo upload, with a picture made here (the system's picker cannot be driven from a test).
        val png = ByteArrayOutputStream().also { out ->
            Bitmap.createBitmap(40, 60, Bitmap.Config.ARGB_8888).apply { eraseColor(android.graphics.Color.BLUE) }
                .compress(Bitmap.CompressFormat.PNG, 100, out)
        }.toByteArray()
        val withPhoto = edits.uploadAuthorPhoto(client(), author, details("authors", author).revision, png, "image/png")
        assertEquals("upload", withPhoto.photo!!.source)
        assertNotNull(withPhoto.photo!!.version)
        edits.saveDirectory(client(), "authors", author, withPhoto.revision, com.litara.core.litara.LDirectoryChange("photo", "reset"))
        click(BrowseTags.DIRECTORY_CLOSE)
        gone(BrowseTags.DIRECTORY_CLOSE)
        click(BrowseTags.BACK)

        section("series")
        click(BrowseTags.series(series))
        click(BrowseTags.DIRECTORY_EDIT)
        scrollClick(BrowseTags.directoryEdit("book_count"))
        type(BrowseTags.DIRECTORY_VALUE, "7")
        scrollClick(BrowseTags.DIRECTORY_SAVE)
        await("book count saved") { value("series", series, "book_count") == "7" }
        gone(BrowseTags.DIRECTORY_VALUE)
        scrollClick(BrowseTags.directoryEdit("status"))
        scrollClick(BrowseTags.DIRECTORY_VALUE)
        clickText("Complete")
        scrollClick(BrowseTags.DIRECTORY_SAVE)
        await("status saved") { value("series", series, "status") == "complete" }
        shot("series")
    }

    @Test
    fun aWaitingNoteIsSentWithoutOpeningItsBook() = runBlocking<Unit> {
        val comic = client().listAllEditions().first { it.file.format == "cbz" }
        val snapshot = deps.repository().readerSnapshot(comic.id)
        val manifest = deps.repository().waitForManifest(snapshot.edition, deps.repository().comicManifest(snapshot.edition))
        val sync = deps.repository().editionAnnotations(snapshot)
        val id = UUID.randomUUID().toString()
        val now = Instant.now().toString()
        // As the app leaves a note made without a network: saved on the device, with its operation still to send.
        sync.store.put(LocalAnnotation(id, "note", LLocator.ComicPage(0, manifest.pages[0].entryId, manifest.manifestVersion), text = "sent later",
            createdAt = now, updatedAt = now, pending = PendingAnnotationOp(UUID.randomUUID().toString(), "0", false, now)))
        LitaraSyncWorker.schedule(context)
        await("the background worker sends the note") {
            server { client().listAllAnnotations(comic.id) }.any { it.id == id && it.data?.text == "sent later" }
        }
        await("the device records that it was sent") { sync.store.get(id)?.pending == null }
        sync.delete(id)
    }
}
