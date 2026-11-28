//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeFile {
  /// Returns a new [AppPurgeFile] instance.
  AppPurgeFile({
    required this.id,
    required this.name,
    this.library_,
    required this.mode,
    required this.size,
    required this.season,
    required this.episode,
    required this.deletable,
    this.note,
  });

  int id;

  String name;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? library_;

  String mode;

  int size;

  int season;

  int episode;

  /// 为假时这次不删（例如移动整理的文件是唯一的一份），note 写原因
  bool deletable;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? note;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeFile &&
    other.id == id &&
    other.name == name &&
    other.library_ == library_ &&
    other.mode == mode &&
    other.size == size &&
    other.season == season &&
    other.episode == episode &&
    other.deletable == deletable &&
    other.note == note;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (id.hashCode) +
    (name.hashCode) +
    (library_ == null ? 0 : library_!.hashCode) +
    (mode.hashCode) +
    (size.hashCode) +
    (season.hashCode) +
    (episode.hashCode) +
    (deletable.hashCode) +
    (note == null ? 0 : note!.hashCode);

  @override
  String toString() => 'AppPurgeFile[id=$id, name=$name, library_=$library_, mode=$mode, size=$size, season=$season, episode=$episode, deletable=$deletable, note=$note]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'id'] = this.id;
      json[r'name'] = this.name;
    if (this.library_ != null) {
      json[r'library'] = this.library_;
    } else {
      json[r'library'] = null;
    }
      json[r'mode'] = this.mode;
      json[r'size'] = this.size;
      json[r'season'] = this.season;
      json[r'episode'] = this.episode;
      json[r'deletable'] = this.deletable;
    if (this.note != null) {
      json[r'note'] = this.note;
    } else {
      json[r'note'] = null;
    }
    return json;
  }

  /// Returns a new [AppPurgeFile] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeFile? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'id'), 'Required key "AppPurgeFile[id]" is missing from JSON.');
        assert(json[r'id'] != null, 'Required key "AppPurgeFile[id]" has a null value in JSON.');
        assert(json.containsKey(r'name'), 'Required key "AppPurgeFile[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppPurgeFile[name]" has a null value in JSON.');
        assert(json.containsKey(r'mode'), 'Required key "AppPurgeFile[mode]" is missing from JSON.');
        assert(json[r'mode'] != null, 'Required key "AppPurgeFile[mode]" has a null value in JSON.');
        assert(json.containsKey(r'size'), 'Required key "AppPurgeFile[size]" is missing from JSON.');
        assert(json[r'size'] != null, 'Required key "AppPurgeFile[size]" has a null value in JSON.');
        assert(json.containsKey(r'season'), 'Required key "AppPurgeFile[season]" is missing from JSON.');
        assert(json[r'season'] != null, 'Required key "AppPurgeFile[season]" has a null value in JSON.');
        assert(json.containsKey(r'episode'), 'Required key "AppPurgeFile[episode]" is missing from JSON.');
        assert(json[r'episode'] != null, 'Required key "AppPurgeFile[episode]" has a null value in JSON.');
        assert(json.containsKey(r'deletable'), 'Required key "AppPurgeFile[deletable]" is missing from JSON.');
        assert(json[r'deletable'] != null, 'Required key "AppPurgeFile[deletable]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeFile(
        id: mapValueOfType<int>(json, r'id')!,
        name: mapValueOfType<String>(json, r'name')!,
        library_: mapValueOfType<String>(json, r'library'),
        mode: mapValueOfType<String>(json, r'mode')!,
        size: mapValueOfType<int>(json, r'size')!,
        season: mapValueOfType<int>(json, r'season')!,
        episode: mapValueOfType<int>(json, r'episode')!,
        deletable: mapValueOfType<bool>(json, r'deletable')!,
        note: mapValueOfType<String>(json, r'note'),
      );
    }
    return null;
  }

  static List<AppPurgeFile> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeFile>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeFile.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeFile> mapFromJson(dynamic json) {
    final map = <String, AppPurgeFile>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeFile.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeFile-objects as value to a dart map
  static Map<String, List<AppPurgeFile>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeFile>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeFile.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'id',
    'name',
    'mode',
    'size',
    'season',
    'episode',
    'deletable',
  };
}

