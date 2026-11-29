//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeKept {
  /// Returns a new [AppPurgeKept] instance.
  AppPurgeKept({
    required this.name,
    required this.root,
    required this.label,
  });

  String name;

  /// 所在根目录的名字
  String root;

  /// 那条整理记录（片名与季集）
  String label;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeKept &&
    other.name == name &&
    other.root == root &&
    other.label == label;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (name.hashCode) +
    (root.hashCode) +
    (label.hashCode);

  @override
  String toString() => 'AppPurgeKept[name=$name, root=$root, label=$label]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'name'] = this.name;
      json[r'root'] = this.root;
      json[r'label'] = this.label;
    return json;
  }

  /// Returns a new [AppPurgeKept] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeKept? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'name'), 'Required key "AppPurgeKept[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppPurgeKept[name]" has a null value in JSON.');
        assert(json.containsKey(r'root'), 'Required key "AppPurgeKept[root]" is missing from JSON.');
        assert(json[r'root'] != null, 'Required key "AppPurgeKept[root]" has a null value in JSON.');
        assert(json.containsKey(r'label'), 'Required key "AppPurgeKept[label]" is missing from JSON.');
        assert(json[r'label'] != null, 'Required key "AppPurgeKept[label]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeKept(
        name: mapValueOfType<String>(json, r'name')!,
        root: mapValueOfType<String>(json, r'root')!,
        label: mapValueOfType<String>(json, r'label')!,
      );
    }
    return null;
  }

  static List<AppPurgeKept> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeKept>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeKept.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeKept> mapFromJson(dynamic json) {
    final map = <String, AppPurgeKept>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeKept.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeKept-objects as value to a dart map
  static Map<String, List<AppPurgeKept>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeKept>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeKept.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'name',
    'root',
    'label',
  };
}

