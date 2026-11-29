package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Test

class JsonTest {
    @Test
    fun values() {
        val v = Json.parse(""" { "a": [1, -0.5, 2.5e2, true, false, null], "b": {}, "c": [] } """) as Map<*, *>
        assertEquals(listOf(1.0, -0.5, 250.0, true, false, null), v["a"])
        assertEquals(emptyMap<String, Any>(), v["b"])
        assertEquals(emptyList<Any>(), v["c"])
        assertEquals(listOf("a", "b", "c"), v.keys.toList())
        assertNull(Json.parse("null"))
    }

    @Test
    fun stringEscapes() {
        assertEquals("\"\\/\b\u000C\n\r\t", Json.parse("\"\\\"\\\\\\/\\b\\f\\n\\r\\t\""))
        assertEquals("é\u0000", Json.parse("\"\\u00e9\\u0000\""))
        assertEquals("😀", Json.parse("\"\\ud83d\\uDE00\""))
        assertEquals("😀﷐", Json.parse("\"😀﷐\""))
    }

    @Test
    fun errors() {
        for (bad in listOf(
            "", "{", "[1,]", "{\"a\":1,}", "{\"a\" 1}", "[1] x", "01", "1.", "1e", "-", "tru", "\"abc",
            "\"\\x\"", "\"\\ud83d\"", "\"\\ude00\"", "\"\\ud83dx\"", "\"a\u0001\"", "{\"a\":1,\"a\":2}", "{1:2}",
        )) {
            assertThrows(bad, JsonException::class.java) { Json.parse(bad) }
        }
    }
}
