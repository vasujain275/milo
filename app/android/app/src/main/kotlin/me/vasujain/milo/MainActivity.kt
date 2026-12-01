package me.vasujain.milo

import android.Manifest
import android.app.Activity
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.os.SystemClock
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.Locale
import java.util.concurrent.Executors

class MainActivity : FlutterActivity() {
    private var voice: VoiceChannel? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        voice = VoiceChannel(this, MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "milo/voice"))
    }

    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        voice?.close()
        voice = null
        super.cleanUpFlutterEngine(flutterEngine)
    }

    override fun onPause() {
        voice?.interrupt()
        super.onPause()
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == VoiceChannel.PERMISSION_REQUEST) voice?.permissionResult()
    }
}

private class VoiceChannel(private val activity: Activity, private val channel: MethodChannel) {
    companion object {
        const val PERMISSION_REQUEST = 4120
        private const val SAMPLE_RATE = 16000
        private const val MAX_SECONDS = 15
        private const val MAX_BYTES = SAMPLE_RATE * MAX_SECONDS * 2
    }

    private class Recording {
        @Volatile var stopping = false
        var audio: ByteArray? = null
        var done = false
        var failed = false
        var result: MethodChannel.Result? = null
    }

    private var recording: Recording? = null
    private var permission: MethodChannel.Result? = null
    private var speechReady = false
    private var speechSequence = 0
    private var readback: Pair<String, MethodChannel.Result>? = null
    private var closed = false
    private val microphone = Executors.newSingleThreadExecutor()
    private val speech = TextToSpeech(activity) { status ->
        activity.runOnUiThread { speechReady = !closed && status == TextToSpeech.SUCCESS }
    }

