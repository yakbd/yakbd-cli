package org.yakbd.runtime.engine

import kotlin.math.atan2
import kotlin.math.hypot
import kotlin.math.roundToInt

/** Where the engine's edits go: the input connection on Android, a fake in tests. Text never holds markers. */
interface Sink {
    /** Insert [text] (non-empty) at the insertion point. */
    fun commitText(text: String)

    /** Delete [codePoints] code points (that are [utf16] UTF-16 units) before the insertion point. */
    fun deleteBefore(codePoints: Int, utf16: Int)

    /**
     * The platform's own backspace. [removedUtf16] is the UTF-16 length of the character the engine's context
     * dropped with it, 0 when the context was empty.
     */
    fun platformBackspace(removedUtf16: Int)

    /** The field's Return action; returns the text it inserted (a newline, or "" for an editor action). */
    fun enter(): String

    fun escape()

    fun nextKeyboard()
}

/**
 * The machine of targets/touch-runtime.md §4–§6: dead keys (SPEC §14.2), literal transforms on the runtime's own
 * context, layer switching, multi-tap, long-press choices, flicks and the physical-key map. Plain Kotlin.
 */
class Engine(val layout: Layout, private val sink: Sink) {
    companion object {
        const val MULTI_TAP_MS = 400L
        const val CONTEXT_RESET_CHARS = 64
        private const val CONTEXT_KEEP = 1024
        private const val BACKSPACE = 0x08

        fun isMarker(cp: Int): Boolean = cp in 0xFDD0..0xFDEF

        fun codePoints(s: String): List<Int> = s.codePoints().toArray().toList()

        fun string(cps: List<Int>): String {
            val b = StringBuilder()
            for (c in cps) b.appendCodePoint(c)
            return b.toString()
        }

        private fun utf16(cps: List<Int>): Int = cps.sumOf { Character.charCount(it) }

        /**
         * The flick direction of a touch that moved by ([dx], [dy]) screen pixels (y grows downwards) on a key
         * [keyHeight] pixels high: null when it moved no more than half the key's height.
         */
        fun flickDirection(dx: Double, dy: Double, keyHeight: Double): Direction? {
            if (hypot(dx, dy) <= keyHeight / 2) return null
            val sector = Math.floorMod((Math.toDegrees(atan2(-dy, dx)) / 45.0).roundToInt(), 8)
            return arrayOf(
                Direction.E, Direction.NE, Direction.N, Direction.NW,
                Direction.W, Direction.SW, Direction.S, Direction.SE,
            )[sector]
        }
    }

    /** What goes into the dead-key machine. */
    private sealed class X {
        data class Text(val text: String) : X()
        data class Dead(val id: String) : X()
        object Backspace : X()
    }

    private class MultiTap(val first: Key, val cx: Double, val cy: Double, var time: Long, var sent: Int, var taps: Int)

    var setIndex = 0
        private set
    var layerId = "base"
        private set

    /** The pending dead key, or null. */
    var pendingDeadKey: String? = null
        private set

    private var context = ArrayList<Int>()
    private var multiTap: MultiTap? = null
    private var sent = 0

    val set: KeySet get() = layout.sets[setIndex]
    val layer: Layer get() = set.layer(layerId) ?: set.layer("base")!!

    /** The context as the engine knows it, markers included. */
    val contextText: String get() = string(context)

    fun placements(hideNextKeyboard: Boolean): List<PlacedKey> = Geometry.place(layout, layer, hideNextKeyboard)

    /** Use set [index]; the layer starts again at `base`. */
    fun selectSet(index: Int) {
        setIndex = index
        layerId = "base"
        multiTap = null
    }

    /** The Return key's label for a field action (`default`, `go`, `search`, …). */
    fun returnLabel(action: String): String =
        layout.returnKeyLabels[action] ?: layout.returnKeyLabels["default"] ?: "⏎"

    /** The long-press choices of [key] in rows of `popupColumns`. */
    fun popupRows(key: Key): List<List<String>> = key.longPress.chunked(layout.popupColumns)

