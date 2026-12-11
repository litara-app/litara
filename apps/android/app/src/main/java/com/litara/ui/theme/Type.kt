package com.litara.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import com.litara.R

// Static instances (one file per weight) cut from the fontsource variable fonts: Android ignored the weight on the
// variable files and drew their default instance, so Source Sans 3 came out ExtraLight and Fraunces Black (owner,
// 2026-12-11).

// Clean: the default Material 3 type scale. Reader typography is handled separately inside the WebView.
val LitaraTypography = Typography()

/** Reading Room display type (the web's --lt-font-display). Latin subset: other scripts fall back to the system font. */
val FrauncesFamily = FontFamily(
    Font(R.font.fraunces_regular, FontWeight.Normal),
    Font(R.font.fraunces_medium, FontWeight.Medium),
    Font(R.font.fraunces_semibold, FontWeight.SemiBold),
    Font(R.font.fraunces_bold, FontWeight.Bold),
    Font(R.font.fraunces_italic_regular, FontWeight.Normal, FontStyle.Italic),
    Font(R.font.fraunces_italic_semibold, FontWeight.SemiBold, FontStyle.Italic),
)

/** Reading Room body type (the web's --lt-font-sans). */
val SourceSansFamily = FontFamily(
    Font(R.font.source_sans_3_regular, FontWeight.Normal),
    Font(R.font.source_sans_3_medium, FontWeight.Medium),
    Font(R.font.source_sans_3_semibold, FontWeight.SemiBold),
    Font(R.font.source_sans_3_bold, FontWeight.Bold),
)

/** Reading Room section headings (the web's --lt-font-accent). */
val FellFamily = FontFamily(Font(R.font.im_fell_english, FontWeight.Normal))

private fun TextStyle.display() = copy(fontFamily = FrauncesFamily, fontWeight = FontWeight.SemiBold)
private fun TextStyle.body() = copy(fontFamily = SourceSansFamily)

/** Material's scale with Fraunces for headings and titles and Source Sans 3 for everything else (ADR-0174). */
val ReadingRoomTypography = Typography().let { t ->
    t.copy(
        displayLarge = t.displayLarge.display(), displayMedium = t.displayMedium.display(), displaySmall = t.displaySmall.display(),
        headlineLarge = t.headlineLarge.display(), headlineMedium = t.headlineMedium.display(), headlineSmall = t.headlineSmall.display(),
        titleLarge = t.titleLarge.display(), titleMedium = t.titleMedium.body().copy(fontWeight = FontWeight.SemiBold),
        titleSmall = t.titleSmall.body().copy(fontWeight = FontWeight.SemiBold),
        bodyLarge = t.bodyLarge.body(), bodyMedium = t.bodyMedium.body(), bodySmall = t.bodySmall.body(),
        labelLarge = t.labelLarge.body().copy(fontWeight = FontWeight.SemiBold), labelMedium = t.labelMedium.body().copy(fontWeight = FontWeight.SemiBold),
        labelSmall = t.labelSmall.body().copy(fontWeight = FontWeight.SemiBold),
    )
}
