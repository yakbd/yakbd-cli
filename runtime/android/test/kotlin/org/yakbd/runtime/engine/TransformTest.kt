package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Test

// targets/touch-runtime.md §5.
class TransformTest {
    private fun typed(vararg ids: String): Rig = Rig("transforms.json").also { it.taps(*ids) }

    @Test
    fun markerOnlyEmissionSendsNothing() {
        val r = typed("m")
        assertEquals(emptyList<String>(), r.sink.events)
        assertEquals("﷐", r.engine.contextText)
    }

    @Test
    fun ruleWithMarker() {
        val r = typed("m", "a")
        assertEquals("â", r.text)
        assertEquals(listOf("commit â"), r.sink.events)
        assertEquals("aâ", typed("a", "m", "a").text)
        assertEquals("a", typed("a").text)
    }

    @Test
    fun groupsRunInOrder() {
        val r = typed("a", "b")
        assertEquals("C", r.text)
        assertEquals("C", r.engine.contextText)
        assertEquals(listOf("commit a", "delete 1", "commit C"), r.sink.events)
    }

    @Test
    fun lengthsInCodePoints() {
        val r = typed("smile", "smile")
        assertEquals("😺", r.text)
        assertEquals(listOf("commit 😀", "delete 1", "commit 😺"), r.sink.events)
    }

    @Test
    fun backspaceGroups() {
        val r = typed("x")
        assertEquals("y", r.text)
        assertEquals("﷑y", r.engine.contextText)
        r.tap("bksp")
        assertEquals("", r.text)
        assertEquals("", r.engine.contextText)
        assertEquals(listOf("commit y", "delete 1"), r.sink.events)
    }

    @Test
    fun platformBackspaceWithoutARule() {
        val r = Rig("transforms.json")
        r.engine.resetContext("y")
        r.tap("bksp")
        assertEquals(listOf("backspace"), r.sink.events)
        assertEquals("", r.engine.contextText)
        // The markers next to the removed character go with it, on both sides.
        val before = typed("a", "m", "b", "bksp")
        assertEquals("a", before.engine.contextText)
        val after = typed("a", "b", "m", "bksp")
        assertEquals("", after.engine.contextText) // "ab" became "C"; C and the marker after it go
        assertEquals("", after.text)
        // An empty context still sends the platform's backspace.
        assertEquals(listOf("backspace"), typed("bksp").sink.events)
    }

    @Test
    fun contextReset() {
        val r = Rig("transforms.json")
        r.engine.resetContext("hello")
        r.taps("m", "a")
        assertEquals("helloâ", r.engine.contextText)
        r.engine.resetContext("x".repeat(100))
        assertEquals("x".repeat(64), r.engine.contextText)
        r.engine.resetContext("😀".repeat(70))
        assertEquals("😀".repeat(64), r.engine.contextText)
        r.engine.resetContext("\uDE00abc")
        assertEquals("abc", r.engine.contextText)
    }
}
