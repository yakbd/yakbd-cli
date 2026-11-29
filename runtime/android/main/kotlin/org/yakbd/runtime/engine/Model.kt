package org.yakbd.runtime.engine

/** The touch runtime file (touchRuntime 1) as the runtime holds it. */
class Layout(
    val target: String,
    val id: String,
    val name: String,
    val language: String,
    val returnKeyLabels: Map<String, String>,
    val popupColumns: Int,
    val keys: Map<String, Key>,
    val sets: List<KeySet>,
    val deadKeys: Map<String, DeadKey>,
    val simple: List<List<Rule>>,
    val backspace: List<List<Rule>>,
    val hardware: List<HardwareState>,
)

/** What a key press feeds into the dead-key machine. */
sealed class Input {
    data class Text(val text: String) : Input()
    data class Dead(val id: String) : Input()
    data class Action(val action: ActionKind) : Input()
}

enum class ActionKind { BACKSPACE, ENTER, ESCAPE, NEXT_KEYBOARD }

enum class Direction { N, NE, E, SE, S, SW, W, NW }

class Key(
    val id: String,
    val label: String?,
    val hint: String?,
    val function: String?,
    val input: Input?,
    val layer: String?,
    val longPress: List<String>,
    val longPressDefault: Int?,
    val multiTap: List<String>,
    val flicks: Map<Direction, String>,
)

class KeySet(val minDeviceWidth: Int, val orientation: String, val layers: List<Layer>) {
    fun layer(id: String): Layer? = layers.firstOrNull { it.id == id }
}

class Layer(val id: String, val returnLayer: String?, val rows: List<Row>)

class Row(val y: Double, val h: Double, val keys: List<Placement>)

class Placement(val id: String, val key: String, val x: Double, val w: Double)

/** A dead-key entry's base or result: text, or a dead key. */
sealed class DeadIn {
    data class Text(val text: String) : DeadIn()
    data class Dead(val id: String) : DeadIn()
}

class DeadEntry(val base: DeadIn, val result: DeadIn)

enum class NoMatch { EMIT_BOTH, EMIT_TEXT, EMIT_SPACING, EMIT_NOTHING }

class DeadKey(val spacing: String, val entries: List<DeadEntry>, val noMatch: NoMatch)

class Rule(val from: String, val to: String)

enum class Mod { SHIFT, CAPS, CTRL, ALT_L, ALT_R }

class HardwareState(val mods: Set<Mod>, val keys: Map<String, Input>, val numLock: Set<String>)

/** A file the runtime refuses, with a message for the error text and the log. */
class LayoutException(message: String) : Exception(message)

/** Reads a touch runtime file and checks it (version, target, shape, the reference rules of §8). */
object LayoutLoader {
    const val VERSION = 1

    fun load(text: String, target: String = "androidime"): Layout {
        val root = try {
            Json.parse(text)
        } catch (e: JsonException) {
            throw LayoutException(e.message ?: "JSON error")
        }
        val top = root as? Map<*, *> ?: throw LayoutException("the file is not a JSON object")
        // Version and target first, so a file for another runtime is named as such.
        val version = top["touchRuntime"]
        if (version !is Double || version != VERSION.toDouble()) {
            throw LayoutException("touchRuntime ${show(version)} is not supported (this runtime reads $VERSION)")
        }
        val fileTarget = top["target"]
        if (fileTarget != target) {
            throw LayoutException("the file is for target ${show(fileTarget)}, this runtime is $target")
        }
        return P(top).layout()
    }

    private fun show(v: Any?): String = when (v) {
        is String -> "\"$v\""
        is Double -> if (v == Math.floor(v) && !v.isInfinite()) v.toLong().toString() else v.toString()
        null -> "(none)"
        else -> v.toString()
    }

    private class P(val top: Map<*, *>) {
        fun bad(where: String, what: String): Nothing = throw LayoutException("$where: $what")

        fun obj(v: Any?, where: String): Map<*, *> = v as? Map<*, *> ?: bad(where, "expected an object")
        fun arr(v: Any?, where: String): List<*> = v as? List<*> ?: bad(where, "expected an array")
        fun str(v: Any?, where: String): String = v as? String ?: bad(where, "expected a string")
        fun num(v: Any?, where: String): Double = v as? Double ?: bad(where, "expected a number")
        fun int(v: Any?, where: String): Int {
            val d = num(v, where)
            if (d != Math.floor(d) || d < 0 || d > 1e6) bad(where, "expected a non-negative integer")
            return d.toInt()
        }
        fun optStr(m: Map<*, *>, k: String, where: String): String? = m[k]?.let { str(it, "$where.$k") }
        fun fraction(v: Any?, where: String): Double {
            val d = num(v, where)
            if (d < 0 || d > 1) bad(where, "expected a fraction 0..1")
            return d
        }

