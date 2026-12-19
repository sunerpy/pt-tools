//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppGuardResume {
  /// Returns a new [AppGuardResume] instance.
  AppGuardResume({
    this.resumeTorrents,
  });

  /// 同时开始保护暂停的种子（不给时是 true）；false 时这些种子保持暂停，保护不再管它们
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  bool? resumeTorrents;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppGuardResume &&
    other.resumeTorrents == resumeTorrents;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (resumeTorrents == null ? 0 : resumeTorrents!.hashCode);

  @override
  String toString() => 'AppGuardResume[resumeTorrents=$resumeTorrents]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
    if (this.resumeTorrents != null) {
      json[r'resume_torrents'] = this.resumeTorrents;
    } else {
      json[r'resume_torrents'] = null;
    }
    return json;
  }

  /// Returns a new [AppGuardResume] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppGuardResume? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        return true;
      }());

      return AppGuardResume(
        resumeTorrents: mapValueOfType<bool>(json, r'resume_torrents'),
      );
    }
    return null;
  }

  static List<AppGuardResume> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppGuardResume>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppGuardResume.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppGuardResume> mapFromJson(dynamic json) {
    final map = <String, AppGuardResume>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppGuardResume.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppGuardResume-objects as value to a dart map
  static Map<String, List<AppGuardResume>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppGuardResume>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppGuardResume.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
  };
}

