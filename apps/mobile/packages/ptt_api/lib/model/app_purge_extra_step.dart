//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeExtraStep {
  /// Returns a new [AppPurgeExtraStep] instance.
  AppPurgeExtraStep({
    required this.name,
    required this.root,
    required this.ok,
    required this.message,
  });

  String name;

  String root;

  bool ok;

  String message;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeExtraStep &&
    other.name == name &&
    other.root == root &&
    other.ok == ok &&
    other.message == message;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (name.hashCode) +
    (root.hashCode) +
    (ok.hashCode) +
    (message.hashCode);

  @override
  String toString() => 'AppPurgeExtraStep[name=$name, root=$root, ok=$ok, message=$message]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'name'] = this.name;
      json[r'root'] = this.root;
      json[r'ok'] = this.ok;
      json[r'message'] = this.message;
    return json;
  }

  /// Returns a new [AppPurgeExtraStep] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeExtraStep? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'name'), 'Required key "AppPurgeExtraStep[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppPurgeExtraStep[name]" has a null value in JSON.');
        assert(json.containsKey(r'root'), 'Required key "AppPurgeExtraStep[root]" is missing from JSON.');
        assert(json[r'root'] != null, 'Required key "AppPurgeExtraStep[root]" has a null value in JSON.');
        assert(json.containsKey(r'ok'), 'Required key "AppPurgeExtraStep[ok]" is missing from JSON.');
        assert(json[r'ok'] != null, 'Required key "AppPurgeExtraStep[ok]" has a null value in JSON.');
        assert(json.containsKey(r'message'), 'Required key "AppPurgeExtraStep[message]" is missing from JSON.');
        assert(json[r'message'] != null, 'Required key "AppPurgeExtraStep[message]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeExtraStep(
        name: mapValueOfType<String>(json, r'name')!,
        root: mapValueOfType<String>(json, r'root')!,
        ok: mapValueOfType<bool>(json, r'ok')!,
        message: mapValueOfType<String>(json, r'message')!,
      );
    }
    return null;
  }

  static List<AppPurgeExtraStep> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeExtraStep>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeExtraStep.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeExtraStep> mapFromJson(dynamic json) {
    final map = <String, AppPurgeExtraStep>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeExtraStep.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeExtraStep-objects as value to a dart map
  static Map<String, List<AppPurgeExtraStep>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeExtraStep>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeExtraStep.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'name',
    'root',
    'ok',
    'message',
  };
}

