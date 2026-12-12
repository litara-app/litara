package com.litara.ui.theme

import android.os.Build
import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.windowInsetsTopHeight
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import com.litara.core.settings.AppLook

// Clean: the web's Clean tokens (apps/web/src/ui/tokens.css, :root[data-theme="clean"]), ADR-0174.
// Every role the components read is set explicitly: anything left out falls back to Material's
// baseline purple, which showed up as lavender chips and navigation pills.
private val CleanDark = darkColorScheme(
    primary = Color(0xFF4DABF7),
    onPrimary = Color(0xFF04121F),
    primaryContainer = Color(0xFF16324D),
    onPrimaryContainer = Color(0xFF74C0FC),
    secondary = Color(0xFF9AA6B6),
    onSecondary = Color(0xFF0F1218),
    secondaryContainer = Color(0xFF222B38),
    onSecondaryContainer = Color(0xFFE6EAF0),
    tertiary = Color(0xFFB197FC),
    onTertiary = Color(0xFF1B1235),
    tertiaryContainer = Color(0xFF2A2040),
    onTertiaryContainer = Color(0xFFE4DAFF),
    background = Color(0xFF0F1218),
    onBackground = Color(0xFFE6EAF0),
    surface = Color(0xFF0F1218),
    onSurface = Color(0xFFE6EAF0),
    surfaceVariant = Color(0xFF1B212B),
    onSurfaceVariant = Color(0xFF9AA6B6),
    surfaceContainerLowest = Color(0xFF0F1218),
    surfaceContainerLow = Color(0xFF131820),
    surfaceContainer = Color(0xFF151A22),
    surfaceContainerHigh = Color(0xFF1B212B),
    surfaceContainerHighest = Color(0xFF222B38),
    outline = Color(0xFF6A7586),
    outlineVariant = Color(0xFF2A3340),
    error = Color(0xFFFF8787),
    onError = Color(0xFF3A1717),
)

private val CleanLight = lightColorScheme(
    primary = Color(0xFF1971C2),
    onPrimary = Color.White,
    primaryContainer = Color(0xFFE7F1FB),
    onPrimaryContainer = Color(0xFF14609F),
    secondary = Color(0xFF5D6772),
    onSecondary = Color.White,
    secondaryContainer = Color(0xFFEEF1F5),
    onSecondaryContainer = Color(0xFF1C2128),
    tertiary = Color(0xFF7A2FB5),
    onTertiary = Color.White,
    tertiaryContainer = Color(0xFFF3E8FD),
    onTertiaryContainer = Color(0xFF3A0F5C),
    background = Color(0xFFF6F7F9),
    onBackground = Color(0xFF1C2128),
    surface = Color(0xFFF6F7F9),
    onSurface = Color(0xFF1C2128),
    surfaceVariant = Color(0xFFF1F3F6),
    onSurfaceVariant = Color(0xFF5D6772),
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Color(0xFFFAFBFC),
    surfaceContainer = Color.White,
    surfaceContainerHigh = Color(0xFFEEF1F5),
    surfaceContainerHighest = Color(0xFFE5E9EE),
    outline = Color(0xFF8A94A0),
    outlineVariant = Color(0xFFE3E6EA),
    error = Color(0xFFC92A2A),
    onError = Color.White,
)

// Reading Room: paper pages, bookcloth blue, oxblood ribbon (apps/web/src/ui/tokens.css :root), ADR-0174. On a phone the
// light mode uses darker ink, dim text and edges than the web's, which read too faint on the cream page (owner, 2026-12-11).
private val ReadingRoomLight = lightColorScheme(
    primary = Color(0xFF1F4F82),
    onPrimary = Color(0xFFFFF8E6),
    primaryContainer = Color(0xFFDDE6EF),
    onPrimaryContainer = Color(0xFF1A4472),
    secondary = Color(0xFF65553F),
    onSecondary = Color(0xFFFBF6EA),
    secondaryContainer = Color(0xFFF5E9BB),
    onSecondaryContainer = Color(0xFF2A2018),
    tertiary = Color(0xFFA8322B),
    onTertiary = Color(0xFFFFF6E4),
    tertiaryContainer = Color(0xFFF6DDD6),
    onTertiaryContainer = Color(0xFF5C1712),
    background = Color(0xFFEEE2C8),
    onBackground = Color(0xFF1F170F),
    surface = Color(0xFFEEE2C8),
    onSurface = Color(0xFF1F170F),
    surfaceVariant = Color(0xFFF4EBD6),
    onSurfaceVariant = Color(0xFF4A3B28),
    surfaceContainerLowest = Color(0xFFFFFDF6),
    surfaceContainerLow = Color(0xFFF8F1E2),
    surfaceContainer = Color(0xFFFBF6EA),
    surfaceContainerHigh = Color(0xFFF4EBD6),
    surfaceContainerHighest = Color(0xFFEDE2C8),
    outline = Color(0xFF9C845A),
    outlineVariant = Color(0xFFC4AE82),
    error = Color(0xFFA8322B),
    onError = Color(0xFFFFF6E4),
)