    /**
     * The text or selection changed in a way the engine did not cause: the context becomes the last 64 characters
     * of [textBefore] (no markers), and a multi-tap sequence ends.
     */
    fun resetContext(textBefore: String) {
        var cps = codePoints(textBefore)
        if (cps.size > CONTEXT_RESET_CHARS) cps = cps.subList(cps.size - CONTEXT_RESET_CHARS, cps.size)
        if (cps.isNotEmpty() && cps[0] in 0xDC00..0xDFFF) cps = cps.subList(1, cps.size) // cut pair
        context = ArrayList(cps)
        multiTap = null
    }

    /** A tap on placement [p] at time [timeMs]: a plain press, or the next tap of a multi-tap sequence. */
    fun tap(p: PlacedKey, timeMs: Long) {
        val seq = multiTap
        if (seq != null && timeMs - seq.time <= MULTI_TAP_MS && p.contains(seq.cx, seq.cy)) {
            seq.taps++
            val i = seq.taps - 2
            deleteVisible(seq.sent)
            val k = if (i < seq.first.multiTap.size) {
                layout.keys.getValue(seq.first.multiTap[i])
            } else {
                seq.taps = 1
                seq.first
            }
            seq.sent = press(k)
            seq.time = timeMs
            return
        }
        multiTap = null
        val k = p.key
        val s = press(k)
        if (k.multiTap.isNotEmpty() && k.input != Input.Action(ActionKind.NEXT_KEYBOARD)) {
            multiTap = MultiTap(k, p.centerX, p.centerY, timeMs, s, 1)
        }
    }

    /** A flick on [p] in [dir]: presses the flick's key, or is a tap when the key has none for [dir]. */
    fun flick(p: PlacedKey, dir: Direction, timeMs: Long) {
        val target = p.key.flicks[dir] ?: return tap(p, timeMs)
        multiTap = null
        press(layout.keys.getValue(target))
    }

    /** The long-press choice [keyId] was released on. */
    fun choose(keyId: String) {
        multiTap = null
        press(layout.keys.getValue(keyId))
    }

    /**
     * A physical key down (§6): [name] is the key code name (`KEYCODE_A`), [mods] exactly the modifiers on.
     * Returns true when the map has it (the event is consumed), false to pass it to the application.
     */
    fun hardwareKey(name: String, mods: Set<Mod>, numLock: Boolean): Boolean {
        val st = layout.hardware.firstOrNull { it.mods == mods } ?: return false
        val bound = st.keys[name] ?: return false
        if (name in st.numLock && !numLock) return false
        multiTap = null
        input(bound)
        return true
    }

    /** Press key K (§4): its input, then its layer switch. Returns the code points it sent, net of deletions. */
    private fun press(k: Key): Int {
        sent = 0
        val ended = input(k.input)
        if (!ended) {
            val target = k.layer ?: layer.returnLayer
            if (target != null && set.layer(target) != null) layerId = target
        }
        return sent
    }

    /** Feed an input; true when the press ended there (next keyboard). */
    private fun input(i: Input?): Boolean {
        when (i) {
            null -> {}
            is Input.Text -> machine(if (i.text == "\b") X.Backspace else X.Text(i.text))
            is Input.Dead -> machine(X.Dead(i.id))
            is Input.Action -> when (i.action) {
                ActionKind.BACKSPACE -> machine(X.Backspace)
                ActionKind.ENTER -> {
                    endDeadKey()
                    context.addAll(codePoints(sink.enter()))
                }
                ActionKind.ESCAPE -> {
                    endDeadKey()
                    sink.escape()
                }
                ActionKind.NEXT_KEYBOARD -> {
                    endDeadKey()
                    sink.nextKeyboard()
                    return true
                }
            }
        }
        return false
    }

    // SPEC §14.2.
    private fun machine(x: X) {
        if (x is X.Text && x.text.isEmpty()) return
        val d = pendingDeadKey
        if (d == null) {
            if (x is X.Dead) pendingDeadKey = x.id else give(x)
            return
        }
        val dk = layout.deadKeys.getValue(d)
        val entry = dk.entries.firstOrNull { matches(it.base, x) }
        if (entry != null) {
            when (val r = entry.result) {
                is DeadIn.Dead -> pendingDeadKey = r.id
                is DeadIn.Text -> {
                    pendingDeadKey = null
                    emit(r.text)
                }
            }
            return
        }
        pendingDeadKey = null
        val t: X = if (x is X.Dead) X.Text(layout.deadKeys.getValue(x.id).spacing) else x
        when (dk.noMatch) {
            NoMatch.EMIT_BOTH -> { emit(dk.spacing); give(t) }
            NoMatch.EMIT_TEXT -> give(t)
            NoMatch.EMIT_SPACING -> emit(dk.spacing)
            NoMatch.EMIT_NOTHING -> {}
        }
    }

