//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeRequest {
  /// Returns a new [AppPurgeRequest] instance.
  AppPurgeRequest({
    required this.scanId,
    this.confirmProtected = const [],
    this.subscription,
  });

  String scanId;

  List<AppPurgeKey> confirmProtected;

  /// 订阅怎么办，默认 pause
  AppPurgeRequestSubscriptionEnum? subscription;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeRequest &&
    other.scanId == scanId &&
    _deepEquality.equals(other.confirmProtected, confirmProtected) &&
    other.subscription == subscription;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (scanId.hashCode) +
    (confirmProtected.hashCode) +
    (subscription == null ? 0 : subscription!.hashCode);

  @override
  String toString() => 'AppPurgeRequest[scanId=$scanId, confirmProtected=$confirmProtected, subscription=$subscription]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'scan_id'] = this.scanId;
      json[r'confirm_protected'] = this.confirmProtected;
    if (this.subscription != null) {
      json[r'subscription'] = this.subscription;
    } else {
      json[r'subscription'] = null;
    }
    return json;
  }

  /// Returns a new [AppPurgeRequest] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeRequest? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'scan_id'), 'Required key "AppPurgeRequest[scan_id]" is missing from JSON.');
        assert(json[r'scan_id'] != null, 'Required key "AppPurgeRequest[scan_id]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeRequest(
        scanId: mapValueOfType<String>(json, r'scan_id')!,
        confirmProtected: AppPurgeKey.listFromJson(json[r'confirm_protected']),
        subscription: AppPurgeRequestSubscriptionEnum.fromJson(json[r'subscription']),
      );
    }
    return null;
  }

  static List<AppPurgeRequest> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeRequest>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeRequest.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeRequest> mapFromJson(dynamic json) {
    final map = <String, AppPurgeRequest>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeRequest.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeRequest-objects as value to a dart map
  static Map<String, List<AppPurgeRequest>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeRequest>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeRequest.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'scan_id',
  };
}

/// 订阅怎么办，默认 pause
enum AppPurgeRequestSubscriptionEnum {
  pause._(r'pause'),
  keep._(r'keep'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppPurgeRequestSubscriptionEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppPurgeRequestSubscriptionEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppPurgeRequestSubscriptionEnum? fromJson(dynamic value) => AppPurgeRequestSubscriptionEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppPurgeRequestSubscriptionEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppPurgeRequestSubscriptionEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeRequestSubscriptionEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeRequestSubscriptionEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppPurgeRequestSubscriptionEnum] to String,
/// and [decode] dynamic data back to [AppPurgeRequestSubscriptionEnum].
class AppPurgeRequestSubscriptionEnumTypeTransformer {
  factory AppPurgeRequestSubscriptionEnumTypeTransformer() => _instance ??= const AppPurgeRequestSubscriptionEnumTypeTransformer._();

  const AppPurgeRequestSubscriptionEnumTypeTransformer._();

  String encode(AppPurgeRequestSubscriptionEnum data) => data._value;

  /// Returns the instance of [AppPurgeRequestSubscriptionEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppPurgeRequestSubscriptionEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppPurgeRequestSubscriptionEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'pause': return AppPurgeRequestSubscriptionEnum.pause;
        case r'keep': return AppPurgeRequestSubscriptionEnum.keep;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppPurgeRequestSubscriptionEnumTypeTransformer? _instance;
}


