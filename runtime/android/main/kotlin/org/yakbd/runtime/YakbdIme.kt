package org.yakbd.runtime

import android.inputmethodservice.InputMethodService
import android.text.InputType
import android.util.Log
import android.view.KeyCharacterMap
import android.view.KeyEvent
import android.view.View
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.view.inputmethod.InputMethodSubtype
import org.yakbd.runtime.engine.CursorTracker
import org.yakbd.runtime.engine.Engine
import org.yakbd.runtime.engine.LayoutLoader
import org.yakbd.runtime.engine.Mod
import org.yakbd.runtime.engine.Sink

/**
 * The YAKBD on-screen keyboard: reads the touch runtime file `assets/yakbd/layout.json` and runs it. A file
 * of another touchRuntime version or target is refused: the keyboard shows the reason instead of keys.
 */
class YakbdIme : InputMethodService(), Sink {
    companion object {
        const val TAG = "Yakbd"
        const val KEYS_TAG = "YakbdKeys"
        private const val LAYOUT_ASSET = "yakbd/layout.json"
    }

    var engine: Engine? = null
        private set
    var error: String? = null
        private set

    private var view: KeyboardView? = null
    private val tracker = CursorTracker()
    private val consumedDowns = HashSet<Int>()

    override fun onCreate() {
        super.onCreate()
        try {
            val text = assets.open(LAYOUT_ASSET).use { it.readBytes().toString(Charsets.UTF_8) }
            val e = Engine(LayoutLoader.load(text, "androidime"), this)
            engine = e
            debug("ready ${LayoutLoader.VERSION} ${e.layout.id}")
        } catch (x: Exception) {
            error = "YAKBD: layout refused: ${x.message}"
            Log.e(TAG, error!!)
            debug("error ${x.message}")
        }
    }

    override fun onCreateInputView(): View = KeyboardView(this).also { view = it }

    // The keyboard is small enough to sit under the application in landscape too.
    override fun onEvaluateFullscreenMode(): Boolean = false

    override fun onStartInput(attribute: EditorInfo, restarting: Boolean) {
        super.onStartInput(attribute, restarting)
        tracker.start(attribute.initialSelStart)
        resetContext()
    }

    override fun onStartInputView(info: EditorInfo, restarting: Boolean) {
        super.onStartInputView(info, restarting)
        logSubtype(getSystemService(InputMethodManager::class.java)?.currentInputMethodSubtype)
        view?.let {
            it.hideNextKeyboard = !shouldOfferSwitchingToNextInputMethod()
            it.invalidate() // the Return label follows the field
        }
    }

    override fun onUpdateSelection(
        oldSelStart: Int, oldSelEnd: Int, newSelStart: Int, newSelEnd: Int,
        candidatesStart: Int, candidatesEnd: Int,
    ) {
        super.onUpdateSelection(oldSelStart, oldSelEnd, newSelStart, newSelEnd, candidatesStart, candidatesEnd)
        if (tracker.update(newSelStart, newSelEnd)) resetContext()
    }

    override fun onCurrentInputMethodSubtypeChanged(newSubtype: InputMethodSubtype?) {
        super.onCurrentInputMethodSubtypeChanged(newSubtype)
        logSubtype(newSubtype)
    }

    private fun debugOn() = Log.isLoggable(KEYS_TAG, Log.DEBUG)

    /** A line of the test-harness report; only with `setprop log.tag.YakbdKeys DEBUG`. Never typed text. */
    private fun debug(line: String) {
        if (debugOn()) Log.d(KEYS_TAG, line)
    }

    private fun logSubtype(s: InputMethodSubtype?) {
        if (!debugOn()) return
        val tag = s?.languageTag?.ifEmpty { null } ?: "-"
        @Suppress("DEPRECATION")
        val locale = s?.locale?.ifEmpty { null } ?: "-"
        debug("subtype $tag $locale")
    }

    private fun resetContext() {
        val before = currentInputConnection?.getTextBeforeCursor(Engine.CONTEXT_RESET_CHARS, 0)?.toString() ?: ""
        engine?.resetContext(before)
    }

    /** Run [block] (engine calls) as one batch edit, so the editor reports one selection change. */
    fun edit(block: () -> Unit) {
        val ic = currentInputConnection
        ic?.beginBatchEdit()
        tracker.beginBatch()
        try {
            block()
        } finally {
            tracker.endBatch()
            ic?.endBatchEdit()
        }
    }

