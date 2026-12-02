package com.litara.feature.litara

import com.litara.feature.player.AutoSearch

/**
 * Matches words against names the app already holds, for what the server cannot search, such as shelf names.
 * Every word must appear somewhere in the fields; case, accents and extra spaces are ignored.
 */
fun matchesSearch(query: String, fields: List<String>): Boolean {
    val term = AutoSearch.normalize(query)
    if (term.isEmpty()) return true
    val text = AutoSearch.normalize(fields.joinToString(" "))
    return term.split(' ').all { it in text }
}
