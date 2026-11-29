package org.yakbd.runtime.engine

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class LoaderTest {
    private val minimal = """{"touchRuntime":1,"target":"androidime","layout":{"id":"und","name":"x","language":"und"},
        "ui":{"returnKeyLabels":{},"popupColumns":1},"keys":{"a":{"input":{"text":"a"}}},
        "sets":[{"minDeviceWidth":0,"orientation":"any","layers":[{"id":"base","rows":[{"y":0,"h":1,
        "keys":[{"id":"a","key":"a","x":0,"w":1}]}]}]}],"deadKeys":{},"transforms":{"simple":[],"backspace":[]}}"""

    private fun refused(text: String): String =
        assertThrows(LayoutException::class.java) { LayoutLoader.load(text) }.message!!

    @Test
    fun minimalLoads() {
        val l = LayoutLoader.load(minimal)
        assertEquals(1, l.sets.size)
        assertEquals("a", l.sets[0].layers[0].rows[0].keys[0].key)
    }

    @Test
    fun refusesOtherVersionsAndTargets() {
        assertTrue(refused(minimal.replace("\"touchRuntime\":1", "\"touchRuntime\":2")).contains("touchRuntime 2"))
        assertTrue(refused(minimal.replace("\"touchRuntime\":1,", "")).contains("touchRuntime"))
        // Version and target are checked before anything else.
        assertTrue(refused("""{"touchRuntime":3}""").contains("touchRuntime 3"))
        assertTrue(refused(minimal.replace("androidime", "ios")).contains("target \"ios\""))
        LayoutLoader.load(minimal.replace("androidime", "ios"), "ios")
        refused("[1]")
        refused("{")
    }

    @Test
    fun refusesBrokenReferences() {
        fun bad(from: String, to: String) {
            val t = minimal.replace(from, to)
            check(t != minimal) { from }
            refused(t)
        }
        bad("\"key\":\"a\"", "\"key\":\"b\"")
        bad("{\"input\":{\"text\":\"a\"}}", "{\"input\":{\"deadKey\":\"d\"}}")
        bad("{\"input\":{\"text\":\"a\"}}", "{\"longPress\":[\"a\"],\"longPressDefault\":1}")
        bad("{\"input\":{\"text\":\"a\"}}", "{\"multiTap\":[\"z\"]}")
        bad("{\"input\":{\"text\":\"a\"}}", "{\"flicks\":[{\"direction\":\"n\",\"key\":\"z\"}]}")
        bad("{\"input\":{\"text\":\"a\"}}", "{\"layer\":\"shift\"}")
        bad("\"id\":\"base\"", "\"id\":\"other\"")
        bad("\"id\":\"base\"", "\"id\":\"base\",\"returnLayer\":\"x\"")
        bad("{\"id\":\"a\",\"key\":\"a\",\"x\":0,\"w\":1}", "{\"id\":\"a\",\"key\":\"a\",\"x\":0,\"w\":1},{\"id\":\"a\",\"key\":\"a\",\"x\":0,\"w\":1}")
        bad("\"orientation\":\"any\"", "\"orientation\":\"up\"")
        bad("\"x\":0", "\"x\":2")
        bad("\"popupColumns\":1", "\"popupColumns\":0")
        bad("\"deadKeys\":{}", "\"deadKeys\":{\"d\":{\"spacing\":\"\",\"entries\":[],\"noMatch\":\"emitAll\"}}")
        bad("\"simple\":[]", "\"simple\":[[]]")
        bad("\"simple\":[]", "\"simple\":[[{\"from\":\"\",\"to\":\"x\"}]]")
        bad("\"deadKeys\":{}", "\"deadKeys\":{},\"hardware\":{\"states\":[{\"mods\":[],\"keys\":{}},{\"mods\":[],\"keys\":{}}]}")
        bad("\"deadKeys\":{}", "\"deadKeys\":{},\"hardware\":{\"states\":[{\"mods\":[\"meta\"],\"keys\":{}}]}")
    }

    @Test
    fun theCompiledLayoutLoads() {
        val l = LayoutLoader.load(compiledAsset())
        assertEquals("androidime", l.target)
        assertTrue(l.sets[0].layers.any { it.id == "base" })
        val e = Engine(l, FakeSink())
        assertTrue(e.placements(true).isNotEmpty())
    }

    @Test
    fun theSpecCaseLoads() {
        val l = LayoutLoader.load(fixture("spec-androidime-hardware.json"))
        assertEquals(4, l.hardware.size)
        assertEquals(setOf("KEYCODE_NUMPAD_1"), l.hardware[0].numLock)
    }
}