    init {
        speech.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
            override fun onStart(utteranceId: String) = Unit
            override fun onDone(utteranceId: String) = finishReadback(utteranceId, true)
            @Deprecated("Required by UtteranceProgressListener")
            override fun onError(utteranceId: String) = finishReadback(utteranceId, false)
            override fun onStop(utteranceId: String, interrupted: Boolean) = finishReadback(utteranceId, false)
        })
        channel.setMethodCallHandler { call, result ->
            when (call.method) {
                "hasPermission" -> result.success(hasPermission())
                "requestPermission" -> when {
                    hasPermission() -> result.success(true)
                    permission != null -> result.error("permission_pending", null, null)
                    else -> {
                        permission = result
                        activity.requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO), PERMISSION_REQUEST)
                    }
                }
                "start" -> start(result)
                "finish" -> finish(result)
                "discard" -> { discard(); result.success(null) }
                "stopSpeaking" -> { stopSpeaking(); result.success(null) }
                "speak", "readAction" -> {
                    val text = call.arguments as? String
                    val utterance = "milo-${++speechSequence}"
                    if (text != null && speak(text, utterance)) {
                        if (call.method == "readAction") readback = utterance to result
                        else result.success(null)
                    } else {
                        result.error("speech_unavailable", null, null)
                    }
                }
                else -> result.notImplemented()
            }
        }
    }

    private fun hasPermission(): Boolean =
        activity.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED

    private fun speak(text: String, utterance: String): Boolean {
        if (!speechReady || !activity.hasWindowFocus() || recording != null) return false
        val localVoice = speech.voices?.firstOrNull {
            it.locale.language == Locale.ENGLISH.language && !it.isNetworkConnectionRequired
        } ?: return false
        stopSpeaking()
        return speech.setVoice(localVoice) == TextToSpeech.SUCCESS &&
            speech.speak(text, TextToSpeech.QUEUE_FLUSH, null, utterance) == TextToSpeech.SUCCESS
    }

    private fun finishReadback(utterance: String, played: Boolean) {
        activity.runOnUiThread {
            val pending = readback ?: return@runOnUiThread
            if (pending.first != utterance) return@runOnUiThread
            readback = null
            if (played) pending.second.success(null)
            else pending.second.error("speech_interrupted", null, null)
        }
    }

    private fun stopSpeaking() {
        readback?.second?.error("speech_interrupted", null, null)
        readback = null
        speech.stop()
    }

    fun permissionResult() {
        permission?.success(hasPermission())
        permission = null
    }

    private fun start(result: MethodChannel.Result) {
        if (recording != null || !activity.hasWindowFocus() || !hasPermission()) {
            result.error("recording_unavailable", null, null)
            return
        }
        stopSpeaking()
        val sample = Recording()
        recording = sample
        microphone.execute { capture(sample) }
        result.success(null)
    }

    private fun capture(sample: Recording) {
        val pcm = ByteArray(MAX_BYTES)
        var recorder: AudioRecord? = null
        var length = 0
        var failed = false
        try {
            if (!sample.stopping) {
                val format = AudioFormat.CHANNEL_IN_MONO
                val encoding = AudioFormat.ENCODING_PCM_16BIT
                val minimum = AudioRecord.getMinBufferSize(SAMPLE_RATE, format, encoding)
                check(minimum > 0)
                recorder = AudioRecord(MediaRecorder.AudioSource.MIC, SAMPLE_RATE, format, encoding, minimum)
                check(recorder.state == AudioRecord.STATE_INITIALIZED)
                if (!sample.stopping) {
                    recorder.startRecording()
                    check(recorder.recordingState == AudioRecord.RECORDSTATE_RECORDING)
                    val limit = SystemClock.elapsedRealtime() + MAX_SECONDS * 1000
                    while (!sample.stopping && length < pcm.size && SystemClock.elapsedRealtime() < limit) {
                        val count = recorder.read(pcm, length, minOf(4096, pcm.size - length), AudioRecord.READ_NON_BLOCKING)
                        check(count >= 0)
                        length += count
                        if (count == 0) Thread.sleep(10)
                    }
                }
            }
        } catch (_: Exception) {
            failed = true
        } finally {
            if (recorder != null) {
                try {
                    if (recorder.recordingState == AudioRecord.RECORDSTATE_RECORDING) recorder.stop()
                } catch (_: IllegalStateException) {
                    failed = true
                } finally {
                    recorder.release()
                }
            }
        }
        val audio = if (!failed && length >= 2) wav(pcm, length - length % 2) else ByteArray(0)
        pcm.fill(0)
        activity.runOnUiThread {
            if (recording == sample) {
                sample.failed = failed
                sample.audio = audio
                sample.done = true
                deliver(sample)
            } else {
                audio.fill(0)
            }
        }
    }

    private fun finish(result: MethodChannel.Result) {
        val sample = recording
        if (sample == null || sample.result != null) {
            result.error("recording_interrupted", null, null)
            return
        }
        sample.result = result
        sample.stopping = true
        deliver(sample)
    }

    private fun deliver(sample: Recording) {
        val result = sample.result ?: return
        if (!sample.done) return
        recording = null
        if (sample.failed) {
            result.error("recording_interrupted", null, null)
        } else {
            result.success(sample.audio)
        }
        sample.audio?.fill(0)
    }

    private fun discard() {
        val sample = recording ?: return
        recording = null
        sample.stopping = true
        sample.result?.error("recording_interrupted", null, null)
        sample.audio?.fill(0)
    }

    fun interrupt() {
        discard()
        stopSpeaking()
    }

    fun close() {
        closed = true
        channel.setMethodCallHandler(null)
        interrupt()
        permission?.success(false)
        permission = null
        speech.shutdown()
        microphone.shutdown()
    }

    private fun wav(pcm: ByteArray, size: Int): ByteArray =
        ByteBuffer.allocate(44 + size).order(ByteOrder.LITTLE_ENDIAN).apply {
            put("RIFF".toByteArray(Charsets.US_ASCII))
            putInt(36 + size)
            put("WAVEfmt ".toByteArray(Charsets.US_ASCII))
            putInt(16)
            putShort(1)
            putShort(1)
            putInt(SAMPLE_RATE)
            putInt(SAMPLE_RATE * 2)
            putShort(2)
            putShort(16)
            put("data".toByteArray(Charsets.US_ASCII))
            putInt(size)
            put(pcm, 0, size)
        }.array()
}
