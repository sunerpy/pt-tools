//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppBrushLowYieldRule {
  /// Returns a new [AppBrushLowYieldRule] instance.
  AppBrushLowYieldRule({
    this.name,
    required this.windowMin,
    required this.maxUploadKbs,
    this.minSeeds,
    this.minSizeGb,
    this.maxSizeGb,
    this.progress,
  });

  /// 组名，最多 20 个字；空的时候运行记录里写「第几组」
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? name;

  /// 看最近多少分钟
  ///
  /// Minimum value: 5
  /// Maximum value: 1440
  int windowMin;

  /// 这段时间的平均上传低于多少 KB/s（必填，大于 0）
  num maxUploadKbs;

  /// 窗口里种子群做种人数的最大值不少于它，0 不看人数
  ///
  /// Minimum value: 0
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? minSeeds;

  /// 体积下限（GB），0 不限
  ///
  /// Minimum value: 0
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  num? minSizeGb;

  /// 体积上限（GB），0 不限
  ///
  /// Minimum value: 0
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  num? maxSizeGb;

  /// 只看哪些种子：空不限、downloading 下载中、completed 已下完
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? progress;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppBrushLowYieldRule &&
    other.name == name &&
    other.windowMin == windowMin &&
    other.maxUploadKbs == maxUploadKbs &&
    other.minSeeds == minSeeds &&
    other.minSizeGb == minSizeGb &&
    other.maxSizeGb == maxSizeGb &&
    other.progress == progress;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (name == null ? 0 : name!.hashCode) +
    (windowMin.hashCode) +
    (maxUploadKbs.hashCode) +
    (minSeeds == null ? 0 : minSeeds!.hashCode) +
    (minSizeGb == null ? 0 : minSizeGb!.hashCode) +
    (maxSizeGb == null ? 0 : maxSizeGb!.hashCode) +
    (progress == null ? 0 : progress!.hashCode);

  @override
  String toString() => 'AppBrushLowYieldRule[name=$name, windowMin=$windowMin, maxUploadKbs=$maxUploadKbs, minSeeds=$minSeeds, minSizeGb=$minSizeGb, maxSizeGb=$maxSizeGb, progress=$progress]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
    if (this.name != null) {
      json[r'name'] = this.name;
    } else {
      json[r'name'] = null;
    }
      json[r'window_min'] = this.windowMin;
      json[r'max_upload_kbs'] = this.maxUploadKbs;
    if (this.minSeeds != null) {
      json[r'min_seeds'] = this.minSeeds;
    } else {
      json[r'min_seeds'] = null;
    }
    if (this.minSizeGb != null) {
      json[r'min_size_gb'] = this.minSizeGb;
    } else {
      json[r'min_size_gb'] = null;
    }
    if (this.maxSizeGb != null) {
      json[r'max_size_gb'] = this.maxSizeGb;
    } else {
      json[r'max_size_gb'] = null;
    }
    if (this.progress != null) {
      json[r'progress'] = this.progress;
    } else {
      json[r'progress'] = null;
    }
    return json;
  }

  /// Returns a new [AppBrushLowYieldRule] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppBrushLowYieldRule? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'window_min'), 'Required key "AppBrushLowYieldRule[window_min]" is missing from JSON.');
        assert(json[r'window_min'] != null, 'Required key "AppBrushLowYieldRule[window_min]" has a null value in JSON.');
        assert(json.containsKey(r'max_upload_kbs'), 'Required key "AppBrushLowYieldRule[max_upload_kbs]" is missing from JSON.');
        assert(json[r'max_upload_kbs'] != null, 'Required key "AppBrushLowYieldRule[max_upload_kbs]" has a null value in JSON.');
        return true;
      }());

      return AppBrushLowYieldRule(
        name: mapValueOfType<String>(json, r'name'),
        windowMin: mapValueOfType<int>(json, r'window_min')!,
        maxUploadKbs: num.parse('${json[r'max_upload_kbs']}'),
        minSeeds: mapValueOfType<int>(json, r'min_seeds'),
        minSizeGb: json[r'min_size_gb'] == null
            ? null
            : num.parse('${json[r'min_size_gb']}'),
        maxSizeGb: json[r'max_size_gb'] == null
            ? null
            : num.parse('${json[r'max_size_gb']}'),
        progress: mapValueOfType<String>(json, r'progress'),
      );
    }
    return null;
  }

  static List<AppBrushLowYieldRule> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppBrushLowYieldRule>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppBrushLowYieldRule.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppBrushLowYieldRule> mapFromJson(dynamic json) {
    final map = <String, AppBrushLowYieldRule>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppBrushLowYieldRule.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppBrushLowYieldRule-objects as value to a dart map
  static Map<String, List<AppBrushLowYieldRule>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppBrushLowYieldRule>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppBrushLowYieldRule.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'window_min',
    'max_upload_kbs',
  };
}

