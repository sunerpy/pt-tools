//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeStep {
  /// Returns a new [AppPurgeStep] instance.
  AppPurgeStep({
    required this.kind,
    required this.target,
    required this.ok,
    required this.message,
  });

  AppPurgeStepKindEnum kind;

  String target;

  bool ok;

  String message;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeStep &&
    other.kind == kind &&
    other.target == target &&
    other.ok == ok &&
    other.message == message;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (kind.hashCode) +
    (target.hashCode) +
    (ok.hashCode) +
    (message.hashCode);

  @override
  String toString() => 'AppPurgeStep[kind=$kind, target=$target, ok=$ok, message=$message]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'kind'] = this.kind;
      json[r'target'] = this.target;
      json[r'ok'] = this.ok;
      json[r'message'] = this.message;
    return json;
  }

  /// Returns a new [AppPurgeStep] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeStep? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'kind'), 'Required key "AppPurgeStep[kind]" is missing from JSON.');
        assert(json[r'kind'] != null, 'Required key "AppPurgeStep[kind]" has a null value in JSON.');
        assert(json.containsKey(r'target'), 'Required key "AppPurgeStep[target]" is missing from JSON.');
        assert(json[r'target'] != null, 'Required key "AppPurgeStep[target]" has a null value in JSON.');
        assert(json.containsKey(r'ok'), 'Required key "AppPurgeStep[ok]" is missing from JSON.');
        assert(json[r'ok'] != null, 'Required key "AppPurgeStep[ok]" has a null value in JSON.');
        assert(json.containsKey(r'message'), 'Required key "AppPurgeStep[message]" is missing from JSON.');
        assert(json[r'message'] != null, 'Required key "AppPurgeStep[message]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeStep(
        kind: AppPurgeStepKindEnum.fromJson(json[r'kind'])!,
        target: mapValueOfType<String>(json, r'target')!,
        ok: mapValueOfType<bool>(json, r'ok')!,
        message: mapValueOfType<String>(json, r'message')!,
      );
    }
    return null;
  }

  static List<AppPurgeStep> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeStep>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeStep.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeStep> mapFromJson(dynamic json) {
    final map = <String, AppPurgeStep>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeStep.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeStep-objects as value to a dart map
  static Map<String, List<AppPurgeStep>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeStep>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeStep.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'kind',
    'target',
    'ok',
    'message',
  };
}


enum AppPurgeStepKindEnum {
  subscription._(r'subscription'),
  torrent._(r'torrent'),
  file._(r'file'),
  links._(r'links'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppPurgeStepKindEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppPurgeStepKindEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppPurgeStepKindEnum? fromJson(dynamic value) => AppPurgeStepKindEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppPurgeStepKindEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppPurgeStepKindEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeStepKindEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeStepKindEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppPurgeStepKindEnum] to String,
/// and [decode] dynamic data back to [AppPurgeStepKindEnum].
class AppPurgeStepKindEnumTypeTransformer {
  factory AppPurgeStepKindEnumTypeTransformer() => _instance ??= const AppPurgeStepKindEnumTypeTransformer._();

  const AppPurgeStepKindEnumTypeTransformer._();

  String encode(AppPurgeStepKindEnum data) => data._value;

  /// Returns the instance of [AppPurgeStepKindEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppPurgeStepKindEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppPurgeStepKindEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'subscription': return AppPurgeStepKindEnum.subscription;
        case r'torrent': return AppPurgeStepKindEnum.torrent;
        case r'file': return AppPurgeStepKindEnum.file;
        case r'links': return AppPurgeStepKindEnum.links;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppPurgeStepKindEnumTypeTransformer? _instance;
}