        fun layout(): Layout {
            val lay = obj(top["layout"], "layout")
            val ui = obj(top["ui"], "ui")
            val labels = obj(ui["returnKeyLabels"], "ui.returnKeyLabels").entries
                .associate { (k, v) -> k as String to str(v, "ui.returnKeyLabels.$k") }
            val cols = int(ui["popupColumns"], "ui.popupColumns")
            if (cols < 1) bad("ui.popupColumns", "must be at least 1")
            val keys = obj(top["keys"], "keys").entries.associate { (k, v) -> k as String to key(k, v) }
            val sets = arr(top["sets"], "sets").mapIndexed { i, v -> set(v, "sets[$i]") }
            if (sets.isEmpty()) bad("sets", "no set")
            val dead = obj(top["deadKeys"], "deadKeys").entries.associate { (k, v) -> k as String to deadKey(k, v) }
            val tr = obj(top["transforms"], "transforms")
            val simple = groups(tr["simple"], "transforms.simple")
            val bksp = groups(tr["backspace"], "transforms.backspace")
            val hw = top["hardware"]?.let { h ->
                arr(obj(h, "hardware")["states"], "hardware.states").mapIndexed { i, v -> state(v, "hardware.states[$i]") }
            } ?: emptyList()
            val l = Layout(
                target = top["target"] as String,
                id = str(lay["id"], "layout.id"),
                name = str(lay["name"], "layout.name"),
                language = str(lay["language"], "layout.language"),
                returnKeyLabels = labels,
                popupColumns = cols,
                keys = keys, sets = sets, deadKeys = dead, simple = simple, backspace = bksp, hardware = hw,
            )
            checkReferences(l)
            return l
        }

        fun input(v: Any?, where: String): Input {
            val m = obj(v, where)
            if (m.size != 1) bad(where, "expected exactly one of text, deadKey, action")
            m["text"]?.let { return Input.Text(str(it, "$where.text")) }
            m["deadKey"]?.let { return Input.Dead(str(it, "$where.deadKey")) }
            m["action"]?.let {
                return Input.Action(
                    when (str(it, "$where.action")) {
                        "backspace" -> ActionKind.BACKSPACE
                        "enter" -> ActionKind.ENTER
                        "escape" -> ActionKind.ESCAPE
                        "nextKeyboard" -> ActionKind.NEXT_KEYBOARD
                        else -> bad("$where.action", "unknown action \"$it\"")
                    }
                )
            }
            bad(where, "expected text, deadKey or action")
        }

        fun key(id: Any?, v: Any?): Key {
            val w = "keys.$id"
            val m = obj(v, w)
            val flicks = LinkedHashMap<Direction, String>()
            m["flicks"]?.let { f ->
                arr(f, "$w.flicks").forEachIndexed { i, e ->
                    val fm = obj(e, "$w.flicks[$i]")
                    val dir = when (str(fm["direction"], "$w.flicks[$i].direction")) {
                        "n" -> Direction.N; "ne" -> Direction.NE; "e" -> Direction.E; "se" -> Direction.SE
                        "s" -> Direction.S; "sw" -> Direction.SW; "w" -> Direction.W; "nw" -> Direction.NW
                        else -> bad("$w.flicks[$i].direction", "unknown direction")
                    }
                    flicks[dir] = str(fm["key"], "$w.flicks[$i].key")
                }
            }
            return Key(
                id = id as String,
                label = optStr(m, "label", w),
                hint = optStr(m, "hint", w),
                function = optStr(m, "function", w),
                input = m["input"]?.let { input(it, "$w.input") },
                layer = optStr(m, "layer", w),
                longPress = m["longPress"]?.let { lp -> arr(lp, "$w.longPress").mapIndexed { i, e -> str(e, "$w.longPress[$i]") } } ?: emptyList(),
                longPressDefault = m["longPressDefault"]?.let { int(it, "$w.longPressDefault") },
                multiTap = m["multiTap"]?.let { mt -> arr(mt, "$w.multiTap").mapIndexed { i, e -> str(e, "$w.multiTap[$i]") } } ?: emptyList(),
                flicks = flicks,
            )
        }

        fun set(v: Any?, w: String): KeySet {
            val m = obj(v, w)
            val o = str(m["orientation"], "$w.orientation")
            if (o != "portrait" && o != "landscape" && o != "any") bad("$w.orientation", "unknown orientation \"$o\"")
            val layers = arr(m["layers"], "$w.layers").mapIndexed { i, lv ->
                val lw = "$w.layers[$i]"
                val lm = obj(lv, lw)
                Layer(
                    id = str(lm["id"], "$lw.id"),
                    returnLayer = optStr(lm, "returnLayer", lw),
                    rows = arr(lm["rows"], "$lw.rows").mapIndexed { r, rv ->
                        val rw = "$lw.rows[$r]"
                        val rm = obj(rv, rw)
                        Row(
                            y = fraction(rm["y"], "$rw.y"),
                            h = fraction(rm["h"], "$rw.h"),
                            keys = arr(rm["keys"], "$rw.keys").mapIndexed { k, pv ->
                                val pw = "$rw.keys[$k]"
                                val pm = obj(pv, pw)
                                Placement(
                                    str(pm["id"], "$pw.id"), str(pm["key"], "$pw.key"),
                                    fraction(pm["x"], "$pw.x"), fraction(pm["w"], "$pw.w"),
                                )
                            },
                        )
                    },
                )
            }
            return KeySet(int(m["minDeviceWidth"], "$w.minDeviceWidth"), o, layers)
        }

