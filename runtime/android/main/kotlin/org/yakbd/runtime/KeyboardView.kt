package org.yakbd.runtime

import android.content.res.Configuration
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import android.util.Log
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.WindowInsets
import org.yakbd.runtime.engine.Engine
import org.yakbd.runtime.engine.Geometry
import org.yakbd.runtime.engine.Input
import org.yakbd.runtime.engine.Key
import org.yakbd.runtime.engine.PlacedKey
import java.io.File
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

/**
 * The keyboard: draws the current layer's keys at the file's fractions, turns touches into taps, flicks and
 * long-press choices, and shows the long-press popup inside its own area. Keys stay inside the window insets
 * (navigation bar, gesture area, display cutout), which become padding.
 */
class KeyboardView(private val ime: YakbdIme) : View(ime) {
    private val density = resources.displayMetrics.density
    private val engine: Engine? get() = ime.engine

    private class Cap(val p: PlacedKey, val rect: RectF)

    private var caps: List<Cap> = emptyList()
    private var lastWidthDp = -1.0
    private var lastLandscape = false
    private var reportedLayer: String? = null

    /** Next-keyboard keys are hidden when the system does not ask the keyboard to offer one. */
    var hideNextKeyboard = false
        set(v) {
            if (field != v) {
                field = v
                relayout()
            }
        }

    // One tracked touch.
    private var touchCap: Cap? = null
    private var touchId = -1
    private var downX = 0f
    private var downY = 0f
    private var lastX = 0f
    private var lastY = 0f
    private var moved = false
    private val longPressRunnable = Runnable { openPopup() }

    // The long-press popup.
    private var popupCap: Cap? = null
    private var popupCells: List<Pair<String, RectF>> = emptyList()
    private var popupSelected: Int? = null

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
    private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply { textAlign = Paint.Align.CENTER }
    private val small = Paint(Paint.ANTI_ALIAS_FLAG).apply { textAlign = Paint.Align.CENTER }
    private val touchSlop = ViewConfiguration.get(ime).scaledTouchSlop

    override fun onApplyWindowInsets(insets: WindowInsets): WindowInsets {
        // The bottom stays clear of the navigation bar and, with gesture navigation, of the system's gesture area,
        // where the handle is drawn and touches go to the system first.
        val i = insets.getInsets(WindowInsets.Type.navigationBars() or WindowInsets.Type.displayCutout())
        val g = insets.getInsets(WindowInsets.Type.mandatorySystemGestures() or WindowInsets.Type.tappableElement())
        val bottom = maxOf(i.bottom, g.bottom)
        if (i.left != paddingLeft || i.right != paddingRight || bottom != paddingBottom) {
            setPadding(i.left, 0, i.right, bottom)
            requestLayout()
        }
        return insets
    }

