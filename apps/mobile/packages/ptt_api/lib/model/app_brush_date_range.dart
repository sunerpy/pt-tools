//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppBrushDateRange {
  /// Returns a new [AppBrushDateRange] instance.
  AppBrushDateRange({
    required this.from,
    required this.to,
  });

  /// 开始日期，YYYY-MM-DD
  String from;

  /// 结束日期，YYYY-MM-DD（含这一天）
  String to;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppBrushDateRange &&
    other.from == from &&
    other.to == to;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (from.hashCode) +
    (to.hashCode);

  @override
  String toString() => 'AppBrushDateRange[from=$from, to=$to]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'from'] = this.from;
      json[r'to'] = this.to;
    return json;
  }

  /// Returns a new [AppBrushDateRange] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppBrushDateRange? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'from'), 'Required key "AppBrushDateRange[from]" is missing from JSON.');
        assert(json[r'from'] != null, 'Required key "AppBrushDateRange[from]" has a null value in JSON.');
        assert(json.containsKey(r'to'), 'Required key "AppBrushDateRange[to]" is missing from JSON.');
        assert(json[r'to'] != null, 'Required key "AppBrushDateRange[to]" has a null value in JSON.');
        return true;
      }());

      return AppBrushDateRange(
        from: mapValueOfType<String>(json, r'from')!,
        to: mapValueOfType<String>(json, r'to')!,
      );
    }
    return null;
  }

  static List<AppBrushDateRange> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppBrushDateRange>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppBrushDateRange.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppBrushDateRange> mapFromJson(dynamic json) {
    final map = <String, AppBrushDateRange>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppBrushDateRange.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppBrushDateRange-objects as value to a dart map
  static Map<String, List<AppBrushDateRange>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppBrushDateRange>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppBrushDateRange.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'from',
    'to',
  };
}

