package org.yakbd.runtime.engine

/** A placement with its rectangle as fractions of the keyboard's width (x, w) and height (y, h). */
class PlacedKey(
    val id: String,
    val key: Key,
    val row: Int,
    val x: Double,
    val y: Double,
    val w: Double,
    val h: Double,
) {
    fun contains(px: Double, py: Double): Boolean = px >= x && px < x + w && py >= y && py < y + h
    val centerX: Double get() = x + w / 2
    val centerY: Double get() = y + h / 2
}

object Geometry {
    /** Millimetres of a width in density-independent pixels (targets/touch-runtime.md §2.1). */
    fun widthMm(widthDp: Double): Double = widthDp * 25.4 / 160.0

    /**
     * The index of the set for a keyboard [widthDp] wide in the given orientation (§2.1): the candidates have
     * `minDeviceWidth` ≤ W and the orientation or `any`; the largest width wins, then the one that names the
     * orientation, then the first in file order; with no candidate the first set.
     */
    fun chooseSet(layout: Layout, widthDp: Double, landscape: Boolean): Int {
        val w = widthMm(widthDp)
        val o = if (landscape) "landscape" else "portrait"
        var best = -1
        for ((i, s) in layout.sets.withIndex()) {
            if (s.minDeviceWidth > w || (s.orientation != o && s.orientation != "any")) continue
            if (best < 0) { best = i; continue }
            val b = layout.sets[best]
            if (s.minDeviceWidth > b.minDeviceWidth ||
                (s.minDeviceWidth == b.minDeviceWidth && s.orientation == o && b.orientation == "any")
            ) best = i
        }
        return if (best < 0) 0 else best
    }

    /**
     * The placements of [layer] with their rectangles. With [hideNextKeyboard] every placement of a key with
     * function `nextKeyboard` is left out and its width goes to the `space` key of the row, else its right
     * neighbour, else its left neighbour (§3.2); the keys between it and the one that grows move over to close
     * the hole.
     */
    fun place(layout: Layout, layer: Layer, hideNextKeyboard: Boolean): List<PlacedKey> {
        val out = ArrayList<PlacedKey>()
        for ((r, row) in layer.rows.withIndex()) {
            val xs = row.keys.map { it.x }.toMutableList()
            val ws = row.keys.map { it.w }.toMutableList()
            val alive = row.keys.map { true }.toMutableList()
            if (hideNextKeyboard) {
                for (i in row.keys.indices) {
                    if (layout.keys.getValue(row.keys[i].key).function != "nextKeyboard") continue
                    alive[i] = false
                    val hw = ws[i]
                    val live = row.keys.indices.filter { alive[it] }
                    val space = live.firstOrNull { layout.keys.getValue(row.keys[it].key).function == "space" }
                    val to = space ?: live.firstOrNull { it > i } ?: live.lastOrNull { it < i } ?: continue
                    if (to > i) {
                        // Keys between move left; the receiver starts where they now end and grows.
                        for (j in i + 1 until to) if (alive[j]) xs[j] -= hw
                        xs[to] -= hw
                        ws[to] += hw
                    } else {
                        // Keys between move right; the receiver grows to the right.
                        for (j in to + 1 until i) if (alive[j]) xs[j] += hw
                        ws[to] += hw
                    }
                }
            }
            for (i in row.keys.indices) if (alive[i]) {
                val p = row.keys[i]
                out += PlacedKey(p.id, layout.keys.getValue(p.key), r, xs[i], row.y, ws[i], row.h)
            }
        }
        return out
    }
}
