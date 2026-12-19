//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppFreeWatchBatchItem {
  /// Returns a new [AppFreeWatchBatchItem] instance.
  AppFreeWatchBatchItem({
    required this.site,
    required this.torrentId,
    this.title,
    this.subtitle,
    this.size,
    this.hasHr,
    this.infoHash,
  });

  String site;

  /// 只能是字母、数字与 ._-，最多 128 个字符
  String torrentId;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? title;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? subtitle;

  /// 字节；不知道时不带，最近搜索过的按搜索结果补
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? size;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  bool? hasHr;

  /// 40 或 64 位十六进制；种子记录里推送过同一个哈希时跳过
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? infoHash;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppFreeWatchBatchItem &&
    other.site == site &&
    other.torrentId == torrentId &&
    other.title == title &&
    other.subtitle == subtitle &&
    other.size == size &&
    other.hasHr == hasHr &&
    other.infoHash == infoHash;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (site.hashCode) +
    (torrentId.hashCode) +
    (title == null ? 0 : title!.hashCode) +
    (subtitle == null ? 0 : subtitle!.hashCode) +
    (size == null ? 0 : size!.hashCode) +
    (hasHr == null ? 0 : hasHr!.hashCode) +
    (infoHash == null ? 0 : infoHash!.hashCode);

  @override
  String toString() => 'AppFreeWatchBatchItem[site=$site, torrentId=$torrentId, title=$title, subtitle=$subtitle, size=$size, hasHr=$hasHr, infoHash=$infoHash]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'site'] = this.site;
      json[r'torrent_id'] = this.torrentId;
    if (this.title != null) {
      json[r'title'] = this.title;
    } else {
      json[r'title'] = null;
    }
    if (this.subtitle != null) {
      json[r'subtitle'] = this.subtitle;
    } else {
      json[r'subtitle'] = null;
    }
    if (this.size != null) {
      json[r'size'] = this.size;
    } else {
      json[r'size'] = null;
    }
    if (this.hasHr != null) {
      json[r'has_hr'] = this.hasHr;
    } else {
      json[r'has_hr'] = null;
    }
    if (this.infoHash != null) {
      json[r'info_hash'] = this.infoHash;
    } else {
      json[r'info_hash'] = null;
    }
    return json;
  }

  /// Returns a new [AppFreeWatchBatchItem] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppFreeWatchBatchItem? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'site'), 'Required key "AppFreeWatchBatchItem[site]" is missing from JSON.');
        assert(json[r'site'] != null, 'Required key "AppFreeWatchBatchItem[site]" has a null value in JSON.');
        assert(json.containsKey(r'torrent_id'), 'Required key "AppFreeWatchBatchItem[torrent_id]" is missing from JSON.');
        assert(json[r'torrent_id'] != null, 'Required key "AppFreeWatchBatchItem[torrent_id]" has a null value in JSON.');
        return true;
      }());

      return AppFreeWatchBatchItem(
        site: mapValueOfType<String>(json, r'site')!,
        torrentId: mapValueOfType<String>(json, r'torrent_id')!,
        title: mapValueOfType<String>(json, r'title'),
        subtitle: mapValueOfType<String>(json, r'subtitle'),
        size: mapValueOfType<int>(json, r'size'),
        hasHr: mapValueOfType<bool>(json, r'has_hr'),
        infoHash: mapValueOfType<String>(json, r'info_hash'),
      );
    }
    return null;
  }

  static List<AppFreeWatchBatchItem> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchBatchItem>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchBatchItem.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppFreeWatchBatchItem> mapFromJson(dynamic json) {
    final map = <String, AppFreeWatchBatchItem>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppFreeWatchBatchItem.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppFreeWatchBatchItem-objects as value to a dart map
  static Map<String, List<AppFreeWatchBatchItem>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppFreeWatchBatchItem>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppFreeWatchBatchItem.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'site',
    'torrent_id',
  };
}

