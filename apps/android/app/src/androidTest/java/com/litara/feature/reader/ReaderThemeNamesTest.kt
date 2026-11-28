package com.litara.feature.reader

import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Rule
import org.junit.Test

/** A screen reader hears each reader theme's name and whether it is the one chosen. */
class ReaderThemeNamesTest {
    @get:Rule val compose = createComposeRule()

    @Test fun everyThemeHasANameAndSaysWhetherItIsChosen() {
        compose.setContent {
            var settings by remember { mutableStateOf(ReaderSettings(themeName = "default")) }
            ReaderSettingsSheet(settings, { settings = it }, {})
        }
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val names = READER_THEMES.map { context.getString(it.label) }
        names.forEach { compose.onNodeWithContentDescription(it).assertExists() }
        compose.onNodeWithContentDescription(names[0]).assertIsSelected()
        compose.onNodeWithContentDescription(names[2]).assertIsNotSelected().performClick()
        compose.onNodeWithContentDescription(names[2]).assertIsSelected()
        compose.onNodeWithContentDescription(names[0]).assertIsNotSelected()
    }
}
