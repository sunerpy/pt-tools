//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeTorrent {
  /// Returns a new [AppPurgeTorrent] instance.
  AppPurgeTorrent({
    required this.downloaderId,
    required this.downloader,
    required this.hash,
    required this.name,
    required this.present,
    required this.deletable,
    this.why,
    this.files = const [],
    this.other,
    this.otherBytes,
    this.keepData,
    this.dataGroup,
    this.usesLibraryPath,
  });

  int downloaderId;

  String downloader;

  String hash;

  String name;

  /// 还在下载器里
  bool present;

  /// 不受保护；受保护的要在 confirm_protected 里确认才删
  bool deletable;

  /// 受保护的原因；可能在用的种子（unknown）写为什么可能在用
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? why;

  /// 它用着的文件名（关联种子）
  List<String> files;

  /// 只用着一部分的种子（partial）另外还有几个文件
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? other;

  /// 那些文件多大
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? otherBytes;

  /// 不为空时删的时候只删种子、数据留着（写原因，例如数据还有不删的种子在用、种子里还有别的内容）
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? keepData;

  /// 本次查找中共用同一下载路径的任务组编号。组内任一任务保留数据时，整组保留数据
  ///
  /// Minimum value: 1
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? dataGroup;

  /// 任务直接使用本次要删的库文件所在路径。保留这份数据时不能执行彻底删除
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  bool? usesLibraryPath;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeTorrent &&
    other.downloaderId == downloaderId &&
    other.downloader == downloader &&
    other.hash == hash &&
    other.name == name &&
    other.present == present &&
    other.deletable == deletable &&
    other.why == why &&
    _deepEquality.equals(other.files, files) &&
    other.other == other &&
    other.otherBytes == otherBytes &&
    other.keepData == keepData &&
    other.dataGroup == dataGroup &&
    other.usesLibraryPath == usesLibraryPath;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (downloaderId.hashCode) +
    (downloader.hashCode) +
    (hash.hashCode) +
    (name.hashCode) +
    (present.hashCode) +
    (deletable.hashCode) +
    (why == null ? 0 : why!.hashCode) +
    (files.hashCode) +
    (other == null ? 0 : other!.hashCode) +
    (otherBytes == null ? 0 : otherBytes!.hashCode) +
    (keepData == null ? 0 : keepData!.hashCode) +
    (dataGroup == null ? 0 : dataGroup!.hashCode) +
    (usesLibraryPath == null ? 0 : usesLibraryPath!.hashCode);

  @override
  String toString() => 'AppPurgeTorrent[downloaderId=$downloaderId, downloader=$downloader, hash=$hash, name=$name, present=$present, deletable=$deletable, why=$why, files=$files, other=$other, otherBytes=$otherBytes, keepData=$keepData, dataGroup=$dataGroup, usesLibraryPath=$usesLibraryPath]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'downloader_id'] = this.downloaderId;
      json[r'downloader'] = this.downloader;
      json[r'hash'] = this.hash;
      json[r'name'] = this.name;
      json[r'present'] = this.present;
      json[r'deletable'] = this.deletable;
    if (this.why != null) {
      json[r'why'] = this.why;
    } else {
      json[r'why'] = null;
    }
      json[r'files'] = this.files;
    if (this.other != null) {
      json[r'other'] = this.other;
    } else {
      json[r'other'] = null;
    }
    if (this.otherBytes != null) {
      json[r'other_bytes'] = this.otherBytes;
    } else {
      json[r'other_bytes'] = null;
    }
    if (this.keepData != null) {
      json[r'keep_data'] = this.keepData;
    } else {
      json[r'keep_data'] = null;
    }
    if (this.dataGroup != null) {
      json[r'data_group'] = this.dataGroup;
    } else {
      json[r'data_group'] = null;
    }
    if (this.usesLibraryPath != null) {
      json[r'uses_library_path'] = this.usesLibraryPath;
    } else {
      json[r'uses_library_path'] = null;
    }
    return json;
  }

  /// Returns a new [AppPurgeTorrent] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeTorrent? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'downloader_id'), 'Required key "AppPurgeTorrent[downloader_id]" is missing from JSON.');
        assert(json[r'downloader_id'] != null, 'Required key "AppPurgeTorrent[downloader_id]" has a null value in JSON.');
        assert(json.containsKey(r'downloader'), 'Required key "AppPurgeTorrent[downloader]" is missing from JSON.');
        assert(json[r'downloader'] != null, 'Required key "AppPurgeTorrent[downloader]" has a null value in JSON.');
        assert(json.containsKey(r'hash'), 'Required key "AppPurgeTorrent[hash]" is missing from JSON.');
        assert(json[r'hash'] != null, 'Required key "AppPurgeTorrent[hash]" has a null value in JSON.');
        assert(json.containsKey(r'name'), 'Required key "AppPurgeTorrent[name]" is missing from JSON.');
        assert(json[r'name'] != null, 'Required key "AppPurgeTorrent[name]" has a null value in JSON.');
        assert(json.containsKey(r'present'), 'Required key "AppPurgeTorrent[present]" is missing from JSON.');
        assert(json[r'present'] != null, 'Required key "AppPurgeTorrent[present]" has a null value in JSON.');
        assert(json.containsKey(r'deletable'), 'Required key "AppPurgeTorrent[deletable]" is missing from JSON.');
        assert(json[r'deletable'] != null, 'Required key "AppPurgeTorrent[deletable]" has a null value in JSON.');
        assert(json.containsKey(r'files'), 'Required key "AppPurgeTorrent[files]" is missing from JSON.');
        assert(json[r'files'] != null, 'Required key "AppPurgeTorrent[files]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeTorrent(
        downloaderId: mapValueOfType<int>(json, r'downloader_id')!,
        downloader: mapValueOfType<String>(json, r'downloader')!,
        hash: mapValueOfType<String>(json, r'hash')!,
        name: mapValueOfType<String>(json, r'name')!,
        present: mapValueOfType<bool>(json, r'present')!,
        deletable: mapValueOfType<bool>(json, r'deletable')!,
        why: mapValueOfType<String>(json, r'why'),
        files: json[r'files'] is Iterable
            ? (json[r'files'] as Iterable).cast<String>().toList(growable: false)
            : const [],
        other: mapValueOfType<int>(json, r'other'),
        otherBytes: mapValueOfType<int>(json, r'other_bytes'),
        keepData: mapValueOfType<String>(json, r'keep_data'),
        dataGroup: mapValueOfType<int>(json, r'data_group'),
        usesLibraryPath: mapValueOfType<bool>(json, r'uses_library_path'),
      );
    }
    return null;
  }

  static List<AppPurgeTorrent> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeTorrent>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeTorrent.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeTorrent> mapFromJson(dynamic json) {
    final map = <String, AppPurgeTorrent>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeTorrent.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeTorrent-objects as value to a dart map
  static Map<String, List<AppPurgeTorrent>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeTorrent>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeTorrent.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'downloader_id',
    'downloader',
    'hash',
    'name',
    'present',
    'deletable',
    'files',
  };
}

