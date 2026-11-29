package org.yakbd.runtime.engine

import java.io.File

/** An application text field before the insertion point, as the engine's edits leave it. */
class FakeSink : Sink {
    val text = StringBuilder()
    val events = ArrayList<String>()
    var enterInserts = ""

    override fun commitText(text: String) {
        require(text.isNotEmpty()) { "empty commit" }
        require(text.codePoints().noneMatch { Engine.isMarker(it) }) { "marker sent" }
        this.text.append(text)
        events += "commit $text"
    }

    override fun deleteBefore(codePoints: Int, utf16: Int) {
        val s = text.toString()
        val cut = s.offsetByCodePoints(s.length, -codePoints)
        require(s.length - cut == utf16) { "utf16 $utf16 != ${s.length - cut}" }
        text.setLength(cut)
        events += "delete $codePoints"
    }

    override fun platformBackspace(removedUtf16: Int) {
        val s = text.toString()
        if (s.isNotEmpty()) text.setLength(s.offsetByCodePoints(s.length, -1))
        events += "backspace"
    }

    override fun enter(): String {
        events += "enter"
        text.append(enterInserts)
        return enterInserts
    }

    override fun escape() {
        events += "escape"
    }

    override fun nextKeyboard() {
        events += "next"
    }
}

fun fixture(name: String): String =
    FakeSink::class.java.classLoader!!.getResource(name)!!.readText(Charsets.UTF_8)

class Rig(name: String, target: String = "androidime") {
    val sink = FakeSink()
    val engine = Engine(LayoutLoader.load(fixture(name), target), sink)
    var now = 1000L

    fun placed(id: String): PlacedKey = engine.placements(false).first { it.id == id }

    /** Taps placement [id] of the current layer [gap] ms after the previous tap. */
    fun tap(id: String, gap: Long = 1000) {
        now += gap
        engine.tap(placed(id), now)
    }

    fun taps(vararg ids: String) = ids.forEach { tap(it) }

    val text: String get() = sink.text.toString()
}

/** The touch runtime file yakbd compiled into the keyboard under test (system property yakbd.asset, set by the host). */
fun compiledAsset(): String = File(System.getProperty("yakbd.asset") ?: error("no yakbd.asset")).readText(Charsets.UTF_8)
