package com.litara.feature.litara

import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.junit4.ComposeTestRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import com.litara.feature.litara.browse.BrowseTags

/** Waits for [tag] and taps it. */
fun ComposeTestRule.tap(tag: String) {
    waitUntil(30_000) { onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty() }
    onNodeWithTag(tag).performClick()
}

/** A book's page, reached the way a person reaches it: Library, Books, then the book. */
fun ComposeTestRule.openTitle(titleId: String) {
    tap(ShellTags.TAB_LIBRARY)
    tap(BrowseTags.SECTION_MENU)
    tap(BrowseTags.section("titles"))
    tap(BrowseTags.title(titleId))
}

/** An audiobook's detail: its book's page, then Listen. */
fun ComposeTestRule.openRecording(titleId: String, recordingId: String) {
    openTitle(titleId)
    tap(BrowseTags.title(recordingId))
}

/** Downloads, which is under You. */
fun ComposeTestRule.openDownloads() {
    tap(ShellTags.TAB_YOU)
    tap(ShellTags.DOWNLOADS_OPEN)
}
