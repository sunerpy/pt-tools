//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppGuardSite {
  /// Returns a new [AppGuardSite] instance.
  AppGuardSite({
    required this.site,
    required this.name,
    required this.state,
    this.signal,
    this.signalLabel,
    this.reason,
    this.trippedAt,
    this.metrics,
    this.resumedAt,
    this.resumedBy,
    required this.disabled,
    required this.active,
    required this.paused,
    required this.pausePending,
    required this.resumePending,
    this.lastSampleAt,
    this.lastCheck,
  });

  /// 站点 ID（小写）
  String site;

  /// 显示名
  String name;

  AppGuardSiteStateEnum state;

  /// 触发的信号（只在 tripped 时有）：billable 计费下载异常、ratio_drop 分享率异常下降
  AppGuardSiteSignalEnum? signal;

  /// 信号的中文名
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? signalLabel;

  /// 触发的原因（中文，带窗口、增量与阈值）
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? reason;

  /// Unix 秒；只在 tripped 时有
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? trippedAt;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  AppGuardMetrics? metrics;

  /// Unix 秒；最近一次手动恢复的时间
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? resumedAt;

  /// 最近一次是谁恢复的：web:用户名、api_token:令牌编号、remote_device:设备编号，或 ChatOps 的「通道:用户」
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? resumedBy;

  /// 站点设置里关掉了保护
  bool disabled;

  /// 有下载入口（启用的刷流、RSS、等免费或订阅），按检测间隔刷新并判断
  bool active;

  /// 保护暂停着的种子数
  int paused;

  /// 尚未暂停成功的种子数（下载器连不上等，之后重试）
  int pausePending;

  /// 恢复以后尚未成功开始的种子数（之后重试）
  int resumePending;

  /// Unix 秒；最近一个样本的时间
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? lastSampleAt;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  AppGuardCheck? lastCheck;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppGuardSite &&
    other.site == site &&
    other.name == name &&
    other.state == state &&
    other.signal == signal &&
    other.signalLabel == signalLabel &&
    other.reason == reason &&
    other.trippedAt == trippedAt &&
    other.metrics == metrics &&
    other.resumedAt == resumedAt &&
    other.resumedBy == resumedBy &&
    other.disabled == disabled &&
    other.active == active &&
    other.paused == paused &&
    other.pausePending == pausePending &&
    other.resumePending == resumePending &&
    other.lastSampleAt == lastSampleAt &&
    other.lastCheck == lastCheck;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (site.hashCode) +
    (name.hashCode) +
    (state.hashCode) +
    (signal == null ? 0 : signal!.hashCode) +
    (signalLabel == null ? 0 : signalLabel!.hashCode) +
    (reason == null ? 0 : reason!.hashCode) +
    (trippedAt == null ? 0 : trippedAt!.hashCode) +
    (metrics == null ? 0 : metrics!.hashCode) +
    (resumedAt == null ? 0 : resumedAt!.hashCode) +
    (resumedBy == null ? 0 : resumedBy!.hashCode) +
    (disabled.hashCode) +
    (active.hashCode) +
    (paused.hashCode) +
    (pausePending.hashCode) +
    (resumePending.hashCode) +
    (lastSampleAt == null ? 0 : lastSampleAt!.hashCode) +
    (lastCheck == null ? 0 : lastCheck!.hashCode);

  @override
  String toString() => 'AppGuardSite[site=$site, name=$name, state=$state, signal=$signal, signalLabel=$signalLabel, reason=$reason, trippedAt=$trippedAt, metrics=$metrics, resumedAt=$resumedAt, resumedBy=$resumedBy, disabled=$disabled, active=$active, paused=$paused, pausePending=$pausePending, resumePending=$resumePending, lastSampleAt=$lastSampleAt, lastCheck=$lastCheck]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'site'] = this.site;
      json[r'name'] = this.name;
      json[r'state'] = this.state;
    if (this.signal != null) {
      json[r'signal'] = this.signal;
    } else {
      json[r'signal'] = null;
    }
    if (this.signalLabel != null) {
      json[r'signal_label'] = this.signalLabel;
    } else {
      json[r'signal_label'] = null;
    }
    if (this.reason != null) {
      json[r'reason'] = this.reason;
    } else {
      json[r'reason'] = null;
    }
    if (this.trippedAt != null) {
      json[r'tripped_at'] = this.trippedAt;
    } else {
      json[r'tripped_at'] = null;
    }
    if (this.metrics != null) {
      json[r'metrics'] = this.metrics;
    } else {
      json[r'metrics'] = null;
    }
    if (this.resumedAt != null) {
      json[r'resumed_at'] = this.resumedAt;
    } else {
      json[r'resumed_at'] = null;
    }
    if (this.resumedBy != null) {
      json[r'resumed_by'] = this.resumedBy;
    } else {
      json[r'resumed_by'] = null;
    }
      json[r'disabled'] = this.disabled;
      json[r'active'] = this.active;
      json[r'paused'] = this.paused;
      json[r'pause_pending'] = this.pausePending;
      json[r'resume_pending'] = this.resumePending;
    if (this.lastSampleAt != null) {
      json[r'last_sample_at'] = this.lastSampleAt;
    } else {
      json[r'last_sample_at'] = null;
    }
    if (this.lastCheck != null) {
      json[r'last_check'] = this.lastCheck;
    } else {
      json[r'last_check'] = null;
    }
    return json;
  }

  /// Returns a new [AppGuardSite] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppGuardSite? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'site'), 'Required key "AppGuardSite[site]" is missing from JSON.');
        assert(json[r'site'] != null, 'Required key "AppGuardSite[site]" has a null value in JSON.');
        assert(json.containsKey(r'name'), 'Required key "AppGuardSite[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppGuardSite[name]" has a null value in JSON.');
        assert(json.containsKey(r'state'), 'Required key "AppGuardSite[state]" is missing from JSON.');
        assert(json[r'state'] != null, 'Required key "AppGuardSite[state]" has a null value in JSON.');
        assert(json.containsKey(r'disabled'), 'Required key "AppGuardSite[disabled]" is missing from JSON.');
        assert(json[r'disabled'] != null, 'Required key "AppGuardSite[disabled]" has a null value in JSON.');
        assert(json.containsKey(r'active'), 'Required key "AppGuardSite[active]" is missing from JSON.');
        assert(json[r'active'] != null, 'Required key "AppGuardSite[active]" has a null value in JSON.');
        assert(json.containsKey(r'paused'), 'Required key "AppGuardSite[paused]" is missing from JSON.');
        assert(json[r'paused'] != null, 'Required key "AppGuardSite[paused]" has a null value in JSON.');
        assert(json.containsKey(r'pause_pending'), 'Required key "AppGuardSite[pause_pending]" is missing from JSON.');
        assert(json[r'pause_pending'] != null, 'Required key "AppGuardSite[pause_pending]" has a null value in JSON.');
        assert(json.containsKey(r'resume_pending'), 'Required key "AppGuardSite[resume_pending]" is missing from JSON.');
        assert(json[r'resume_pending'] != null, 'Required key "AppGuardSite[resume_pending]" has a null value in JSON.');
        return true;
      }());

      return AppGuardSite(
        site: mapValueOfType<String>(json, r'site')!,
        name: mapValueOfType<String>(json, r'name')!,
        state: AppGuardSiteStateEnum.fromJson(json[r'state'])!,
        signal: AppGuardSiteSignalEnum.fromJson(json[r'signal']),
        signalLabel: mapValueOfType<String>(json, r'signal_label'),
        reason: mapValueOfType<String>(json, r'reason'),
        trippedAt: mapValueOfType<int>(json, r'tripped_at'),
        metrics: AppGuardMetrics.fromJson(json[r'metrics']),
        resumedAt: mapValueOfType<int>(json, r'resumed_at'),
        resumedBy: mapValueOfType<String>(json, r'resumed_by'),
        disabled: mapValueOfType<bool>(json, r'disabled')!,
        active: mapValueOfType<bool>(json, r'active')!,
        paused: mapValueOfType<int>(json, r'paused')!,
        pausePending: mapValueOfType<int>(json, r'pause_pending')!,
        resumePending: mapValueOfType<int>(json, r'resume_pending')!,
        lastSampleAt: mapValueOfType<int>(json, r'last_sample_at'),
        lastCheck: AppGuardCheck.fromJson(json[r'last_check']),
      );
    }
    return null;
  }

  static List<AppGuardSite> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardSite>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardSite.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppGuardSite> mapFromJson(dynamic json) {
    final map = <String, AppGuardSite>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppGuardSite.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppGuardSite-objects as value to a dart map
  static Map<String, List<AppGuardSite>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppGuardSite>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppGuardSite.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'site',
    'name',
    'state',
    'disabled',
    'active',
    'paused',
    'pause_pending',
    'resume_pending',
  };
}


