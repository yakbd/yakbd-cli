package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CursorTrackerTest {
    @Test
    fun ownEditsReportedLate() {
        val t = CursorTracker()
        t.start(5)
        t.expect(6)
        t.expect(7) // a second press before the editor reported the first
        assertEquals(7, t.position)
        assertFalse(t.update(6, 6))
        assertFalse(t.update(7, 7))
        assertEquals(7, t.position)
    }

    @Test
    fun severalEditsReportedOnce() {
        val t = CursorTracker()
        t.start(0)
        t.expect(1)
        t.expect(0)
        t.expect(2) // an astral character: two UTF-16 units
        assertFalse(t.update(2, 2))
    }

    @Test
    fun externalChanges() {
        val t = CursorTracker()
        t.start(5)
        assertTrue(t.update(3, 3)) // the cursor moved
        assertFalse(t.update(3, 3)) // the same position again
        assertFalse(t.update(3, 6)) // a selection from the same start
        assertTrue(t.update(4, 6))
        t.expect(5)
        assertTrue(t.update(9, 9)) // not where the runtime's edit left it
        assertEquals(9, t.position)
    }

    @Test
    fun aBatchLeavesOneExpectedPosition() {
        val t = CursorTracker()
        t.start(5)
        t.beginBatch()
        t.expect(4) // a multi-tap deletes …
        t.expect(5) // … and commits back to the same place
        t.endBatch()
        assertTrue(t.update(4, 4)) // the user moved the caret: not the runtime's
        t.beginBatch()
        t.expect(5)
        t.expect(6)
        t.endBatch()
        t.beginBatch()
        t.expect(7)
        t.endBatch()
        assertFalse(t.update(6, 6))
        assertFalse(t.update(7, 7))
    }

    @Test
    fun anEditThatKeepsThePosition() {
        val t = CursorTracker()
        t.start(4)
        t.expect(4)
        assertFalse(t.update(4, 4))
    }
}
