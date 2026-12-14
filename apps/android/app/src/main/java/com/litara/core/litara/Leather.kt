package com.litara.core.litara

/** How many leather bindings an author without a photo can get (ADR-0179). */
const val LEATHERS = 8

/**
 * A stable binding for an author name: FNV-1a over the trimmed, lower-cased name's code points, as the web's
 * leatherIndex does, so an author has the same colour in both apps (ADR-0179, ADR-0184).
 */
fun leatherIndex(name: String): Int {
    var h = 0x811c9dc5.toInt()
    val s = name.trim().lowercase()
    var i = 0
    while (i < s.length) {
        val c = s.codePointAt(i)
        h = (h xor c) * 0x01000193
        i += Character.charCount(c)
    }
    return (h.toUInt() % LEATHERS.toUInt()).toInt()
}