enum AppGuardSiteStateEnum {
  ok._(r'ok'),
  tripped._(r'tripped'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppGuardSiteStateEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppGuardSiteStateEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppGuardSiteStateEnum? fromJson(dynamic value) => AppGuardSiteStateEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppGuardSiteStateEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppGuardSiteStateEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardSiteStateEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardSiteStateEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppGuardSiteStateEnum] to String,
/// and [decode] dynamic data back to [AppGuardSiteStateEnum].
class AppGuardSiteStateEnumTypeTransformer {
  factory AppGuardSiteStateEnumTypeTransformer() => _instance ??= const AppGuardSiteStateEnumTypeTransformer._();

  const AppGuardSiteStateEnumTypeTransformer._();

  String encode(AppGuardSiteStateEnum data) => data._value;

  /// Returns the instance of [AppGuardSiteStateEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppGuardSiteStateEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppGuardSiteStateEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'ok': return AppGuardSiteStateEnum.ok;
        case r'tripped': return AppGuardSiteStateEnum.tripped;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppGuardSiteStateEnumTypeTransformer? _instance;
}


/// 触发的信号（只在 tripped 时有）：billable 计费下载异常、ratio_drop 分享率异常下降
enum AppGuardSiteSignalEnum {
  billable._(r'billable'),
  ratioDrop._(r'ratio_drop'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppGuardSiteSignalEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppGuardSiteSignalEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppGuardSiteSignalEnum? fromJson(dynamic value) => AppGuardSiteSignalEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppGuardSiteSignalEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppGuardSiteSignalEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardSiteSignalEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardSiteSignalEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppGuardSiteSignalEnum] to String,
/// and [decode] dynamic data back to [AppGuardSiteSignalEnum].
class AppGuardSiteSignalEnumTypeTransformer {
  factory AppGuardSiteSignalEnumTypeTransformer() => _instance ??= const AppGuardSiteSignalEnumTypeTransformer._();

  const AppGuardSiteSignalEnumTypeTransformer._();

  String encode(AppGuardSiteSignalEnum data) => data._value;

  /// Returns the instance of [AppGuardSiteSignalEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppGuardSiteSignalEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppGuardSiteSignalEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'billable': return AppGuardSiteSignalEnum.billable;
        case r'ratio_drop': return AppGuardSiteSignalEnum.ratioDrop;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppGuardSiteSignalEnumTypeTransformer? _instance;
}


