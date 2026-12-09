// 语音输入的小函数：PCM 包成 WAV 的文件头、录了多久的写法。
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:pt_tools_app/src/app/voice.dart';

void main() {
  test('16 kHz 单声道 16 位 PCM 包成 WAV：文件头的各项与数据', () {
    final pcm = Uint8List.fromList(List.generate(320, (i) => i % 256));
    final wav = wavFromPcm16(pcm, voiceSampleRate);
    final h = ByteData.sublistView(wav);
    String ascii(int at) => String.fromCharCodes(wav.sublist(at, at + 4));
    expect(wav.length, 44 + 320);
    expect(ascii(0), 'RIFF');
    expect(h.getUint32(4, Endian.little), 36 + 320);
    expect(ascii(8), 'WAVE');
    expect(ascii(12), 'fmt ');
    expect(h.getUint32(16, Endian.little), 16);
    expect(h.getUint16(20, Endian.little), 1, reason: 'PCM');
    expect(h.getUint16(22, Endian.little), 1, reason: '单声道');
    expect(h.getUint32(24, Endian.little), 16000);
    expect(h.getUint32(28, Endian.little), 32000);
    expect(h.getUint16(32, Endian.little), 2);
    expect(h.getUint16(34, Endian.little), 16);
    expect(ascii(36), 'data');
    expect(h.getUint32(40, Endian.little), 320);
    expect(wav.sublist(44), pcm);
    expect(wavFromPcm16(Uint8List(0), voiceSampleRate).length, 44);
  });

  test('录了多久写成 m:ss', () {
    expect(voiceElapsed(Duration.zero), '0:00');
    expect(voiceElapsed(const Duration(seconds: 9)), '0:09');
    expect(voiceElapsed(const Duration(minutes: 4, seconds: 59)), '4:59');
    expect(voiceElapsed(voiceMaxDuration), '5:00');
  });
}
