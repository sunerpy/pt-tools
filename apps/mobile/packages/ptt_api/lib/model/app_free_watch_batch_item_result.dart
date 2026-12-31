//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppFreeWatchBatchItemResult {
  /// Returns a new [AppFreeWatchBatchItemResult] instance.
  AppFreeWatchBatchItemResult({
    required this.site,
    required this.torrentId,
    required this.result,
    this.reason,
    this.message,
    this.id,
  });

  String site;

  String torrentId;

  AppFreeWatchBatchItemResultResultEnum result;

  /// 跳过的原因：invalid 站点或编号不对、duplicate 同一批里重复、site_unsupported 站点不能等免费、 exists 已经有一条记录（不论状态）、pushed 种子记录里推送过、blocked 拉黑了、limit 在等的满了
  AppFreeWatchBatchItemResultReasonEnum? reason;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? message;

  /// 新记录的编号；exists 时是已有的那条
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? id;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppFreeWatchBatchItemResult &&
    other.site == site &&
    other.torrentId == torrentId &&
    other.result == result &&
    other.reason == reason &&
    other.message == message &&
    other.id == id;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (site.hashCode) +
    (torrentId.hashCode) +
    (result.hashCode) +
    (reason == null ? 0 : reason!.hashCode) +
    (message == null ? 0 : message!.hashCode) +
    (id == null ? 0 : id!.hashCode);

  @override
  String toString() => 'AppFreeWatchBatchItemResult[site=$site, torrentId=$torrentId, result=$result, reason=$reason, message=$message, id=$id]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'site'] = this.site;
      json[r'torrent_id'] = this.torrentId;
      json[r'result'] = this.result;
    if (this.reason != null) {
      json[r'reason'] = this.reason;
    } else {
      json[r'reason'] = null;
    }
    if (this.message != null) {
      json[r'message'] = this.message;
    } else {
      json[r'message'] = null;
    }
    if (this.id != null) {
      json[r'id'] = this.id;
    } else {
      json[r'id'] = null;
    }
    return json;
  }

  /// Returns a new [AppFreeWatchBatchItemResult] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppFreeWatchBatchItemResult? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'site'), 'Required key "AppFreeWatchBatchItemResult[site]" is missing from JSON.');
        assert(json[r'site'] != null, 'Required key "AppFreeWatchBatchItemResult[site]" has a null value in JSON.');
        assert(json.containsKey(r'torrent_id'), 'Required key "AppFreeWatchBatchItemResult[torrent_id]" is missing from JSON.');
        assert(json[r'torrent_id'] != null, 'Required key "AppFreeWatchBatchItemResult[torrent_id]" has a null value in JSON.');
        assert(json.containsKey(r'result'), 'Required key "AppFreeWatchBatchItemResult[result]" is missing from JSON.');
        assert(json[r'result'] != null, 'Required key "AppFreeWatchBatchItemResult[result]" has a null value in JSON.');
        return true;
      }());

      return AppFreeWatchBatchItemResult(
        site: mapValueOfType<String>(json, r'site')!,
        torrentId: mapValueOfType<String>(json, r'torrent_id')!,
        result: AppFreeWatchBatchItemResultResultEnum.fromJson(json[r'result'])!,
        reason: AppFreeWatchBatchItemResultReasonEnum.fromJson(json[r'reason']),
        message: mapValueOfType<String>(json, r'message'),
        id: mapValueOfType<int>(json, r'id'),
      );
    }
    return null;
  }

  static List<AppFreeWatchBatchItemResult> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchBatchItemResult>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchBatchItemResult.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppFreeWatchBatchItemResult> mapFromJson(dynamic json) {
    final map = <String, AppFreeWatchBatchItemResult>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppFreeWatchBatchItemResult.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppFreeWatchBatchItemResult-objects as value to a dart map
  static Map<String, List<AppFreeWatchBatchItemResult>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppFreeWatchBatchItemResult>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppFreeWatchBatchItemResult.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'site',
    'torrent_id',
    'result',
  };
}


