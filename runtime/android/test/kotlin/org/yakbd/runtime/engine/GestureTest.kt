package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

// targets/touch-runtime.md §4: layer switches, multi-tap, long press, flicks.
class GestureTest {
    @Test
    fun layerAndReturnLayer() {
        val r = Rig("gestures.json")
        r.tap("shift")
        assertEquals("shift", r.engine.layerId)
        r.tap("A")
        assertEquals("A", r.text)
        assertEquals("base", r.engine.layerId)
        r.tap("sym")
        assertEquals("symbols", r.engine.layerId)
        assertEquals(emptyList<String>(), r.sink.events.drop(1))
    }

    @Test
    fun doubleTapShiftIsCapsLock() {
        val r = Rig("gestures.json")
        r.tap("shift")
        r.tap("unshift", 200)
        assertEquals("caps", r.engine.layerId)
        r.taps("A", "A")
        assertEquals("AA", r.text)
        assertEquals("caps", r.engine.layerId)
        // Too slow: the second tap is a plain press of unshift.
        val slow = Rig("gestures.json")
        slow.tap("shift")
        slow.tap("unshift", 401)
        assertEquals("base", slow.engine.layerId)
    }

    @Test
    fun multiTapCycles() {
        val r = Rig("gestures.json")
        r.tap("q")
        val seen = ArrayList<String>()
        seen += r.text
        repeat(4) {
            r.tap("q", 300)
            seen += r.text
        }
        assertEquals(listOf("q", "w", "e", "q", "w"), seen)
        assertEquals(
            listOf("commit q", "delete 1", "commit w", "delete 1", "commit e", "delete 1", "commit q", "delete 1", "commit w"),
            r.sink.events,
        )
    }

    @Test
    fun multiTapWindowIs400ms() {
        val r = Rig("gestures.json")
        r.tap("q")
        r.tap("q", 400)
        assertEquals("w", r.text)
        val s = Rig("gestures.json")
        s.tap("q")
        s.tap("q", 401)
        assertEquals("qq", s.text)
    }

    @Test
    fun onlyKeysWithMultiTapStartASequence() {
        val r = Rig("gestures.json")
        r.tap("a")
        r.tap("a", 100)
        assertEquals("aa", r.text)
        val s = Rig("gestures.json")
        s.tap("q")
        s.tap("a", 100)
        s.tap("q", 100)
        assertEquals("qaq", s.text)
    }

    @Test
    fun multiTapContinuesAcrossALayerSwitch() {
        val r = Rig("gestures.json")
        r.tap("sym")
        r.tap("one")
        r.tap("one", 100)
        assertEquals("2", r.text)
        assertEquals("base", r.engine.layerId)
        // "a" of base is where "one" was: the sequence goes on, past its end, with "one" again.
        r.tap("a", 100)
        assertEquals("1", r.text)
        r.tap("a", 100)
        assertEquals("2", r.text)
    }

    @Test
    fun longPress() {
        val r = Rig("gestures.json")
        val lp = r.placed("lp").key
        assertEquals(listOf(listOf("x", "y"), listOf("z", "u"), listOf("v")), r.engine.popupRows(lp))
        assertEquals(1, lp.longPressDefault)
        r.engine.choose("y")
        assertEquals("y", r.text)
    }

    @Test
    fun aChosenKeyEndsAMultiTapSequence() {
        val r = Rig("gestures.json")
        r.tap("q")
        r.engine.flick(r.placed("k"), Direction.N, r.now + 50)
        r.tap("q", 100)
        assertEquals("qKq", r.text)
        val s = Rig("gestures.json")
        s.tap("q")
        s.engine.choose("x")
        s.tap("q", 100)
        assertEquals("qxq", s.text)
    }

    @Test
    fun flicks() {
        val r = Rig("gestures.json")
        r.engine.flick(r.placed("k"), Direction.N, 1)
        assertEquals("K", r.text)
        r.engine.flick(r.placed("k"), Direction.S, 2) // no flick that way: a tap
        assertEquals("Kk", r.text)
        r.engine.flick(r.placed("k"), Direction.E, 3)
        assertEquals("symbols", r.engine.layerId)
    }

    @Test
    fun flickDirection() {
        val h = 40.0
        assertNull(Engine.flickDirection(0.0, -20.0, h))
        assertNull(Engine.flickDirection(14.0, 14.0, h))
        assertEquals(Direction.N, Engine.flickDirection(0.0, -21.0, h))
        assertEquals(Direction.NE, Engine.flickDirection(30.0, -30.0, h))
        assertEquals(Direction.E, Engine.flickDirection(30.0, 5.0, h))
        assertEquals(Direction.SE, Engine.flickDirection(30.0, 30.0, h))
        assertEquals(Direction.S, Engine.flickDirection(-5.0, 30.0, h))
        assertEquals(Direction.SW, Engine.flickDirection(-30.0, 30.0, h))
        assertEquals(Direction.W, Engine.flickDirection(-30.0, 0.0, h))
        assertEquals(Direction.NW, Engine.flickDirection(-30.0, -30.0, h))
    }

    @Test
    fun nextKeyboardEndsThePressWithoutALayerSwitch() {
        val r = Rig("gestures.json")
        r.tap("shift")
        r.tap("globe")
        assertEquals("shift", r.engine.layerId)
        assertEquals(listOf("next"), r.sink.events)
    }

    @Test
    fun returnLabelAndSetChoiceReset() {
        val r = Rig("gestures.json")
        assertEquals("Go", r.engine.returnLabel("go"))
        assertEquals("⏎", r.engine.returnLabel("search"))
        r.tap("sym")
        r.engine.selectSet(0)
        assertEquals("base", r.engine.layerId)
    }
}
