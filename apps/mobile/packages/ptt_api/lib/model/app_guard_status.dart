//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppGuardStatus {
  /// Returns a new [AppGuardStatus] instance.
  AppGuardStatus({
    required this.enabled,
    required this.tripped,
    this.sites = const [],
  });

  /// 分享率保护的总开关（关着时不再检测，已触发的站点照样要手动恢复）
  bool enabled;

  /// 已触发的站点数
  int tripped;

  /// 启用的站点与已触发的站点，已触发的在前
  List<AppGuardSite> sites;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppGuardStatus &&
    other.enabled == enabled &&
    other.tripped == tripped &&
    _deepEquality.equals(other.sites, sites);

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (enabled.hashCode) +
    (tripped.hashCode) +
    (sites.hashCode);

  @override
  String toString() => 'AppGuardStatus[enabled=$enabled, tripped=$tripped, sites=$sites]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'enabled'] = this.enabled;
      json[r'tripped'] = this.tripped;
      json[r'sites'] = this.sites;
    return json;
  }

  /// Returns a new [AppGuardStatus] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppGuardStatus? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'enabled'), 'Required key "AppGuardStatus[enabled]" is missing from JSON.');
        assert(json[r'enabled'] != null, 'Required key "AppGuardStatus[enabled]" has a null value in JSON.');
        assert(json.containsKey(r'tripped'), 'Required key "AppGuardStatus[tripped]" is missing from JSON.');
        assert(json[r'tripped'] != null, 'Required key "AppGuardStatus[tripped]" has a null value in JSON.');
        assert(json.containsKey(r'sites'), 'Required key "AppGuardStatus[sites]" is missing from JSON.');
        assert(json[r'sites'] != null, 'Required key "AppGuardStatus[sites]" has a null value in JSON.');
        return true;
      }());

      return AppGuardStatus(
        enabled: mapValueOfType<bool>(json, r'enabled')!,
        tripped: mapValueOfType<int>(json, r'tripped')!,
        sites: AppGuardSite.listFromJson(json[r'sites']),
      );
    }
    return null;
  }

  static List<AppGuardStatus> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardStatus>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardStatus.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppGuardStatus> mapFromJson(dynamic json) {
    final map = <String, AppGuardStatus>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppGuardStatus.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppGuardStatus-objects as value to a dart map
  static Map<String, List<AppGuardStatus>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppGuardStatus>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppGuardStatus.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'enabled',
    'tripped',
    'sites',
  };
}

