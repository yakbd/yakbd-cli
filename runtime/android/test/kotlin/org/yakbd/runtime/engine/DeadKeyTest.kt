package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

// SPEC §14.2 through targets/touch-runtime.md §4.
class DeadKeyTest {
    private fun typed(vararg ids: String): Rig = Rig("dead.json").also { it.taps(*ids) }

    @Test
    fun combines() {
        assertEquals("á", typed("acute", "a").text)
        assertEquals("àé", typed("grave", "a", "acute", "e").text)
    }

    @Test
    fun pendingShowsNothing() {
        val r = typed("q", "acute")
        assertEquals("q", r.text)
        assertEquals("acute", r.engine.pendingDeadKey)
    }

    @Test
    fun noMatchValues() {
        assertEquals("´x", typed("acute", "x").text)   // emitBoth
        assertEquals("x", typed("grave", "x").text)    // emitText
        assertEquals("^", typed("circ", "e").text)     // emitSpacing
        assertEquals("", typed("tilde", "e").text)     // emitNothing
        assertEquals("ñ", typed("tilde", "n").text)
        assertNull(typed("tilde", "e").engine.pendingDeadKey)
    }

    @Test
    fun chainedDeadKeys() {
        val r = typed("acute", "acute")
        assertEquals("dacute", r.engine.pendingDeadKey)
        r.tap("o")
        assertEquals("ő", r.text)
        assertEquals("˝x", typed("acute", "acute", "x").text)
    }

    @Test
    fun aDeadKeyWithoutEntryIsItsSpacing() {
        // T = spacing(tilde); tilde does not become pending.
        val r = typed("grave", "tilde")
        assertEquals("~", r.text)
        assertNull(r.engine.pendingDeadKey)
        r.tap("n")
        assertEquals("~n", r.text)
        assertEquals("´~", typed("acute", "tilde").text)
    }

    @Test
    fun explicitNothingLeavesTheDeadKeyPending() {
        val r = typed("acute", "empty")
        assertEquals("acute", r.engine.pendingDeadKey)
        r.tap("a")
        assertEquals("á", r.text)
    }

    @Test
    fun backspaceIsInput() {
        // An entry with base U+0008.
        assertEquals("q`", typed("q", "grave", "bksp").text)
        // emitBoth: the spacing, then the backspace action deletes it.
        val both = typed("q", "acute", "bksp")
        assertEquals("q", both.text)
        assertEquals(listOf("commit q", "commit ´", "backspace"), both.sink.events)
        // emitText: the backspace action alone.
        assertEquals("", typed("q", "ring", "bksp").text)
        // emitSpacing: only the spacing.
        assertEquals("q^", typed("q", "circ", "bksp").text)
        // emitNothing: nothing.
        assertEquals("q", typed("q", "tilde", "bksp").text)
        // A result of U+0008 is the backspace action.
        assertEquals("", typed("q", "circ", "x").text)
    }

    @Test
    fun enterEscapeAndNextKeyboardEndAPendingDeadKey() {
        val a = typed("acute", "enter")
        assertEquals(listOf("commit ´", "enter"), a.sink.events)
        assertNull(a.engine.pendingDeadKey)
        assertEquals(listOf("escape"), typed("ring", "esc").sink.events)
        assertEquals(listOf("commit ^", "next"), typed("circ", "globe").sink.events)
        assertEquals(listOf("next"), typed("tilde", "globe").sink.events)
        assertEquals(listOf("enter"), typed("grave", "enter").sink.events)
        assertEquals(listOf("commit ˝", "enter"), typed("acute", "acute", "enter").sink.events)
    }

    @Test
    fun aNewlineFromEnterJoinsTheContext() {
        val r = Rig("dead.json")
        r.sink.enterInserts = "\n"
        r.taps("q", "enter")
        assertEquals("q\n", r.engine.contextText)
    }
}
