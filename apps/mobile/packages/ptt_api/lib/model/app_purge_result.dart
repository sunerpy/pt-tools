//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeResult {
  /// Returns a new [AppPurgeResult] instance.
  AppPurgeResult({
    this.steps = const [],
    required this.failed,
    this.extraSteps = const [],
    required this.freedBytes,
    this.left = const [],
    required this.incomplete,
    required this.unsupported,
  });

  List<AppPurgeStep> steps;

  int failed;

  List<AppPurgeExtraStep> extraSteps;

  /// 所有链接都删了的文件的大小之和
  int freedBytes;

  /// 没腾出空间的文件
  List<AppPurgeLeft> left;

  bool incomplete;

  bool unsupported;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeResult &&
    _deepEquality.equals(other.steps, steps) &&
    other.failed == failed &&
    _deepEquality.equals(other.extraSteps, extraSteps) &&
    other.freedBytes == freedBytes &&
    _deepEquality.equals(other.left, left) &&
    other.incomplete == incomplete &&
    other.unsupported == unsupported;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (steps.hashCode) +
    (failed.hashCode) +
    (extraSteps.hashCode) +
    (freedBytes.hashCode) +
    (left.hashCode) +
    (incomplete.hashCode) +
    (unsupported.hashCode);

  @override
  String toString() => 'AppPurgeResult[steps=$steps, failed=$failed, extraSteps=$extraSteps, freedBytes=$freedBytes, left=$left, incomplete=$incomplete, unsupported=$unsupported]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'steps'] = this.steps;
      json[r'failed'] = this.failed;
      json[r'extra_steps'] = this.extraSteps;
      json[r'freed_bytes'] = this.freedBytes;
      json[r'left'] = this.left;
      json[r'incomplete'] = this.incomplete;
      json[r'unsupported'] = this.unsupported;
    return json;
  }

  /// Returns a new [AppPurgeResult] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeResult? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'steps'), 'Required key "AppPurgeResult[steps]" is missing from JSON.');
        assert(json[r'steps'] != null, 'Required key "AppPurgeResult[steps]" has a null value in JSON.');
        assert(json.containsKey(r'failed'), 'Required key "AppPurgeResult[failed]" is missing from JSON.');
        assert(json[r'failed'] != null, 'Required key "AppPurgeResult[failed]" has a null value in JSON.');
        assert(json.containsKey(r'extra_steps'), 'Required key "AppPurgeResult[extra_steps]" is missing from JSON.');
        assert(json[r'extra_steps'] != null, 'Required key "AppPurgeResult[extra_steps]" has a null value in JSON.');
        assert(json.containsKey(r'freed_bytes'), 'Required key "AppPurgeResult[freed_bytes]" is missing from JSON.');
        assert(json[r'freed_bytes'] != null, 'Required key "AppPurgeResult[freed_bytes]" has a null value in JSON.');
        assert(json.containsKey(r'left'), 'Required key "AppPurgeResult[left]" is missing from JSON.');
        assert(json[r'left'] != null, 'Required key "AppPurgeResult[left]" has a null value in JSON.');
        assert(json.containsKey(r'incomplete'), 'Required key "AppPurgeResult[incomplete]" is missing from JSON.');
        assert(json[r'incomplete'] != null, 'Required key "AppPurgeResult[incomplete]" has a null value in JSON.');
        assert(json.containsKey(r'unsupported'), 'Required key "AppPurgeResult[unsupported]" is missing from JSON.');
        assert(json[r'unsupported'] != null, 'Required key "AppPurgeResult[unsupported]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeResult(
        steps: AppPurgeStep.listFromJson(json[r'steps']),
        failed: mapValueOfType<int>(json, r'failed')!,
        extraSteps: AppPurgeExtraStep.listFromJson(json[r'extra_steps']),
        freedBytes: mapValueOfType<int>(json, r'freed_bytes')!,
        left: AppPurgeLeft.listFromJson(json[r'left']),
        incomplete: mapValueOfType<bool>(json, r'incomplete')!,
        unsupported: mapValueOfType<bool>(json, r'unsupported')!,
      );
    }
    return null;
  }

  static List<AppPurgeResult> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeResult>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeResult.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeResult> mapFromJson(dynamic json) {
    final map = <String, AppPurgeResult>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeResult.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeResult-objects as value to a dart map
  static Map<String, List<AppPurgeResult>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeResult>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeResult.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'steps',
    'failed',
    'extra_steps',
    'freed_bytes',
    'left',
    'incomplete',
    'unsupported',
  };
}

