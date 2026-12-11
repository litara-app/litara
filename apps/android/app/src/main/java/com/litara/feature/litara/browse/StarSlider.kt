package com.litara.feature.litara.browse

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.StarHalf
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.outlined.StarOutline
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.changedToUp
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp
import kotlin.math.roundToInt

/** Half stars across the row, counting from 1 at its left edge; 0 when the finger is left of it. */
internal fun halvesAt(x: Float, width: Float): Int =
    if (x < 0f) 0 else ((x / width * MAX_HALVES).toInt() + 1).coerceIn(1, MAX_HALVES)

private const val MAX_HALVES = 10

/**
 * Five stars to touch or drag along: the stars follow the finger in half-star steps, and the rating is saved once
 * when it lifts. Dragging off the left edge clears it. TalkBack reaches the same scores by adjusting it as a slider,
 * and speaks [label] with the score [describe] gives (null when unrated) rather than a percentage.
 */
@Composable
fun StarSlider(halves: Int?, enabled: Boolean, label: String, describe: (Int?) -> String, onRate: (Int?) -> Unit, modifier: Modifier = Modifier) {
    var dragging by remember { mutableStateOf<Int?>(null) }
    val shown = dragging ?: halves ?: 0
    // Gold, never the theme's blue or grey (ADR-0174).
    val tint = com.litara.ui.theme.Litara.extras.star
    val rate = { v: Int -> if (enabled && v != (halves ?: 0)) onRate(v.takeIf { it > 0 }) }
    Row(
        modifier.width(STAR_SIZE * 5).height(STAR_SIZE)
            .pointerInput(enabled, halves) {
                if (!enabled) return@pointerInput
                awaitEachGesture {
                    val down = awaitFirstDown()
                    val width = size.width.toFloat()
                    dragging = halvesAt(down.position.x, width)
                    down.consume()
                    while (true) {
                        val change = awaitPointerEvent().changes.firstOrNull { it.id == down.id } ?: break
                        if (change.changedToUp()) break
                        dragging = halvesAt(change.position.x, width)
                        change.consume()
                    }
                    val result = dragging
                    dragging = null
                    if (result != null) rate(result)
                }
            }
            .semantics {
                contentDescription = label
                stateDescription = describe(shown.takeIf { it > 0 })
                progressBarRangeInfo = ProgressBarRangeInfo(shown / 2f, 0f..5f, steps = MAX_HALVES - 1)
                setProgress { v -> rate((v * 2).roundToInt().coerceIn(0, MAX_HALVES)); enabled }
            },
    ) {
        (1..5).forEach { n ->
            val filled = shown - (n - 1) * 2
            Icon(
                if (filled >= 2) Icons.Filled.Star else if (filled == 1) Icons.AutoMirrored.Filled.StarHalf else Icons.Outlined.StarOutline,
                contentDescription = null, tint = tint, modifier = Modifier.size(STAR_SIZE),
            )
        }
    }
}

private val STAR_SIZE = 48.dp
