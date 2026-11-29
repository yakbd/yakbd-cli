package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Test

class GeometryTest {
    private val geo = LayoutLoader.load(fixture("geometry.json"))

    // dp for a width in millimetres: mm × 160 / 25.4.
    private fun dp(mm: Double) = mm * 160 / 25.4

    @Test
    fun widthInMillimetres() {
        assertEquals(50.8, Geometry.widthMm(320.0), 1e-9)
    }

    @Test
    fun chooseSet() {
        assertEquals(0, Geometry.chooseSet(geo, dp(49.9), false))
        // Same width: the one that names the orientation wins.
        assertEquals(1, Geometry.chooseSet(geo, dp(50.001), false))
        assertEquals(2, Geometry.chooseSet(geo, dp(50.001), true))
        assertEquals(3, Geometry.chooseSet(geo, dp(100.001), true))
        // Two sets with the same width and orientation: the first in file order.
        assertEquals(4, Geometry.chooseSet(geo, dp(150.0), false))
        // No candidate: the first set.
        assertEquals(0, Geometry.chooseSet(LayoutLoader.load(fixture("geometry-none.json")), dp(100.0), false))
    }

    private fun rects(hide: Boolean) = Geometry.place(geo, geo.sets[0].layers[0], hide)
        .associate { it.id to listOf(it.x, it.w) }

    private fun assertRect(r: Map<String, List<Double>>, id: String, x: Double, w: Double) {
        assertEquals("$id x", x, r.getValue(id)[0], 1e-9)
        assertEquals("$id w", w, r.getValue(id)[1], 1e-9)
    }

    @Test
    fun placementsAsGiven() {
        val r = rects(false)
        assertEquals(12, r.size)
        assertRect(r, "globe", 0.0, 0.1)
        assertRect(r, "globe#4", 0.7, 0.3)
        val p = Geometry.place(geo, geo.sets[0].layers[0], false).first { it.id == "d" }
        assertEquals(0.5, p.y, 1e-9)
        assertEquals(0.25, p.h, 1e-9)
    }

    @Test
    fun hiddenNextKeyboardKeysGiveTheirWidthAway() {
        val r = rects(true)
        assertEquals(8, r.size)
        // To the row's space key; the key between moves over.
        assertRect(r, "a", 0.0, 0.2)
        assertRect(r, "space", 0.2, 0.6)
        assertRect(r, "b", 0.8, 0.2)
        // No space, no right neighbour: the left neighbour.
        assertRect(r, "c", 0.0, 1.0)
        // No space: the right neighbour.
        assertRect(r, "d", 0.0, 1.0)
        // Space on the left: the keys between move right.
        assertRect(r, "e", 0.0, 0.2)
        assertRect(r, "space#2", 0.2, 0.6)
        assertRect(r, "f", 0.8, 0.2)
    }
}
