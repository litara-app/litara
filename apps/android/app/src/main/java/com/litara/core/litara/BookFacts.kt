package com.litara.core.litara

import kotlinx.serialization.Serializable
import java.math.BigDecimal
import java.math.RoundingMode

/** An ebook's effective details (ADR-0047), of which the title page shows the page count, ISBN and others' rating. */
@Serializable
data class LEditionDetails(
    val editionId: String,
    val pageCount: Long? = null,
    val isbn: String? = null,
    /** Other readers' average, 0 to 5, and how many ratings it is from (ADR-0168). */
    val publicRating: Double? = null,
    val publicRatingCount: Long? = null,
    /** Set when the edition is linked to a Hardcover book, which the rating is then credited to. */
    val hardcoverId: String? = null,
)

@Serializable
data class LRecordingDetails(val recordingId: String, val isbn: String? = null)

/** What the title page shows from its books' details (ADR-0184): the first value any of them has, as the web does. */
data class BookFacts(val pages: Long? = null, val isbn: String? = null, val rating: Double? = null, val ratingCount: Long? = null, val hardcover: Boolean = false) {
    companion object {
        fun of(editions: List<LEditionDetails>, recordings: List<LRecordingDetails>): BookFacts {
            val rated = editions.firstOrNull { it.publicRating != null }
            return BookFacts(
                pages = editions.firstNotNullOfOrNull { it.pageCount },
                isbn = editions.firstNotNullOfOrNull { it.isbn?.takeIf(String::isNotBlank) } ?: recordings.firstNotNullOfOrNull { it.isbn?.takeIf(String::isNotBlank) },
                rating = rated?.publicRating,
                ratingCount = rated?.publicRatingCount,
                hardcover = rated?.hardcoverId != null,
            )
        }
    }
}

/** An average with at most three decimals, trailing zeros dropped: 4.060975 is "4.061", 4.5 is "4.5". */
fun averageWords(value: Double): String = BigDecimal(value).setScale(3, RoundingMode.HALF_UP).stripTrailingZeros().toPlainString()
