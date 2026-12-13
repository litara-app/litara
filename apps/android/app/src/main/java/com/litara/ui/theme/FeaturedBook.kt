package com.litara.ui.theme

import android.graphics.Bitmap
import android.graphics.Color as PixelColor
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import com.litara.ui.CoverArt
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** A single After Hours feature. The art fades to ink before the text, even with a bright cover. */
@Composable
internal fun FeaturedBook(
    url: String?,
    loader: ImageLoader,
    title: String,
    author: String?,
    description: String?,
    modifier: Modifier = Modifier,
    /** Drawn over the cover, inside its frame. */
    onCover: @Composable BoxScope.() -> Unit = {},
    content: @Composable ColumnScope.() -> Unit,
) {
    var bitmap by remember(url, loader) { mutableStateOf<Bitmap?>(null) }
    val backdrop = key(bitmap) {
        val source = bitmap
        produceState<ImageBitmap?>(null) {
            if (source != null) value = withContext(Dispatchers.Default) { blurCover(source).asImageBitmap() }
        }.value
    }
    val ink = MaterialTheme.colorScheme.background
    val foil = Litara.extras.foil
    Box(modifier.fillMaxWidth()) {
        if (backdrop != null) {
            Canvas(Modifier.matchParentSize()) {
                val height = minOf(size.height, 215.dp.toPx())
                drawImage(
                    backdrop,
                    dstSize = IntSize(size.width.roundToInt(), height.roundToInt()),
                    filterQuality = FilterQuality.Medium,
                )
                drawRect(
                    Brush.verticalGradient(
                        0f to ink.copy(alpha = 0.24f),
                        0.55f to ink.copy(alpha = 0.43f),
                        1f to ink,
                        endY = height,
                    ),
                    size = Size(size.width, height),
                )
            }
        }
        Column(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 16.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            val frame = RoundedCornerShape(6.dp)
            Box(
                Modifier.size(124.dp, 186.dp).shadow(9.dp, frame, clip = false).border(1.dp, foil.copy(alpha = 0.65f), frame)
                    .padding(4.dp).clip(RoundedCornerShape(3.dp)),
            ) {
                CoverArt(
                    model = url, title = title, author = author, description = description, loader = loader,
                    modifier = Modifier.fillMaxSize(), onBitmap = { bitmap = it },
                )
                onCover()
            }
            content()
        }
    }
}

private const val ART_SAMPLE = 24
private const val BLUR_RADIUS = 4

/** Two bounded passes soften the 24 x 24 sample. Keeping the result small avoids a screen-sized blur texture. */
private fun blurCover(source: Bitmap): Bitmap {
    val sample = Bitmap.createScaledBitmap(source, ART_SAMPLE, ART_SAMPLE, true)
    val pixels = IntArray(ART_SAMPLE * ART_SAMPLE)
    sample.getPixels(pixels, 0, ART_SAMPLE, 0, 0, ART_SAMPLE, ART_SAMPLE)
    val softened = IntArray(pixels.size)
    blurPass(pixels, softened, horizontal = true)
    blurPass(softened, pixels, horizontal = false)
    return Bitmap.createBitmap(pixels, ART_SAMPLE, ART_SAMPLE, Bitmap.Config.ARGB_8888)
}

private fun blurPass(input: IntArray, output: IntArray, horizontal: Boolean) {
    val count = BLUR_RADIUS * 2 + 1
    for (y in 0 until ART_SAMPLE) {
        for (x in 0 until ART_SAMPLE) {
            var red = 0
            var green = 0
            var blue = 0
            for (offset in -BLUR_RADIUS..BLUR_RADIUS) {
                val index = if (horizontal) y * ART_SAMPLE + (x + offset).coerceIn(0, ART_SAMPLE - 1)
                    else (y + offset).coerceIn(0, ART_SAMPLE - 1) * ART_SAMPLE + x
                val pixel = input[index]
                red += PixelColor.red(pixel)
                green += PixelColor.green(pixel)
                blue += PixelColor.blue(pixel)
            }
            output[y * ART_SAMPLE + x] = PixelColor.rgb(red / count, green / count, blue / count)
        }
    }
}
