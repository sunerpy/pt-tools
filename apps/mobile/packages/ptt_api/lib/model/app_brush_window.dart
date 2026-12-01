//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppBrushWindow {
  /// Returns a new [AppBrushWindow] instance.
  AppBrushWindow({
    this.days = const [],
    this.dayType,
    required this.start,
    required this.end,
  });

  /// 星期几（0 是星期日）；空数组是每天。按日子类型选日子时留空
  List<int> days;

  /// 按主机内置的节假日日历选日子（不给是按星期）：workday 工作日（含调休上班）、weekend 周末、holiday 工作日里的法定假日
  AppBrushWindowDayTypeEnum? dayType;

  /// 开始，HH:MM
  String start;

  /// 结束，HH:MM；不晚于开始时表示到次日，等于开始是 24 小时
  String end;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppBrushWindow &&
    _deepEquality.equals(other.days, days) &&
    other.dayType == dayType &&
    other.start == start &&
    other.end == end;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (days.hashCode) +
    (dayType == null ? 0 : dayType!.hashCode) +
    (start.hashCode) +
    (end.hashCode);

  @override
  String toString() => 'AppBrushWindow[days=$days, dayType=$dayType, start=$start, end=$end]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'days'] = this.days;
    if (this.dayType != null) {
      json[r'day_type'] = this.dayType;
    } else {
      json[r'day_type'] = null;
    }
      json[r'start'] = this.start;
      json[r'end'] = this.end;
    return json;
  }

  /// Returns a new [AppBrushWindow] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppBrushWindow? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'days'), 'Required key "AppBrushWindow[days]" is missing from JSON.');
        assert(json[r'days'] != null, 'Required key "AppBrushWindow[days]" has a null value in JSON.');
        assert(json.containsKey(r'start'), 'Required key "AppBrushWindow[start]" is missing from JSON.');
        assert(json[r'start'] != null, 'Required key "AppBrushWindow[start]" has a null value in JSON.');
        assert(json.containsKey(r'end'), 'Required key "AppBrushWindow[end]" is missing from JSON.');
        assert(json[r'end'] != null, 'Required key "AppBrushWindow[end]" has a null value in JSON.');
        return true;
      }());

      return AppBrushWindow(
        days: json[r'days'] is Iterable
            ? (json[r'days'] as Iterable).cast<int>().toList(growable: false)
            : const [],
        dayType: AppBrushWindowDayTypeEnum.fromJson(json[r'day_type']),
        start: mapValueOfType<String>(json, r'start')!,
        end: mapValueOfType<String>(json, r'end')!,
      );
    }
    return null;
  }

  static List<AppBrushWindow> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppBrushWindow>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppBrushWindow.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppBrushWindow> mapFromJson(dynamic json) {
    final map = <String, AppBrushWindow>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppBrushWindow.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppBrushWindow-objects as value to a dart map
  static Map<String, List<AppBrushWindow>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppBrushWindow>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppBrushWindow.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'days',
    'start',
    'end',
  };
}

/// 按主机内置的节假日日历选日子（不给是按星期）：workday 工作日（含调休上班）、weekend 周末、holiday 工作日里的法定假日
enum AppBrushWindowDayTypeEnum {
  workday._(r'workday'),
  weekend._(r'weekend'),
  holiday._(r'holiday'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppBrushWindowDayTypeEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppBrushWindowDayTypeEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppBrushWindowDayTypeEnum? fromJson(dynamic value) => AppBrushWindowDayTypeEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppBrushWindowDayTypeEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppBrushWindowDayTypeEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppBrushWindowDayTypeEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppBrushWindowDayTypeEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppBrushWindowDayTypeEnum] to String,
/// and [decode] dynamic data back to [AppBrushWindowDayTypeEnum].
class AppBrushWindowDayTypeEnumTypeTransformer {
  factory AppBrushWindowDayTypeEnumTypeTransformer() => _instance ??= const AppBrushWindowDayTypeEnumTypeTransformer._();

  const AppBrushWindowDayTypeEnumTypeTransformer._();

  String encode(AppBrushWindowDayTypeEnum data) => data._value;

  /// Returns the instance of [AppBrushWindowDayTypeEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppBrushWindowDayTypeEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppBrushWindowDayTypeEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'workday': return AppBrushWindowDayTypeEnum.workday;
        case r'weekend': return AppBrushWindowDayTypeEnum.weekend;
        case r'holiday': return AppBrushWindowDayTypeEnum.holiday;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppBrushWindowDayTypeEnumTypeTransformer? _instance;
}