        fun deadIn(v: Any?, w: String): DeadIn {
            val m = obj(v, w)
            if (m.size != 1) bad(w, "expected exactly one of text, deadKey")
            m["text"]?.let { return DeadIn.Text(str(it, "$w.text")) }
            m["deadKey"]?.let { return DeadIn.Dead(str(it, "$w.deadKey")) }
            bad(w, "expected text or deadKey")
        }

        fun deadKey(id: Any?, v: Any?): DeadKey {
            val w = "deadKeys.$id"
            val m = obj(v, w)
            val nm = when (str(m["noMatch"], "$w.noMatch")) {
                "emitBoth" -> NoMatch.EMIT_BOTH
                "emitText" -> NoMatch.EMIT_TEXT
                "emitSpacing" -> NoMatch.EMIT_SPACING
                "emitNothing" -> NoMatch.EMIT_NOTHING
                else -> bad("$w.noMatch", "unknown value")
            }
            val entries = arr(m["entries"], "$w.entries").mapIndexed { i, e ->
                val em = obj(e, "$w.entries[$i]")
                DeadEntry(deadIn(em["base"], "$w.entries[$i].base"), deadIn(em["result"], "$w.entries[$i].result"))
            }
            return DeadKey(str(m["spacing"], "$w.spacing"), entries, nm)
        }

        fun groups(v: Any?, w: String): List<List<Rule>> = arr(v, w).mapIndexed { g, gv ->
            val rules = arr(gv, "$w[$g]").mapIndexed { r, rv ->
                val rm = obj(rv, "$w[$g][$r]")
                val from = str(rm["from"], "$w[$g][$r].from")
                if (from.isEmpty()) bad("$w[$g][$r].from", "empty")
                Rule(from, str(rm["to"], "$w[$g][$r].to"))
            }
            if (rules.isEmpty()) bad("$w[$g]", "empty group")
            rules
        }

        fun state(v: Any?, w: String): HardwareState {
            val m = obj(v, w)
            val mods = arr(m["mods"], "$w.mods").map {
                when (str(it, "$w.mods")) {
                    "shift" -> Mod.SHIFT; "caps" -> Mod.CAPS; "ctrl" -> Mod.CTRL
                    "altL" -> Mod.ALT_L; "altR" -> Mod.ALT_R
                    else -> bad("$w.mods", "unknown modifier \"$it\"")
                }
            }
            val keys = obj(m["keys"], "$w.keys").entries.associate { (k, kv) -> k as String to input(kv, "$w.keys.$k") }
            val numLock = m["numLock"]?.let { n -> arr(n, "$w.numLock").map { str(it, "$w.numLock") } } ?: emptyList()
            return HardwareState(mods.toSet(), keys, numLock.toSet())
        }

        // targets/touch-runtime.md §8.
        fun checkReferences(l: Layout) {
            fun keyRef(id: String, w: String) { if (id !in l.keys) bad(w, "unknown key \"$id\"") }
            fun deadRef(id: String, w: String) { if (id !in l.deadKeys) bad(w, "unknown dead key \"$id\"") }
            fun inputRef(i: Input?, w: String) { if (i is Input.Dead) deadRef(i.id, w) }
            for (k in l.keys.values) {
                val w = "keys.${k.id}"
                k.longPress.forEach { keyRef(it, "$w.longPress") }
                k.multiTap.forEach { keyRef(it, "$w.multiTap") }
                k.flicks.values.forEach { keyRef(it, "$w.flicks") }
                inputRef(k.input, "$w.input")
                k.longPressDefault?.let { if (it >= k.longPress.size) bad("$w.longPressDefault", "not an index of longPress") }
            }
            for ((id, d) in l.deadKeys) for (e in d.entries) {
                for (x in listOf(e.base, e.result)) if (x is DeadIn.Dead) deadRef(x.id, "deadKeys.$id.entries")
            }
            for ((i, s) in l.sets.withIndex()) {
                val w = "sets[$i]"
                val ids = s.layers.map { it.id }
                if ("base" !in ids) bad(w, "no layer base")
                if (ids.toSet().size != ids.size) bad(w, "duplicate layer ids")
                for (layer in s.layers) {
                    val lw = "$w.layers.${layer.id}"
                    layer.returnLayer?.let { if (it !in ids) bad("$lw.returnLayer", "unknown layer \"$it\"") }
                    val pids = HashSet<String>()
                    for (row in layer.rows) for (p in row.keys) {
                        keyRef(p.key, "$lw.${p.id}")
                        if (!pids.add(p.id)) bad(lw, "duplicate placement id \"${p.id}\"")
                        l.keys.getValue(p.key).layer?.let { if (it !in ids) bad("$lw.${p.id}", "unknown layer \"$it\"") }
                    }
                }
            }
            for ((i, st) in l.hardware.withIndex()) {
                st.keys.values.forEach { inputRef(it, "hardware.states[$i]") }
                if (l.hardware.subList(0, i).any { it.mods == st.mods }) bad("hardware.states[$i]", "duplicate mods")
            }
        }
    }
}
