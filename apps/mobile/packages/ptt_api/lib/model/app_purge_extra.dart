//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeExtra {
  /// Returns a new [AppPurgeExtra] instance.
  AppPurgeExtra({
    required this.name,
    required this.root,
    required this.size,
    this.usedBy = const [],
  });

  String name;

  /// 所在根目录的名字
  String root;

  int size;

  /// 用着它的种子（关联种子、只用着一部分的种子、可能在用的种子）；其中有不删的（只用着一部分的、可能在用的、受保护又没确认的关联种子）时这个链接也不删
  List<AppPurgeKey> usedBy;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeExtra &&
    other.name == name &&
    other.root == root &&
    other.size == size &&
    _deepEquality.equals(other.usedBy, usedBy);

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (name.hashCode) +
    (root.hashCode) +
    (size.hashCode) +
    (usedBy.hashCode);

  @override
  String toString() => 'AppPurgeExtra[name=$name, root=$root, size=$size, usedBy=$usedBy]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'name'] = this.name;
      json[r'root'] = this.root;
      json[r'size'] = this.size;
      json[r'used_by'] = this.usedBy;
    return json;
  }

  /// Returns a new [AppPurgeExtra] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeExtra? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'name'), 'Required key "AppPurgeExtra[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppPurgeExtra[name]" has a null value in JSON.');
        assert(json.containsKey(r'root'), 'Required key "AppPurgeExtra[root]" is missing from JSON.');
        assert(json[r'root'] != null, 'Required key "AppPurgeExtra[root]" has a null value in JSON.');
        assert(json.containsKey(r'size'), 'Required key "AppPurgeExtra[size]" is missing from JSON.');
        assert(json[r'size'] != null, 'Required key "AppPurgeExtra[size]" has a null value in JSON.');
        assert(json.containsKey(r'used_by'), 'Required key "AppPurgeExtra[used_by]" is missing from JSON.');
        assert(json[r'used_by'] != null, 'Required key "AppPurgeExtra[used_by]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeExtra(
        name: mapValueOfType<String>(json, r'name')!,
        root: mapValueOfType<String>(json, r'root')!,
        size: mapValueOfType<int>(json, r'size')!,
        usedBy: AppPurgeKey.listFromJson(json[r'used_by']),
      );
    }
    return null;
  }

  static List<AppPurgeExtra> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeExtra>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeExtra.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeExtra> mapFromJson(dynamic json) {
    final map = <String, AppPurgeExtra>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeExtra.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeExtra-objects as value to a dart map
  static Map<String, List<AppPurgeExtra>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeExtra>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeExtra.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'name',
    'root',
    'size',
    'used_by',
  };
}

