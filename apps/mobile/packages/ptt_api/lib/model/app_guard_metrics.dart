//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppGuardMetrics {
  /// Returns a new [AppGuardMetrics] instance.
  AppGuardMetrics({
    required this.windowHours,
    this.baselineAt,
    required this.at,
    required this.billedBytes,
    required this.expectedBytes,
    required this.unexplainedBytes,
    required this.ratioBefore,
    required this.ratioNow,
    required this.ratioAdjusted,
    required this.dropPct,
    required this.thresholdBytes,
    required this.thresholdPct,
    required this.ledgerPartial,
    this.missing = const [],
    required this.partialJudged,
  });

  int windowHours;

  /// Unix 秒；基线样本的时间，没有基线时没有
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? baselineAt;

  /// Unix 秒；这次样本的时间
  int at;

  /// 窗口内站点计费下载的增量
  int billedBytes;

  /// 窗口内 pt-tools 预计的计费下载增量
  int expectedBytes;

  /// 两者之差（无法解释的计费下载）
  int unexplainedBytes;

  /// 基线分享率；下载量为 0 时是 -1
  num ratioBefore;

  /// 现在的分享率；下载量为 0 时是 -1
  num ratioNow;

  /// 扣掉 pt-tools 可解释的下载以后的分享率；下载量为 0 时是 -1
  num ratioAdjusted;

  /// 扣掉可解释部分以后分享率的降幅（%）
  num dropPct;

  /// 计费下载异常的阈值
  int thresholdBytes;

  /// 分享率下降的阈值（%）
  num thresholdPct;

  /// 这次有下载器没读到，pt-tools 预计的计费下载可能偏小
  bool ledgerPartial;

  /// 没读到的下载器的名字
  List<String> missing;

  /// 有下载器连续 6 小时没读到，已按读到的数据判断
  bool partialJudged;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppGuardMetrics &&
    other.windowHours == windowHours &&
    other.baselineAt == baselineAt &&
    other.at == at &&
    other.billedBytes == billedBytes &&
    other.expectedBytes == expectedBytes &&
    other.unexplainedBytes == unexplainedBytes &&
    other.ratioBefore == ratioBefore &&
    other.ratioNow == ratioNow &&
    other.ratioAdjusted == ratioAdjusted &&
    other.dropPct == dropPct &&
    other.thresholdBytes == thresholdBytes &&
    other.thresholdPct == thresholdPct &&
    other.ledgerPartial == ledgerPartial &&
    _deepEquality.equals(other.missing, missing) &&
    other.partialJudged == partialJudged;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (windowHours.hashCode) +
    (baselineAt == null ? 0 : baselineAt!.hashCode) +
    (at.hashCode) +
    (billedBytes.hashCode) +
    (expectedBytes.hashCode) +
    (unexplainedBytes.hashCode) +
    (ratioBefore.hashCode) +
    (ratioNow.hashCode) +
    (ratioAdjusted.hashCode) +
    (dropPct.hashCode) +
    (thresholdBytes.hashCode) +
    (thresholdPct.hashCode) +
    (ledgerPartial.hashCode) +
    (missing.hashCode) +
    (partialJudged.hashCode);

  @override
  String toString() => 'AppGuardMetrics[windowHours=$windowHours, baselineAt=$baselineAt, at=$at, billedBytes=$billedBytes, expectedBytes=$expectedBytes, unexplainedBytes=$unexplainedBytes, ratioBefore=$ratioBefore, ratioNow=$ratioNow, ratioAdjusted=$ratioAdjusted, dropPct=$dropPct, thresholdBytes=$thresholdBytes, thresholdPct=$thresholdPct, ledgerPartial=$ledgerPartial, missing=$missing, partialJudged=$partialJudged]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'window_hours'] = this.windowHours;
    if (this.baselineAt != null) {
      json[r'baseline_at'] = this.baselineAt;
    } else {
      json[r'baseline_at'] = null;
    }
      json[r'at'] = this.at;
      json[r'billed_bytes'] = this.billedBytes;
      json[r'expected_bytes'] = this.expectedBytes;
      json[r'unexplained_bytes'] = this.unexplainedBytes;
      json[r'ratio_before'] = this.ratioBefore;
      json[r'ratio_now'] = this.ratioNow;
      json[r'ratio_adjusted'] = this.ratioAdjusted;
      json[r'drop_pct'] = this.dropPct;
      json[r'threshold_bytes'] = this.thresholdBytes;
      json[r'threshold_pct'] = this.thresholdPct;
      json[r'ledger_partial'] = this.ledgerPartial;
      json[r'missing'] = this.missing;
      json[r'partial_judged'] = this.partialJudged;
    return json;
  }

  /// Returns a new [AppGuardMetrics] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppGuardMetrics? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'window_hours'), 'Required key "AppGuardMetrics[window_hours]" is missing from JSON.');
        assert(json[r'window_hours'] != null, 'Required key "AppGuardMetrics[window_hours]" has a null value in JSON.');
        assert(json.containsKey(r'at'), 'Required key "AppGuardMetrics[at]" is missing from JSON.');
        assert(json[r'at'] != null, 'Required key "AppGuardMetrics[at]" has a null value in JSON.');
        assert(json.containsKey(r'billed_bytes'), 'Required key "AppGuardMetrics[billed_bytes]" is missing from JSON.');
        assert(json[r'billed_bytes'] != null, 'Required key "AppGuardMetrics[billed_bytes]" has a null value in JSON.');
        assert(json.containsKey(r'expected_bytes'), 'Required key "AppGuardMetrics[expected_bytes]" is missing from JSON.');
        assert(json[r'expected_bytes'] != null, 'Required key "AppGuardMetrics[expected_bytes]" has a null value in JSON.');
        assert(json.containsKey(r'unexplained_bytes'), 'Required key "AppGuardMetrics[unexplained_bytes]" is missing from JSON.');
        assert(json[r'unexplained_bytes'] != null, 'Required key "AppGuardMetrics[unexplained_bytes]" has a null value in JSON.');
        assert(json.containsKey(r'ratio_before'), 'Required key "AppGuardMetrics[ratio_before]" is missing from JSON.');
        assert(json[r'ratio_before'] != null, 'Required key "AppGuardMetrics[ratio_before]" has a null value in JSON.');
        assert(json.containsKey(r'ratio_now'), 'Required key "AppGuardMetrics[ratio_now]" is missing from JSON.');
        assert(json[r'ratio_now'] != null, 'Required key "AppGuardMetrics[ratio_now]" has a null value in JSON.');
        assert(json.containsKey(r'ratio_adjusted'), 'Required key "AppGuardMetrics[ratio_adjusted]" is missing from JSON.');
        assert(json[r'ratio_adjusted'] != null, 'Required key "AppGuardMetrics[ratio_adjusted]" has a null value in JSON.');
        assert(json.containsKey(r'drop_pct'), 'Required key "AppGuardMetrics[drop_pct]" is missing from JSON.');
        assert(json[r'drop_pct'] != null, 'Required key "AppGuardMetrics[drop_pct]" has a null value in JSON.');
        assert(json.containsKey(r'threshold_bytes'), 'Required key "AppGuardMetrics[threshold_bytes]" is missing from JSON.');
        assert(json[r'threshold_bytes'] != null, 'Required key "AppGuardMetrics[threshold_bytes]" has a null value in JSON.');
        assert(json.containsKey(r'threshold_pct'), 'Required key "AppGuardMetrics[threshold_pct]" is missing from JSON.');
        assert(json[r'threshold_pct'] != null, 'Required key "AppGuardMetrics[threshold_pct]" has a null value in JSON.');
        assert(json.containsKey(r'ledger_partial'), 'Required key "AppGuardMetrics[ledger_partial]" is missing from JSON.');
        assert(json[r'ledger_partial'] != null, 'Required key "AppGuardMetrics[ledger_partial]" has a null value in JSON.');
        assert(json.containsKey(r'partial_judged'), 'Required key "AppGuardMetrics[partial_judged]" is missing from JSON.');
        assert(json[r'partial_judged'] != null, 'Required key "AppGuardMetrics[partial_judged]" has a null value in JSON.');
        return true;
      }());

      return AppGuardMetrics(
        windowHours: mapValueOfType<int>(json, r'window_hours')!,
        baselineAt: mapValueOfType<int>(json, r'baseline_at'),
        at: mapValueOfType<int>(json, r'at')!,
        billedBytes: mapValueOfType<int>(json, r'billed_bytes')!,
        expectedBytes: mapValueOfType<int>(json, r'expected_bytes')!,
        unexplainedBytes: mapValueOfType<int>(json, r'unexplained_bytes')!,
        ratioBefore: num.parse('${json[r'ratio_before']}'),
        ratioNow: num.parse('${json[r'ratio_now']}'),
        ratioAdjusted: num.parse('${json[r'ratio_adjusted']}'),
        dropPct: num.parse('${json[r'drop_pct']}'),
        thresholdBytes: mapValueOfType<int>(json, r'threshold_bytes')!,
        thresholdPct: num.parse('${json[r'threshold_pct']}'),
        ledgerPartial: mapValueOfType<bool>(json, r'ledger_partial')!,
        missing: json[r'missing'] is Iterable
            ? (json[r'missing'] as Iterable).cast<String>().toList(growable: false)
            : const [],
        partialJudged: mapValueOfType<bool>(json, r'partial_judged')!,
      );
    }
    return null;
  }

  static List<AppGuardMetrics> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardMetrics>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardMetrics.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppGuardMetrics> mapFromJson(dynamic json) {
    final map = <String, AppGuardMetrics>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppGuardMetrics.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppGuardMetrics-objects as value to a dart map
  static Map<String, List<AppGuardMetrics>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppGuardMetrics>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppGuardMetrics.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'window_hours',
    'at',
    'billed_bytes',
    'expected_bytes',
    'unexplained_bytes',
    'ratio_before',
    'ratio_now',
    'ratio_adjusted',
    'drop_pct',
    'threshold_bytes',
    'threshold_pct',
    'ledger_partial',
    'partial_judged',
  };
}

