// 语音输入：录 16 kHz 单声道 16 位 PCM，在 App 里拼成 WAV，经 App API 交给主机配的 Voltip 识别（POST /assistant/transcribe）。
// 不写临时文件：录音只在内存里，一段最长 5 分钟（约 9.6 MB，经远程中继一次请求最多 16 MB）。
import 'dart:async';
import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:record/record.dart';

/// 录音的采样率（Voltip 要 16 kHz 单声道 WAV）。
const voiceSampleRate = 16000;

/// 一段录音最长多久，到了自动停下来识别（和网页对话页一样）。
const voiceMaxDuration = Duration(minutes: 5);

/// 录音机：开始、停下（回录到的 WAV）、取消。测试用 [voiceRecorderFactory] 换成假的。
abstract class VoiceRecorder {
  /// 有没有麦克风权限（没有时向系统要一次）。
  Future<bool> hasPermission();

  Future<void> start();

  /// 停下，回录到的 WAV（16 kHz 单声道 16 位）。
  Future<Uint8List> stop();

  /// 停下并丢掉录到的。
  Future<void> cancel();

  Future<void> dispose();
}

/// 建录音机：对话页每次打开建一个，关掉时 dispose。
final voiceRecorderFactory = Provider<VoiceRecorder Function()>(
  (ref) => RecordVoiceRecorder.new,
);

/// 用 record 包录音。
class RecordVoiceRecorder implements VoiceRecorder {
  final _rec = AudioRecorder();
  StreamSubscription<Uint8List>? _sub;
  Completer<void>? _done;
  BytesBuilder _pcm = BytesBuilder(copy: false);

  @override
  Future<bool> hasPermission() => _rec.hasPermission();

  @override
  Future<void> start() async {
    _pcm = BytesBuilder(copy: false);
    final done = _done = Completer<void>();
    final stream = await _rec.startStream(
      const RecordConfig(
        encoder: AudioEncoder.pcm16bits,
        sampleRate: voiceSampleRate,
        numChannels: 1,
      ),
    );
    _sub = stream.listen(
      _pcm.add,
      onDone: () {
        if (!done.isCompleted) done.complete();
      },
    );
  }

  @override
  Future<Uint8List> stop() async {
    await _rec.stop();
    // 停下以后流里可能还有最后一段：等它结束（最多 2 秒）再拼
    final done = _done;
    if (done != null) {
      await done.future.timeout(const Duration(seconds: 2), onTimeout: () {});
    }
    await _sub?.cancel();
    _sub = null;
    return wavFromPcm16(_pcm.takeBytes(), voiceSampleRate);
  }

  @override
  Future<void> cancel() async {
    await _sub?.cancel();
    _sub = null;
    _pcm = BytesBuilder(copy: false);
    await _rec.cancel();
  }

  @override
  Future<void> dispose() async {
    await _sub?.cancel();
    _sub = null;
    await _rec.dispose();
  }
}

/// 把单声道 16 位小端 PCM 包成 WAV（44 字节的文件头 + 数据）。
Uint8List wavFromPcm16(Uint8List pcm, int sampleRate) {
  final out = ByteData(44 + pcm.length);
  void ascii(int at, String s) {
    for (var i = 0; i < s.length; i++) {
      out.setUint8(at + i, s.codeUnitAt(i));
    }
  }

  ascii(0, 'RIFF');
  out.setUint32(4, 36 + pcm.length, Endian.little);
  ascii(8, 'WAVE');
  ascii(12, 'fmt ');
  out.setUint32(16, 16, Endian.little); // fmt 块的大小
  out.setUint16(20, 1, Endian.little); // PCM
  out.setUint16(22, 1, Endian.little); // 单声道
  out.setUint32(24, sampleRate, Endian.little);
  out.setUint32(28, sampleRate * 2, Endian.little); // 每秒字节数
  out.setUint16(32, 2, Endian.little); // 每个采样的字节数
  out.setUint16(34, 16, Endian.little); // 位深
  ascii(36, 'data');
  out.setUint32(40, pcm.length, Endian.little);
  final bytes = out.buffer.asUint8List();
  bytes.setRange(44, 44 + pcm.length, pcm);
  return bytes;
}

/// 录了多久，写成 m:ss。
String voiceElapsed(Duration d) {
  final s = d.inSeconds;
  return '${s ~/ 60}:${(s % 60).toString().padLeft(2, '0')}';
}