enum AppFreeWatchBatchItemResultResultEnum {
  created._(r'created'),
  wouldCreate._(r'would_create'),
  skipped._(r'skipped'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppFreeWatchBatchItemResultResultEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppFreeWatchBatchItemResultResultEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppFreeWatchBatchItemResultResultEnum? fromJson(dynamic value) => AppFreeWatchBatchItemResultResultEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppFreeWatchBatchItemResultResultEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppFreeWatchBatchItemResultResultEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchBatchItemResultResultEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchBatchItemResultResultEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppFreeWatchBatchItemResultResultEnum] to String,
/// and [decode] dynamic data back to [AppFreeWatchBatchItemResultResultEnum].
class AppFreeWatchBatchItemResultResultEnumTypeTransformer {
  factory AppFreeWatchBatchItemResultResultEnumTypeTransformer() => _instance ??= const AppFreeWatchBatchItemResultResultEnumTypeTransformer._();

  const AppFreeWatchBatchItemResultResultEnumTypeTransformer._();

  String encode(AppFreeWatchBatchItemResultResultEnum data) => data._value;

  /// Returns the instance of [AppFreeWatchBatchItemResultResultEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppFreeWatchBatchItemResultResultEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppFreeWatchBatchItemResultResultEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'created': return AppFreeWatchBatchItemResultResultEnum.created;
        case r'would_create': return AppFreeWatchBatchItemResultResultEnum.wouldCreate;
        case r'skipped': return AppFreeWatchBatchItemResultResultEnum.skipped;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppFreeWatchBatchItemResultResultEnumTypeTransformer? _instance;
}


/// 跳过的原因：invalid 站点或编号不对、duplicate 同一批里重复、site_unsupported 站点不能等免费、 exists 已经有一条记录（不论状态）、pushed 种子记录里推送过、blocked 拉黑了、limit 在等的满了
enum AppFreeWatchBatchItemResultReasonEnum {
  invalid._(r'invalid'),
  duplicate._(r'duplicate'),
  siteUnsupported._(r'site_unsupported'),
  exists._(r'exists'),
  pushed._(r'pushed'),
  blocked._(r'blocked'),
  limit._(r'limit'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppFreeWatchBatchItemResultReasonEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppFreeWatchBatchItemResultReasonEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppFreeWatchBatchItemResultReasonEnum? fromJson(dynamic value) => AppFreeWatchBatchItemResultReasonEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppFreeWatchBatchItemResultReasonEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppFreeWatchBatchItemResultReasonEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchBatchItemResultReasonEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchBatchItemResultReasonEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppFreeWatchBatchItemResultReasonEnum] to String,
/// and [decode] dynamic data back to [AppFreeWatchBatchItemResultReasonEnum].
class AppFreeWatchBatchItemResultReasonEnumTypeTransformer {
  factory AppFreeWatchBatchItemResultReasonEnumTypeTransformer() => _instance ??= const AppFreeWatchBatchItemResultReasonEnumTypeTransformer._();

  const AppFreeWatchBatchItemResultReasonEnumTypeTransformer._();

  String encode(AppFreeWatchBatchItemResultReasonEnum data) => data._value;

  /// Returns the instance of [AppFreeWatchBatchItemResultReasonEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppFreeWatchBatchItemResultReasonEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppFreeWatchBatchItemResultReasonEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'invalid': return AppFreeWatchBatchItemResultReasonEnum.invalid;
        case r'duplicate': return AppFreeWatchBatchItemResultReasonEnum.duplicate;
        case r'site_unsupported': return AppFreeWatchBatchItemResultReasonEnum.siteUnsupported;
        case r'exists': return AppFreeWatchBatchItemResultReasonEnum.exists;
        case r'pushed': return AppFreeWatchBatchItemResultReasonEnum.pushed;
        case r'blocked': return AppFreeWatchBatchItemResultReasonEnum.blocked;
        case r'limit': return AppFreeWatchBatchItemResultReasonEnum.limit;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppFreeWatchBatchItemResultReasonEnumTypeTransformer? _instance;
}


