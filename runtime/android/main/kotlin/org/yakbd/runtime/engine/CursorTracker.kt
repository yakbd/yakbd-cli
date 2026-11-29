package org.yakbd.runtime.engine

/**
 * Tells the runtime's own edits from changes it did not cause. The runtime reports the cursor position (UTF-16
 * units) each of its edits should leave; the editor reports selections, possibly late and several edits at once.
 * A reported collapsed selection at one of the expected positions is the runtime's own; anything else is external.
 * The edits of one batch (one key press) leave one expected position: the editor reports only where it ended.
 */
class CursorTracker {
    private var known = 0
    private val expected = ArrayDeque<Int>()

    /** Typing starts in a field with the selection starting at [selStart]. */
    fun start(selStart: Int) {
        known = selStart
        expected.clear()
    }

    private var batch: Int? = null

    /** Where the cursor is after the edits sent so far. */
    val position: Int get() = batch ?: expected.lastOrNull() ?: known

    /** An edit was sent that leaves the cursor at [pos]. */
    fun expect(pos: Int) {
        if (batch != null) batch = pos else if (pos != position) expected.addLast(pos)
    }

    /** The edits up to [endBatch] are one batch. */
    fun beginBatch() {
        batch = position
    }

    fun endBatch() {
        val end = batch ?: return
        batch = null
        expect(end)
    }

    /** The editor reports a selection; true when it is a change the runtime did not cause. */
    fun update(selStart: Int, selEnd: Int): Boolean {
        val i = if (selStart == selEnd) expected.indexOf(selStart) else -1
        if (i >= 0) {
            repeat(i + 1) { expected.removeFirst() }
            known = selStart
            return false
        }
        val same = expected.isEmpty() && selStart == known
        expected.clear()
        known = selStart
        return !same
    }
}