    // The Return action of the current field.
    private fun editorAction(): Int = (currentInputEditorInfo?.imeOptions ?: 0) and EditorInfo.IME_MASK_ACTION

    /** The Return key's label for the current field's action. */
    fun returnLabel(): String {
        val e = engine ?: return ""
        return e.returnLabel(
            when (editorAction()) {
                EditorInfo.IME_ACTION_GO -> "go"
                EditorInfo.IME_ACTION_SEARCH -> "search"
                EditorInfo.IME_ACTION_SEND -> "send"
                EditorInfo.IME_ACTION_NEXT -> "next"
                EditorInfo.IME_ACTION_DONE -> "done"
                EditorInfo.IME_ACTION_PREVIOUS -> "previous"
                else -> "default"
            }
        )
    }

    // Sink: the engine's edits.

    override fun commitText(text: String) {
        val ic = currentInputConnection ?: return
        ic.commitText(text, 1)
        tracker.expect(tracker.position + text.length)
    }

    override fun deleteBefore(codePoints: Int, utf16: Int) {
        val ic = currentInputConnection ?: return
        ic.deleteSurroundingTextInCodePoints(codePoints, 0)
        tracker.expect(maxOf(0, tracker.position - utf16))
    }

    override fun platformBackspace(removedUtf16: Int) {
        sendDownUpKeyEvents(KeyEvent.KEYCODE_DEL)
        if (removedUtf16 > 0) tracker.expect(maxOf(0, tracker.position - removedUtf16))
    }

    override fun enter(): String {
        val info = currentInputEditorInfo
        val ic = currentInputConnection ?: return ""
        val multiLine = info != null && (info.inputType and InputType.TYPE_MASK_CLASS) == InputType.TYPE_CLASS_TEXT &&
            (info.inputType and InputType.TYPE_TEXT_FLAG_MULTI_LINE) != 0
        val noAction = info != null && (info.imeOptions and EditorInfo.IME_FLAG_NO_ENTER_ACTION) != 0
        if (multiLine || noAction) {
            commitText("\n")
            return "\n"
        }
        ic.performEditorAction(editorAction())
        return ""
    }

    override fun escape() {
        sendDownUpKeyEvents(KeyEvent.KEYCODE_ESCAPE)
    }

    override fun nextKeyboard() {
        switchToNextInputMethod(false)
    }

    // Physical keys (targets/touch-runtime.md §6).

    override fun onKeyDown(keyCode: Int, event: KeyEvent): Boolean {
        val e = engine
        if (e == null || event.deviceId == KeyCharacterMap.VIRTUAL_KEYBOARD || KeyEvent.isModifierKey(keyCode)) {
            return super.onKeyDown(keyCode, event)
        }
        // A repeat of a key the runtime did not consume stays the application's.
        if (event.repeatCount > 0 && keyCode !in consumedDowns) return super.onKeyDown(keyCode, event)
        val meta = event.metaState
        val mods = HashSet<Mod>()
        if (meta and KeyEvent.META_SHIFT_ON != 0) mods += Mod.SHIFT
        if (meta and KeyEvent.META_CAPS_LOCK_ON != 0) mods += Mod.CAPS
        if (meta and KeyEvent.META_CTRL_ON != 0) mods += Mod.CTRL
        if (meta and KeyEvent.META_ALT_LEFT_ON != 0) mods += Mod.ALT_L
        if (meta and KeyEvent.META_ALT_RIGHT_ON != 0) mods += Mod.ALT_R
        val name = KeyEvent.keyCodeToString(keyCode)
        var consumed = false
        edit { consumed = e.hardwareKey(name, mods, meta and KeyEvent.META_NUM_LOCK_ON != 0) }
        if (debugOn()) {
            val list = Mod.entries.filter { it in mods }.joinToString(",") { modName(it) }
            debug("hw $name mods=$list consumed=$consumed")
        }
        if (!consumed) return super.onKeyDown(keyCode, event)
        consumedDowns += keyCode
        view?.afterPress()
        return true
    }

    override fun onKeyUp(keyCode: Int, event: KeyEvent): Boolean {
        if (consumedDowns.remove(keyCode)) return true
        return super.onKeyUp(keyCode, event)
    }

    private fun modName(m: Mod) = when (m) {
        Mod.SHIFT -> "shift"
        Mod.CAPS -> "caps"
        Mod.CTRL -> "ctrl"
        Mod.ALT_L -> "altL"
        Mod.ALT_R -> "altR"
    }
}
