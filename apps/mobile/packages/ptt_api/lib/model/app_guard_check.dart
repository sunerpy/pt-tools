//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppGuardCheck {
  /// Returns a new [AppGuardCheck] instance.
  AppGuardCheck({
    required this.at,
    required this.evaluated,
    this.skip,
    this.signal,
    this.reason,
    this.metrics,
  });

  /// Unix 秒
  int at;

  /// 这次判断了没有
  bool evaluated;

  /// 没判断的原因，例如「数据不足 6 小时，还不判断」「有下载器没读到，这次不判断」
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? skip;

  AppGuardCheckSignalEnum? signal;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? reason;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  AppGuardMetrics? metrics;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppGuardCheck &&
    other.at == at &&
    other.evaluated == evaluated &&
    other.skip == skip &&
    other.signal == signal &&
    other.reason == reason &&
    other.metrics == metrics;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (at.hashCode) +
    (evaluated.hashCode) +
    (skip == null ? 0 : skip!.hashCode) +
    (signal == null ? 0 : signal!.hashCode) +
    (reason == null ? 0 : reason!.hashCode) +
    (metrics == null ? 0 : metrics!.hashCode);

  @override
  String toString() => 'AppGuardCheck[at=$at, evaluated=$evaluated, skip=$skip, signal=$signal, reason=$reason, metrics=$metrics]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'at'] = this.at;
      json[r'evaluated'] = this.evaluated;
    if (this.skip != null) {
      json[r'skip'] = this.skip;
    } else {
      json[r'skip'] = null;
    }
    if (this.signal != null) {
      json[r'signal'] = this.signal;
    } else {
      json[r'signal'] = null;
    }
    if (this.reason != null) {
      json[r'reason'] = this.reason;
    } else {
      json[r'reason'] = null;
    }
    if (this.metrics != null) {
      json[r'metrics'] = this.metrics;
    } else {
      json[r'metrics'] = null;
    }
    return json;
  }

  /// Returns a new [AppGuardCheck] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppGuardCheck? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'at'), 'Required key "AppGuardCheck[at]" is missing from JSON.');
        assert(json[r'at'] != null, 'Required key "AppGuardCheck[at]" has a null value in JSON.');
        assert(json.containsKey(r'evaluated'), 'Required key "AppGuardCheck[evaluated]" is missing from JSON.');
        assert(json[r'evaluated'] != null, 'Required key "AppGuardCheck[evaluated]" has a null value in JSON.');
        return true;
      }());

      return AppGuardCheck(
        at: mapValueOfType<int>(json, r'at')!,
        evaluated: mapValueOfType<bool>(json, r'evaluated')!,
        skip: mapValueOfType<String>(json, r'skip'),
        signal: AppGuardCheckSignalEnum.fromJson(json[r'signal']),
        reason: mapValueOfType<String>(json, r'reason'),
        metrics: AppGuardMetrics.fromJson(json[r'metrics']),
      );
    }
    return null;
  }

  static List<AppGuardCheck> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardCheck>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardCheck.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppGuardCheck> mapFromJson(dynamic json) {
    final map = <String, AppGuardCheck>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppGuardCheck.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppGuardCheck-objects as value to a dart map
  static Map<String, List<AppGuardCheck>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppGuardCheck>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppGuardCheck.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'at',
    'evaluated',
  };
}


enum AppGuardCheckSignalEnum {
  billable._(r'billable'),
  ratioDrop._(r'ratio_drop'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppGuardCheckSignalEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppGuardCheckSignalEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppGuardCheckSignalEnum? fromJson(dynamic value) => AppGuardCheckSignalEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppGuardCheckSignalEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppGuardCheckSignalEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardCheckSignalEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardCheckSignalEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppGuardCheckSignalEnum] to String,
/// and [decode] dynamic data back to [AppGuardCheckSignalEnum].
class AppGuardCheckSignalEnumTypeTransformer {
  factory AppGuardCheckSignalEnumTypeTransformer() => _instance ??= const AppGuardCheckSignalEnumTypeTransformer._();

  const AppGuardCheckSignalEnumTypeTransformer._();

  String encode(AppGuardCheckSignalEnum data) => data._value;

  /// Returns the instance of [AppGuardCheckSignalEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppGuardCheckSignalEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppGuardCheckSignalEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'billable': return AppGuardCheckSignalEnum.billable;
        case r'ratio_drop': return AppGuardCheckSignalEnum.ratioDrop;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppGuardCheckSignalEnumTypeTransformer? _instance;
}


