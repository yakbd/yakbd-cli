package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

// docs/touch-runtime.md §6, on the schema case androidime-hardware.json of target/touchrt.
class HardwareTest {
    private val none = emptySet<Mod>()

    @Test
    fun exactModsAndKeyCodeNames() {
        val r = Rig("spec-androidime-hardware.json")
        val e = r.engine
        assertTrue(e.hardwareKey("KEYCODE_A", none, false))
        assertTrue(e.hardwareKey("KEYCODE_A", setOf(Mod.SHIFT), false))
        assertTrue(e.hardwareKey("KEYCODE_K", setOf(Mod.CAPS), false))
        assertTrue(e.hardwareKey("KEYCODE_A", setOf(Mod.ALT_R), false))
        assertEquals("aAKá", r.text)
        assertFalse(e.hardwareKey("KEYCODE_A", setOf(Mod.SHIFT, Mod.CAPS), false))
        assertFalse(e.hardwareKey("KEYCODE_A", setOf(Mod.CTRL), false))
        assertFalse(e.hardwareKey("KEYCODE_B", none, false))
        assertEquals("aAKá", r.text)
    }

    @Test
    fun emptyTextIsSwallowed() {
        val r = Rig("spec-androidime-hardware.json")
        assertTrue(r.engine.hardwareKey("KEYCODE_K", setOf(Mod.ALT_R), false))
        assertEquals(emptyList<String>(), r.sink.events)
    }

    @Test
    fun numLock() {
        val r = Rig("spec-androidime-hardware.json")
        assertFalse(r.engine.hardwareKey("KEYCODE_NUMPAD_1", none, false))
        assertTrue(r.engine.hardwareKey("KEYCODE_NUMPAD_1", none, true))
        assertEquals("1", r.text)
    }

    @Test
    fun deadKeysTransformsAndNoLayerSwitch() {
        val r = Rig("spec-androidime-hardware.json")
        r.engine.hardwareKey("KEYCODE_EQUALS", none, false)
        r.engine.hardwareKey("KEYCODE_A", none, false)
        assertEquals("á", r.text)
        r.tap("mk")
        r.engine.hardwareKey("KEYCODE_A", none, false)
        assertEquals("áâ", r.text)
        // On the shift layer (returnLayer base) a physical key does not switch back.
        r.tap("shift")
        r.engine.hardwareKey("KEYCODE_A", none, false)
        assertEquals("shift", r.engine.layerId)
    }

    @Test
    fun aPhysicalKeyEndsAMultiTapSequence() {
        val r = Rig("spec-androidime-hardware.json")
        r.tap("shift")
        r.now += 50
        r.engine.hardwareKey("KEYCODE_A", none, false)
        r.tap("unshift", 50)
        assertEquals("base", r.engine.layerId)
    }
}
