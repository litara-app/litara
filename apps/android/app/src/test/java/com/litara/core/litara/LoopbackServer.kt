package com.litara.core.litara

import okhttp3.HttpUrl
import okhttp3.mockwebserver.MockWebServer
import java.net.InetAddress

// MockWebServer listens on one address, but its url() names "localhost", which resolves to both 127.0.0.1 and ::1
// on Linux. After a test drops a connection on purpose, OkHttp marks that route failed and the next call tries
// ::1, where nothing listens. Binding and addressing 127.0.0.1 keeps a single route on every OS.

/** Starts this server on IPv4 loopback. */
fun MockWebServer.startLoopback(): MockWebServer = apply { start(InetAddress.getByName("127.0.0.1"), 0) }

/** The server's URL for [path], addressed by IP so there is exactly one route. */
fun MockWebServer.loopbackUrl(path: String): HttpUrl = url(path).newBuilder().host("127.0.0.1").build()
