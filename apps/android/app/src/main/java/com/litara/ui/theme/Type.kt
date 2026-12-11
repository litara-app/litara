package com.litara.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import com.litara.R

// Variable fonts: Font()'s default variation settings set the wght axis from the weight given, so one file serves
// every weight (API 26+).

// Clean: the default Material 3 type scale. Reader typography is handled separately inside the WebView.
val LitaraTypography = Typography()

private fun fraunces(weight: Int, style: FontStyle = FontStyle.Normal) = Font(
    if (style == FontStyle.Italic) R.font.fraunces_italic else R.font.fraunces,
    FontWeight(weight), style,
)

private fun sourceSans(weight: Int) =
    Font(R.font.source_sans_3, FontWeight(weight))

/** Reading Room display type (the web's --lt-font-display). Latin subset: other scripts fall back to the system font. */
val FrauncesFamily = FontFamily(
    fraunces(400), fraunces(500), fraunces(600), fraunces(700),
    fraunces(400, FontStyle.Italic), fraunces(600, FontStyle.Italic),
)

/** Reading Room body type (the web's --lt-font-sans). */
val SourceSansFamily = FontFamily(sourceSans(400), sourceSans(500), sourceSans(600), sourceSans(700))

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
