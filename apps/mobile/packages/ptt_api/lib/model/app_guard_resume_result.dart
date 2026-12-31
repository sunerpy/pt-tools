//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppGuardResumeResult {
  /// Returns a new [AppGuardResumeResult] instance.
  AppGuardResumeResult({
    required this.site,
    required this.resumeTorrents,
    required this.resumed,
    required this.pending,
    required this.gone,
    required this.kept,
    required this.message,
  });

  String site;

  bool resumeTorrents;

  /// 读回确认已开始的种子数
  int resumed;

  /// 尚未成功开始的种子数（下载器连不上等，之后自动重试）
  int pending;

  /// 已不在下载器里的种子数
  int gone;

  /// 选了不恢复、保持暂停的种子数
  int kept;

  /// 一句话的结果
  String message;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppGuardResumeResult &&
    other.site == site &&
    other.resumeTorrents == resumeTorrents &&
    other.resumed == resumed &&
    other.pending == pending &&
    other.gone == gone &&
    other.kept == kept &&
    other.message == message;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (site.hashCode) +
    (resumeTorrents.hashCode) +
    (resumed.hashCode) +
    (pending.hashCode) +
    (gone.hashCode) +
    (kept.hashCode) +
    (message.hashCode);

  @override
  String toString() => 'AppGuardResumeResult[site=$site, resumeTorrents=$resumeTorrents, resumed=$resumed, pending=$pending, gone=$gone, kept=$kept, message=$message]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'site'] = this.site;
      json[r'resume_torrents'] = this.resumeTorrents;
      json[r'resumed'] = this.resumed;
      json[r'pending'] = this.pending;
      json[r'gone'] = this.gone;
      json[r'kept'] = this.kept;
      json[r'message'] = this.message;
    return json;
  }

  /// Returns a new [AppGuardResumeResult] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppGuardResumeResult? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'site'), 'Required key "AppGuardResumeResult[site]" is missing from JSON.');
        assert(json[r'site'] != null, 'Required key "AppGuardResumeResult[site]" has a null value in JSON.');
        assert(json.containsKey(r'resume_torrents'), 'Required key "AppGuardResumeResult[resume_torrents]" is missing from JSON.');
        assert(json[r'resume_torrents'] != null, 'Required key "AppGuardResumeResult[resume_torrents]" has a null value in JSON.');
        assert(json.containsKey(r'resumed'), 'Required key "AppGuardResumeResult[resumed]" is missing from JSON.');
        assert(json[r'resumed'] != null, 'Required key "AppGuardResumeResult[resumed]" has a null value in JSON.');
        assert(json.containsKey(r'pending'), 'Required key "AppGuardResumeResult[pending]" is missing from JSON.');
        assert(json[r'pending'] != null, 'Required key "AppGuardResumeResult[pending]" has a null value in JSON.');
        assert(json.containsKey(r'gone'), 'Required key "AppGuardResumeResult[gone]" is missing from JSON.');
        assert(json[r'gone'] != null, 'Required key "AppGuardResumeResult[gone]" has a null value in JSON.');
        assert(json.containsKey(r'kept'), 'Required key "AppGuardResumeResult[kept]" is missing from JSON.');
        assert(json[r'kept'] != null, 'Required key "AppGuardResumeResult[kept]" has a null value in JSON.');
        assert(json.containsKey(r'message'), 'Required key "AppGuardResumeResult[message]" is missing from JSON.');
        assert(json[r'message'] != null, 'Required key "AppGuardResumeResult[message]" has a null value in JSON.');
        return true;
      }());

      return AppGuardResumeResult(
        site: mapValueOfType<String>(json, r'site')!,
        resumeTorrents: mapValueOfType<bool>(json, r'resume_torrents')!,
        resumed: mapValueOfType<int>(json, r'resumed')!,
        pending: mapValueOfType<int>(json, r'pending')!,
        gone: mapValueOfType<int>(json, r'gone')!,
        kept: mapValueOfType<int>(json, r'kept')!,
        message: mapValueOfType<String>(json, r'message')!,
      );
    }
    return null;
  }

  static List<AppGuardResumeResult> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardResumeResult>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardResumeResult.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppGuardResumeResult> mapFromJson(dynamic json) {
    final map = <String, AppGuardResumeResult>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppGuardResumeResult.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppGuardResumeResult-objects as value to a dart map
  static Map<String, List<AppGuardResumeResult>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppGuardResumeResult>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppGuardResumeResult.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'site',
    'resume_torrents',
    'resumed',
    'pending',
    'gone',
    'kept',
    'message',
  };
}

