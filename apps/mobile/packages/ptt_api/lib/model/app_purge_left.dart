//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeLeft {
  /// Returns a new [AppPurgeLeft] instance.
  AppPurgeLeft({
    required this.name,
    required this.remaining,
    required this.missing,
  });

  String name;

  /// 还在的路径有几个
  int remaining;

  /// 看不到的位置还有几个链接；null 是不知道
  int? missing;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeLeft &&
    other.name == name &&
    other.remaining == remaining &&
    other.missing == missing;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (name.hashCode) +
    (remaining.hashCode) +
    (missing == null ? 0 : missing!.hashCode);

  @override
  String toString() => 'AppPurgeLeft[name=$name, remaining=$remaining, missing=$missing]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'name'] = this.name;
      json[r'remaining'] = this.remaining;
    if (this.missing != null) {
      json[r'missing'] = this.missing;
    } else {
      json[r'missing'] = null;
    }
    return json;
  }

  /// Returns a new [AppPurgeLeft] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeLeft? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'name'), 'Required key "AppPurgeLeft[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppPurgeLeft[name]" has a null value in JSON.');
        assert(json.containsKey(r'remaining'), 'Required key "AppPurgeLeft[remaining]" is missing from JSON.');
        assert(json[r'remaining'] != null, 'Required key "AppPurgeLeft[remaining]" has a null value in JSON.');
        assert(json.containsKey(r'missing'), 'Required key "AppPurgeLeft[missing]" is missing from JSON.');
        return true;
      }());

      return AppPurgeLeft(
        name: mapValueOfType<String>(json, r'name')!,
        remaining: mapValueOfType<int>(json, r'remaining')!,
        missing: mapValueOfType<int>(json, r'missing'),
      );
    }
    return null;
  }

  static List<AppPurgeLeft> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeLeft>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeLeft.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeLeft> mapFromJson(dynamic json) {
    final map = <String, AppPurgeLeft>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeLeft.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeLeft-objects as value to a dart map
  static Map<String, List<AppPurgeLeft>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeLeft>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeLeft.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'name',
    'remaining',
    'missing',
  };
}