private val ReadingRoomDark = darkColorScheme(
    primary = Color(0xFF8FB4E0),
    onPrimary = Color(0xFF10192A),
    primaryContainer = Color(0xFF1C2B40),
    onPrimaryContainer = Color(0xFFA9C8EC),
    secondary = Color(0xFFB9A98C),
    onSecondary = Color(0xFF14100C),
    secondaryContainer = Color(0xFF33281A),
    onSecondaryContainer = Color(0xFFF0E4CA),
    tertiary = Color(0xFFD6685F),
    onTertiary = Color(0xFF2A0D0A),
    tertiaryContainer = Color(0xFF4A1E19),
    onTertiaryContainer = Color(0xFFF6D3CE),
    background = Color(0xFF14100C),
    onBackground = Color(0xFFF0E4CA),
    surface = Color(0xFF14100C),
    onSurface = Color(0xFFF0E4CA),
    surfaceVariant = Color(0xFF281F17),
    onSurfaceVariant = Color(0xFFB9A98C),
    surfaceContainerLowest = Color(0xFF14100C),
    surfaceContainerLow = Color(0xFF1A140F),
    surfaceContainer = Color(0xFF1F1812),
    surfaceContainerHigh = Color(0xFF281F17),
    surfaceContainerHighest = Color(0xFF33281A),
    outline = Color(0xFF8F7D60),
    outlineVariant = Color(0xFF4B3C2B),
    error = Color(0xFFE07A70),
    onError = Color(0xFF2A0D0A),
)

// After Hours (ADR-0181): ink-green paper and brass, with the same warm foreground across cover colors.
private val AfterHours = darkColorScheme(
    primary = Color(0xFFEFCA8D),
    onPrimary = Color(0xFF101E20),
    primaryContainer = Color(0xFF493B27),
    onPrimaryContainer = Color(0xFFFFE0AD),
    secondary = Color(0xFFD4C8AE),
    onSecondary = Color(0xFF182526),
    secondaryContainer = Color(0xFF2C3C3B),
    onSecondaryContainer = Color(0xFFE7D8BA),
    tertiary = Color(0xFFFFCB9C),
    onTertiary = Color(0xFF412714),
    tertiaryContainer = Color(0xFF4A3426),
    onTertiaryContainer = Color(0xFFFFDCC3),
    background = Color(0xFF101E20),
    onBackground = Color(0xFFFFF4DF),
    surface = Color(0xFF101E20),
    onSurface = Color(0xFFFFF4DF),
    surfaceVariant = Color(0xFF223333),
    onSurfaceVariant = Color(0xFFC4CCC5),
    surfaceContainerLowest = AfterHoursBar,
    surfaceContainerLow = Color(0xFF142324),
    surfaceContainer = Color(0xFF1B2C2D),
    surfaceContainerHigh = Color(0xFF243636),
    surfaceContainerHighest = Color(0xFF2D403F),
    outline = Color(0xFF778A83),
    outlineVariant = Color(0xFF394847),
    error = Color(0xFFFFAAA0),
    onError = Color(0xFF431D19),
)

@Composable
fun AfterHoursTheme(active: Boolean = true, content: @Composable () -> Unit) {
    val extras = Litara.extras
    val enabled = active && extras.readingRoom && extras.dark
    val colors = if (enabled) AfterHours else MaterialTheme.colorScheme
    val type = if (enabled) AfterHoursTypography else MaterialTheme.typography
    CompositionLocalProvider(LocalLitara provides if (enabled) AfterHoursExtras else extras) {
        MaterialTheme(colorScheme = colors, typography = type, content = content)
    }
}

@Composable
fun LitaraStatusBar() {
    val extras = Litara.extras
    if (extras.readingRoom) {
        val fill = if (extras.afterHours) Modifier.background(extras.leather2)
            else Modifier.background(Brush.verticalGradient(listOf(extras.leather, extras.leather2)))
        Box(
            Modifier.fillMaxWidth().windowInsetsTopHeight(WindowInsets.statusBars).then(fill),
        )
    }
}

@Composable
fun LitaraTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    /** Use the wallpaper-derived Material You palette instead of Clean's (Android 12+ only); Reading Room ignores it. */
    dynamicColor: Boolean = false,
    look: AppLook = AppLook.READING_ROOM,
    content: @Composable () -> Unit,
) {
    val readingRoom = look == AppLook.READING_ROOM
    val colorScheme: ColorScheme = when {
        readingRoom -> if (darkTheme) ReadingRoomDark else ReadingRoomLight
        dynamicColor && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> {
            val context = LocalContext.current
            if (darkTheme) dynamicDarkColorScheme(context) else dynamicLightColorScheme(context)
        }
        darkTheme -> CleanDark
        else -> CleanLight
    }
    val extras = litaraExtras(readingRoom, darkTheme)
    CompositionLocalProvider(LocalLitara provides extras) {
        MaterialTheme(
            colorScheme = colorScheme,
            typography = if (readingRoom) ReadingRoomTypography else LitaraTypography,
        ) {
            // Surface establishes the app background and the default LocalContentColor (onBackground),
            // so bare Text() renders in the foreground color instead of the Material default black.
            Surface(
                color = MaterialTheme.colorScheme.background,
                contentColor = MaterialTheme.colorScheme.onBackground,
                content = content,
            )
        }
    }
}
