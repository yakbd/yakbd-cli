package org.yakbd.runtime.engine

/** A JSON parse error, with the character offset where it happened. */
class JsonException(message: String) : Exception(message)

/**
 * A small JSON reader (RFC 8259). Values come back as: [Map] (insertion order kept) for objects, [List] for
 * arrays, [String], [Double] for numbers, [Boolean], and `null`. A duplicate object member is an error.
 */
object Json {
    fun parse(text: String): Any? {
        val r = Reader(text)
        r.skipSpace()
        val v = r.value()
        r.skipSpace()
        if (r.pos != text.length) r.fail("trailing characters")
        return v
    }

    private class Reader(val s: String) {
        var pos = 0

        fun fail(what: String): Nothing = throw JsonException("JSON: $what at offset $pos")

        fun skipSpace() {
            while (pos < s.length) {
                val c = s[pos]
                if (c == ' ' || c == '\t' || c == '\n' || c == '\r') pos++ else break
            }
        }

        fun value(): Any? {
            if (pos >= s.length) fail("unexpected end")
            return when (val c = s[pos]) {
                '{' -> obj()
                '[' -> array()
                '"' -> string()
                't' -> word("true", true)
                'f' -> word("false", false)
                'n' -> word("null", null)
                else -> if (c == '-' || c in '0'..'9') number() else fail("unexpected '$c'")
            }
        }

        fun word(w: String, v: Any?): Any? {
            if (!s.startsWith(w, pos)) fail("bad literal")
            pos += w.length
            return v
        }

        fun obj(): Map<String, Any?> {
            pos++ // {
            val m = LinkedHashMap<String, Any?>()
            skipSpace()
            if (pos < s.length && s[pos] == '}') {
                pos++
                return m
            }
            while (true) {
                skipSpace()
                if (pos >= s.length || s[pos] != '"') fail("expected member name")
                val k = string()
                skipSpace()
                if (pos >= s.length || s[pos] != ':') fail("expected ':'")
                pos++
                skipSpace()
                if (m.containsKey(k)) fail("duplicate member \"$k\"")
                m[k] = value()
                skipSpace()
                if (pos >= s.length) fail("unexpected end")
                when (s[pos++]) {
                    ',' -> continue
                    '}' -> return m
                    else -> { pos--; fail("expected ',' or '}'") }
                }
            }
        }

        fun array(): List<Any?> {
            pos++ // [
            val a = ArrayList<Any?>()
            skipSpace()
            if (pos < s.length && s[pos] == ']') {
                pos++
                return a
            }
            while (true) {
                skipSpace()
                a.add(value())
                skipSpace()
                if (pos >= s.length) fail("unexpected end")
                when (s[pos++]) {
                    ',' -> continue
                    ']' -> return a
                    else -> { pos--; fail("expected ',' or ']'") }
                }
            }
        }

        fun string(): String {
            pos++ // "
            val b = StringBuilder()
            while (true) {
                if (pos >= s.length) fail("unterminated string")
                val c = s[pos++]
                when {
                    c == '"' -> return b.toString()
                    c == '\\' -> {
                        if (pos >= s.length) fail("unterminated escape")
                        when (val e = s[pos++]) {
                            '"' -> b.append('"')
                            '\\' -> b.append('\\')
                            '/' -> b.append('/')
                            'b' -> b.append('\b')
                            'f' -> b.append('\u000C')
                            'n' -> b.append('\n')
                            'r' -> b.append('\r')
                            't' -> b.append('\t')
                            'u' -> unicodeEscape(b)
                            else -> { pos--; fail("bad escape '\\$e'") }
                        }
                    }
                    c < ' ' -> { pos--; fail("control character in string") }
                    else -> b.append(c)
                }
            }
        }

        // A \uXXXX escape; a surrogate pair is two escapes in a row (two UTF-16 units, as Kotlin strings hold
        // it). A lone surrogate is refused: the file holds Unicode scalar values only.
        fun unicodeEscape(b: StringBuilder) {
            val u = readHex()
            if (u in 0xDC00..0xDFFF) fail("lone low surrogate")
            b.append(u.toChar())
            if (u in 0xD800..0xDBFF) {
                if (!s.startsWith("\\u", pos)) fail("lone high surrogate")
                pos += 2
                val lo = readHex()
                if (lo !in 0xDC00..0xDFFF) fail("bad low surrogate")
                b.append(lo.toChar())
            }
        }

        fun readHex(): Int {
            if (pos + 4 > s.length) fail("short \\u escape")
            var v = 0
            for (i in 0 until 4) {
                val d = Character.digit(s[pos + i], 16)
                if (d < 0) fail("bad hex digit")
                v = v * 16 + d
            }
            pos += 4
            return v
        }

        fun number(): Double {
            val start = pos
            if (s[pos] == '-') pos++
            if (pos >= s.length) fail("bad number")
            if (s[pos] == '0') pos++
            else if (s[pos] in '1'..'9') while (pos < s.length && s[pos] in '0'..'9') pos++
            else fail("bad number")
            if (pos < s.length && s[pos] == '.') {
                pos++
                val d = pos
                while (pos < s.length && s[pos] in '0'..'9') pos++
                if (pos == d) fail("bad fraction")
            }
            if (pos < s.length && (s[pos] == 'e' || s[pos] == 'E')) {
                pos++
                if (pos < s.length && (s[pos] == '+' || s[pos] == '-')) pos++
                val d = pos
                while (pos < s.length && s[pos] in '0'..'9') pos++
                if (pos == d) fail("bad exponent")
            }
            return s.substring(start, pos).toDouble()
        }
    }
}