    private fun matches(base: DeadIn, x: X): Boolean = when (base) {
        is DeadIn.Dead -> x is X.Dead && x.id == base.id
        is DeadIn.Text -> if (base.text == "\b") x is X.Backspace else x is X.Text && x.text == base.text
    }

    /** enter, escape and nextKeyboard end a pending dead key as noMatch with T = nothing. */
    private fun endDeadKey() {
        val d = pendingDeadKey ?: return
        pendingDeadKey = null
        val dk = layout.deadKeys.getValue(d)
        if (dk.noMatch == NoMatch.EMIT_BOTH || dk.noMatch == NoMatch.EMIT_SPACING) emit(dk.spacing)
    }

    private fun give(x: X) {
        when (x) {
            is X.Text -> emit(x.text)
            is X.Backspace -> backspaceAction()
            is X.Dead -> {}
        }
    }

    /** Emit text: U+0008 alone is the backspace action; other text goes to the context and the simple groups. */
    private fun emit(text: String) {
        if (text.isEmpty()) return
        if (text == "\b") return backspaceAction()
        val next = ArrayList(context)
        next.addAll(codePoints(text))
        runGroups(next, layout.simple)
        apply(next)
    }

    private fun backspaceAction() {
        val next = ArrayList(context)
        if (runGroups(next, layout.backspace)) apply(next) else platformBackspace()
    }

    /** Run transform groups on [c] in place; true when any rule applied. */
    private fun runGroups(c: ArrayList<Int>, groups: List<List<Rule>>): Boolean {
        var any = false
        for (g in groups) {
            for (r in g) {
                val from = codePoints(r.from)
                if (!endsWith(c, from)) continue
                repeat(from.size) { c.removeAt(c.size - 1) }
                c.addAll(codePoints(r.to))
                any = true
                break
            }
        }
        return any
    }

    private fun endsWith(c: List<Int>, s: List<Int>): Boolean {
        if (s.size > c.size) return false
        val off = c.size - s.size
        for (i in s.indices) if (c[off + i] != s[i]) return false
        return true
    }

    /** Make the application's text match context [next]: delete what differs at the end, commit the rest. */
    private fun apply(next: ArrayList<Int>) {
        val old = context.filter { !isMarker(it) }
        val new = next.filter { !isMarker(it) }
        var p = 0
        while (p < old.size && p < new.size && old[p] == new[p]) p++
        val del = old.size - p
        if (del > 0) sink.deleteBefore(del, utf16(old.subList(p, old.size)))
        val add = new.subList(p, new.size)
        if (add.isNotEmpty()) sink.commitText(string(add))
        sent += add.size - del
        context = next
        if (context.size > CONTEXT_KEEP) context = ArrayList(context.subList(context.size - CONTEXT_KEEP, context.size))
    }

    /** The platform's backspace: the last character of the context goes, with the markers next to it. */
    private fun platformBackspace() {
        while (context.isNotEmpty() && isMarker(context.last())) context.removeAt(context.size - 1)
        var removed = 0
        if (context.isNotEmpty()) {
            removed = Character.charCount(context.removeAt(context.size - 1))
            while (context.isNotEmpty() && isMarker(context.last())) context.removeAt(context.size - 1)
            sent -= 1
        }
        sink.platformBackspace(removed)
    }

    /** Delete [n] characters before the insertion point (what a previous multi-tap sent), markers among them. */
    private fun deleteVisible(n: Int) {
        if (n <= 0) return
        var left = n
        val gone = ArrayList<Int>()
        while (left > 0 && context.isNotEmpty()) {
            val c = context.removeAt(context.size - 1)
            if (!isMarker(c)) { gone.add(c); left-- }
        }
        // Characters the context no longer holds (cut at its start) are deleted as single units.
        sink.deleteBefore(n, utf16(gone) + left)
    }
}
