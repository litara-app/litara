package com.litara.ui

import android.graphics.Bitmap
import android.graphics.drawable.BitmapDrawable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.Hyphens
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import coil.ImageLoader
import coil.compose.AsyncImage
import coil.compose.AsyncImagePainter
import coil.imageLoader
import coil.request.ImageRequest

/** The colour a title gets, worked out as the web app works it out, so a book looks the same in both. */
fun coverHue(title: String): Int {
    var hue = 0
    var i = 0
    while (i < title.length) {
        hue = (hue * 31 + title[i].code) % 360
        i += Character.charCount(title.codePointAt(i))
    }
    return hue
}

/** A CSS `hsl()` colour, with [saturation] and [lightness] from 0 to 1. */
private fun hsl(hue: Int, saturation: Float, lightness: Float) = Color.hsl((hue % 360).toFloat(), saturation, lightness)

/**
 * A book's cover. A cover with the title on it is drawn until the real one has loaded, so a book that has no
 * cover image, or whose image cannot be fetched, shows its name instead of a blank. [model] may be null or empty
 * when there is no image to ask for.
 */
@Composable
fun CoverArt(
    model: Any?,
    title: String,
    author: String?,
    description: String?,
    modifier: Modifier,
    loader: ImageLoader? = null,
    onBitmap: ((Bitmap?) -> Unit)? = null,
) {
    val image = model.takeUnless { it == "" }
    val context = LocalContext.current
    val request = if (image != null && onBitmap != null) {
        // The featured backdrop samples the cover from this same decode on a worker thread.
        remember(context, image) { ImageRequest.Builder(context).data(image).allowHardware(false).build() }
    } else image
    var loaded by remember(image) { mutableStateOf(false) }
    Box(modifier.background(MaterialTheme.colorScheme.surfaceVariant)) {
        if (!loaded && title.isNotBlank()) TitleCover(title, author)
        // Asked for even without an image, so that the description is there for a screen reader.
        AsyncImage(
            model = request,
            imageLoader = loader ?: context.imageLoader,
            contentDescription = description,
            contentScale = ContentScale.Crop,
            onState = { state ->
                loaded = state is AsyncImagePainter.State.Success
                onBitmap?.invoke(((state as? AsyncImagePainter.State.Success)?.result?.drawable as? BitmapDrawable)?.bitmap)
            },
            modifier = Modifier.fillMaxSize(),
        )
    }
}

/** The drawn cover: the title at the top and the author's last name at the foot. */
@Composable
private fun TitleCover(title: String, author: String?) {
    val hue = coverHue(title)
    // Decoration: the name is said by the text beside the cover, or by the cover's own description.
    BoxWithConstraints(
        Modifier.fillMaxSize()
            .background(Brush.linearGradient(listOf(hsl(hue, 0.52f, 0.40f), hsl(hue + 35, 0.58f, 0.20f)), Offset.Zero, Offset.Infinite))
            .clearAndSetSemantics {},
    ) {
        val width: Dp = maxWidth
        // Sized from the cover, not from the person's text size: this is part of a picture.
        val (titleSize, authorSize) = with(LocalDensity.current) {
            maxOf(width * 0.13f, 7.dp).toSp() to maxOf(width * 0.085f, 5.dp).toSp()
        }
        Column(Modifier.fillMaxSize().padding(horizontal = width * 0.09f, vertical = width * 0.11f), verticalArrangement = Arrangement.SpaceBetween) {
            Text(
                title,
                style = TextStyle(fontFamily = FontFamily.Serif, fontWeight = FontWeight.Bold, fontSize = titleSize, lineHeight = titleSize * 1.1f,
                    hyphens = Hyphens.Auto, lineBreak = LineBreak.Paragraph),
                color = Color.White, maxLines = 5, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false),
            )
            val last = author?.trim()?.substringAfterLast(' ').orEmpty()
            if (last.isNotEmpty()) {
                Text(
                    last.uppercase(),
                    style = TextStyle(fontFamily = FontFamily.Serif, fontSize = authorSize, letterSpacing = authorSize * 0.08f),
                    color = Color.White.copy(alpha = 0.85f), maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}
