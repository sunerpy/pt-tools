//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeSubscription {
  /// Returns a new [AppPurgeSubscription] instance.
  AppPurgeSubscription({
    required this.id,
    required this.title,
    required this.status,
  });

  int id;

  String title;

  String status;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeSubscription &&
    other.id == id &&
    other.title == title &&
    other.status == status;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (id.hashCode) +
    (title.hashCode) +
    (status.hashCode);

  @override
  String toString() => 'AppPurgeSubscription[id=$id, title=$title, status=$status]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'id'] = this.id;
      json[r'title'] = this.title;
      json[r'status'] = this.status;
    return json;
  }

  /// Returns a new [AppPurgeSubscription] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeSubscription? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'id'), 'Required key "AppPurgeSubscription[id]" is missing from JSON.');
        assert(json[r'id'] != null, 'Required key "AppPurgeSubscription[id]" has a null value in JSON.');
        assert(json.containsKey(r'title'), 'Required key "AppPurgeSubscription[title]" is missing from JSON.');
        assert(json[r'title'] != null, 'Required key "AppPurgeSubscription[title]" has a null value in JSON.');
        assert(json.containsKey(r'status'), 'Required key "AppPurgeSubscription[status]" is missing from JSON.');
        assert(json[r'status'] != null, 'Required key "AppPurgeSubscription[status]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeSubscription(
        id: mapValueOfType<int>(json, r'id')!,
        title: mapValueOfType<String>(json, r'title')!,
        status: mapValueOfType<String>(json, r'status')!,
      );
    }
    return null;
  }

  static List<AppPurgeSubscription> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeSubscription>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeSubscription.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeSubscription> mapFromJson(dynamic json) {
    final map = <String, AppPurgeSubscription>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeSubscription.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeSubscription-objects as value to a dart map
  static Map<String, List<AppPurgeSubscription>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeSubscription>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeSubscription.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'id',
    'title',
    'status',
  };
}