    private fun landscape() = resources.configuration.orientation == Configuration.ORIENTATION_LANDSCAPE

    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w = MeasureSpec.getSize(widthMeasureSpec)
        val e = engine
        var rows = 2
        if (e != null) {
            val widthDp = (w - paddingLeft - paddingRight) / density.toDouble()
            val land = landscape()
            if (widthDp != lastWidthDp || land != lastLandscape) {
                lastWidthDp = widthDp
                lastLandscape = land
                e.selectSet(Geometry.chooseSet(e.layout, widthDp, land))
            }
            rows = e.set.layers.maxOf { it.rows.size }
        }
        val rowDp = if (landscape()) 40 else 52
        val maxH = resources.displayMetrics.heightPixels / 2
        val h = min((rows * rowDp * density).toInt(), maxH)
        setMeasuredDimension(w, h + paddingBottom)
    }

    override fun onLayout(changed: Boolean, left: Int, top: Int, right: Int, bottom: Int) {
        place()
    }

    /** The layer or the hidden keys changed: place the keys again and report them. */
    fun relayout() {
        if (width == 0) return
        place()
    }

    private fun place() {
        val e = engine ?: return
        val kw = (width - paddingLeft - paddingRight).toFloat()
        val kh = (height - paddingBottom).toFloat()
        caps = e.placements(hideNextKeyboard).map {
            val l = paddingLeft + (it.x * kw).toFloat()
            val t = (it.y * kh).toFloat()
            Cap(it, RectF(l, t, l + (it.w * kw).toFloat(), t + (it.h * kh).toFloat()))
        }
        closePopup()
        invalidate()
        post { report() }
    }

    /** After a press: a layer switch places the keys again, anything else just redraws (dead-key mark). */
    fun afterPress() {
        val e = engine ?: return
        if (caps.isEmpty() || e.layerId != reportedLayer) place() else invalidate()
    }

    // The key-rectangle report for test harnesses, only with `setprop log.tag.YakbdKeys DEBUG`.
    private fun report() {
        val e = engine ?: return
        reportedLayer = e.layerId
        if (!Log.isLoggable(YakbdIme.KEYS_TAG, Log.DEBUG)) return
        val loc = IntArray(2)
        getLocationOnScreen(loc)
        val lines = ArrayList<String>()
        lines += "begin ${e.setIndex} ${e.layerId} $width $height"
        for (c in caps) {
            val r = c.rect
            lines += "key ${e.layerId} ${c.p.id} ${r.left.toInt() + loc[0]} ${r.top.toInt() + loc[1]} " +
                "${r.right.toInt() + loc[0]} ${r.bottom.toInt() + loc[1]}"
        }
        lines += "end"
        for (l in lines) Log.d(YakbdIme.KEYS_TAG, l)
        try {
            File(ime.filesDir, "yakbd-keys.txt").writeText(lines.joinToString("\n", postfix = "\n"))
        } catch (x: Exception) {
            Log.w(YakbdIme.KEYS_TAG, "cannot write the key report: ${x.message}")
        }
    }

    // Touches.

    override fun onTouchEvent(ev: MotionEvent): Boolean {
        if (engine == null) return true
        val i = ev.actionIndex
        when (ev.actionMasked) {
            MotionEvent.ACTION_DOWN, MotionEvent.ACTION_POINTER_DOWN -> {
                // A second finger finishes the first touch where it is.
                if (touchCap != null) release(ev.eventTime)
                touchId = ev.getPointerId(i)
                begin(ev.getX(i), ev.getY(i))
            }
            MotionEvent.ACTION_MOVE -> if (touchCap != null) {
                val p = ev.findPointerIndex(touchId)
                if (p >= 0) move(ev.getX(p), ev.getY(p))
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP ->
                if (touchCap != null && ev.getPointerId(i) == touchId) {
                    move(ev.getX(i), ev.getY(i))
                    release(ev.eventTime)
                }
            MotionEvent.ACTION_CANCEL -> cancel()
        }
        return true
    }

    private fun begin(x: Float, y: Float) {
        val c = caps.firstOrNull { it.rect.contains(x, y) } ?: return
        touchCap = c
        downX = x; downY = y; lastX = x; lastY = y
        moved = false
        if (c.p.key.longPress.isNotEmpty()) {
            postDelayed(longPressRunnable, ViewConfiguration.getLongPressTimeout().toLong())
        }
        invalidate()
    }

    private fun move(x: Float, y: Float) {
        lastX = x; lastY = y
        val c = touchCap ?: return
        if (!moved && (abs(x - downX) > touchSlop || abs(y - downY) > touchSlop)) moved = true
        if (popupCap != null) {
            if (moved) {
                val idx = popupCells.indexOfFirst { it.second.contains(x, y) }
                popupSelected = if (idx >= 0) idx else null
                invalidate()
            }
        } else if (Engine.flickDirection((x - downX).toDouble(), (y - downY).toDouble(), c.rect.height().toDouble()) != null) {
            removeCallbacks(longPressRunnable)
        }
    }

    private fun release(time: Long) {
        val c = touchCap ?: return
        removeCallbacks(longPressRunnable)
        touchCap = null
        val e = engine ?: return
        val from = e.layerId
        if (popupCap != null) {
            val chosen = popupSelected?.let { popupCells[it].first }
            closePopup()
            if (chosen != null) ime.edit { e.choose(chosen) }
        } else {
            val dir = Engine.flickDirection(
                (lastX - downX).toDouble(), (lastY - downY).toDouble(), c.rect.height().toDouble(),
            )
            if (dir != null) ime.edit { e.flick(c.p, dir, time) } else ime.edit { e.tap(c.p, time) }
        }
        if (Log.isLoggable(YakbdIme.KEYS_TAG, Log.DEBUG)) {
            Log.d(YakbdIme.KEYS_TAG, "press $from ${c.p.id} layer=${e.layerId} dead=${e.pendingDeadKey ?: "-"}")
        }
        afterPress()
    }

    private fun cancel() {
        removeCallbacks(longPressRunnable)
        touchCap = null
        closePopup()
        invalidate()
    }

    private fun openPopup() {
        val c = touchCap ?: return
        val e = engine ?: return
        val rows = e.popupRows(c.p.key)
        val cols = rows.maxOf { it.size }
        val cw = min(c.rect.width(), (width - paddingLeft - paddingRight).toFloat() / cols)
        val ch = c.rect.height()
        val pw = cols * cw
        val ph = rows.size * ch
        val left = c.rect.centerX().minus(pw / 2).coerceIn(paddingLeft.toFloat(), max(paddingLeft.toFloat(), width - paddingRight - pw))
        val top = max(0f, c.rect.top - ph)
        val cells = ArrayList<Pair<String, RectF>>()
        for ((r, row) in rows.withIndex()) for ((k, id) in row.withIndex()) {
            val l = left + k * cw
            val t = top + r * ch
            cells += id to RectF(l, t, l + cw, t + ch)
        }
        popupCap = c
        popupCells = cells
        popupSelected = c.p.key.longPressDefault
        invalidate()
    }

    private fun closePopup() {
        popupCap = null
        popupCells = emptyList()
        popupSelected = null
    }

    // Drawing.

    private fun color(id: Int) = ime.getColor(id)

    override fun onDraw(canvas: Canvas) {
        val dark = (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        val bg = color(if (dark) android.R.color.system_neutral1_900 else android.R.color.system_neutral1_100)
        val keyBg = color(if (dark) android.R.color.system_neutral1_700 else android.R.color.system_neutral1_10)
        val fnBg = color(if (dark) android.R.color.system_neutral2_800 else android.R.color.system_neutral2_200)
        val pressedBg = color(if (dark) android.R.color.system_accent1_700 else android.R.color.system_accent1_200)
        val fg = color(if (dark) android.R.color.system_neutral1_50 else android.R.color.system_neutral1_900)
        val hintFg = color(if (dark) android.R.color.system_neutral2_300 else android.R.color.system_neutral2_600)
        val accent = color(if (dark) android.R.color.system_accent1_300 else android.R.color.system_accent1_600)
        canvas.drawColor(bg)

        val e = engine
        if (e == null) {
            text.color = fg
            val msg = ime.error ?: ""
            text.textSize = 14 * density
            val tw = text.measureText(msg)
            val room = (width - paddingLeft - paddingRight) * 0.95f
            if (tw > room && tw > 0) text.textSize *= room / tw
            canvas.drawText(msg, width / 2f, (height - paddingBottom) / 2f, text)
            return
        }
        val inset = 3 * density
        val radius = 6 * density
        val pendingDead = e.pendingDeadKey
        for (c in caps) {
            val k = c.p.key
            val r = RectF(c.rect.left + inset, c.rect.top + inset, c.rect.right - inset, c.rect.bottom - inset)
            fill.color = when {
                c === touchCap -> pressedBg
                k.function != null && k.function != "space" -> fnBg
                else -> keyBg
            }
            canvas.drawRoundRect(r, radius, radius, fill)
            if (pendingDead != null && k.input == Input.Dead(pendingDead)) {
                fill.color = accent
                fill.style = Paint.Style.STROKE
                fill.strokeWidth = 2 * density
                canvas.drawRoundRect(r, radius, radius, fill)
                fill.style = Paint.Style.FILL
            }
            drawCap(canvas, k, r, fg, hintFg)
        }
        if (popupCap != null) {
            val all = RectF(popupCells.minOf { it.second.left }, popupCells.minOf { it.second.top },
                popupCells.maxOf { it.second.right }, popupCells.maxOf { it.second.bottom })
            fill.color = fnBg
            canvas.drawRoundRect(all, radius, radius, fill)
            for ((idx, cell) in popupCells.withIndex()) {
                val r = RectF(cell.second.left + inset, cell.second.top + inset, cell.second.right - inset, cell.second.bottom - inset)
                fill.color = if (idx == popupSelected) pressedBg else keyBg
                canvas.drawRoundRect(r, radius, radius, fill)
                drawCap(canvas, e.layout.keys.getValue(cell.first), r, fg, hintFg)
            }
        }
    }

    private fun drawCap(canvas: Canvas, k: Key, r: RectF, fg: Int, hintFg: Int) {
        val label = k.label ?: symbol(k)
        val space = k.label == null && k.function == "space"
        text.color = if (space) hintFg else fg
        text.textSize = min(r.height() * if (space) 0.3f else 0.45f, 26 * density)
        val tw = text.measureText(label)
        if (tw > r.width() * 0.85f && tw > 0) text.textSize *= r.width() * 0.85f / tw
        canvas.drawText(label, r.centerX(), r.centerY() - (text.ascent() + text.descent()) / 2, text)
        k.hint?.let {
            small.color = hintFg
            small.textSize = min(r.height() * 0.22f, 12 * density)
            canvas.drawText(it, r.right - small.textSize * 0.8f, r.top + small.textSize * 1.1f, small)
        }
    }

    private fun symbol(k: Key): String = when (k.function) {
        "shift" -> "⇧"
        "capsLock" -> "⇪"
        "backspace" -> "⌫"
        "nextKeyboard" -> "🌐"
        "tab" -> "⇥"
        "escape" -> "esc"
        "enter" -> ime.returnLabel()
        "space" -> engine?.layout?.name ?: ""
        else -> ""
    }
}
