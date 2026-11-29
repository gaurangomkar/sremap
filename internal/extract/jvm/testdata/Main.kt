package com.shop.cart

import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO
import io.ktor.client.plugins.HttpTimeout
import io.ktor.server.engine.embeddedServer
import io.ktor.server.netty.Netty
import io.ktor.server.routing.*
import io.lettuce.core.RedisClient

const val REDIS_URL = "redis://cache:6379"

fun main() {
    val port = System.getenv("PORT")?.toInt() ?: 8080
    val redis = RedisClient.create(REDIS_URL)
    val client = HttpClient(CIO) {
        install(HttpTimeout) { requestTimeoutMillis = 5000 }
    }
    embeddedServer(Netty, port = port) {
        routing {
            get("/healthz") { call.respondText("ok") }
            route("/api/cart") {
                get("{id}") { }
                post { }
            }
        }
    }.start(wait = true)
}
