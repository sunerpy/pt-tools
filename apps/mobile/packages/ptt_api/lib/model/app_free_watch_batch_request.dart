//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppFreeWatchBatchRequest {
  /// Returns a new [AppFreeWatchBatchRequest] instance.
  AppFreeWatchBatchRequest({
    this.dryRun,
    this.downloaderId,
    this.savePath,
    this.category,
    this.tags,
    this.days,
    this.items = const [],
  });

  /// 为真时只算不写
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  bool? dryRun;

  /// 0 是默认下载器（同 /push）
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? downloaderId;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? savePath;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? category;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? tags;

  /// 等多久（天），1 到设置里的最长天数（默认 30，最多 365）；0 是设置里的默认等待天数（默认 7）
  ///
  /// Minimum value: 0
  /// Maximum value: 365
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? days;

  List<AppFreeWatchBatchItem> items;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppFreeWatchBatchRequest &&
    other.dryRun == dryRun &&
    other.downloaderId == downloaderId &&
    other.savePath == savePath &&
    other.category == category &&
    other.tags == tags &&
    other.days == days &&
    _deepEquality.equals(other.items, items);

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (dryRun == null ? 0 : dryRun!.hashCode) +
    (downloaderId == null ? 0 : downloaderId!.hashCode) +
    (savePath == null ? 0 : savePath!.hashCode) +
    (category == null ? 0 : category!.hashCode) +
    (tags == null ? 0 : tags!.hashCode) +
    (days == null ? 0 : days!.hashCode) +
    (items.hashCode);

  @override
  String toString() => 'AppFreeWatchBatchRequest[dryRun=$dryRun, downloaderId=$downloaderId, savePath=$savePath, category=$category, tags=$tags, days=$days, items=$items]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
    if (this.dryRun != null) {
      json[r'dry_run'] = this.dryRun;
    } else {
      json[r'dry_run'] = null;
    }
    if (this.downloaderId != null) {
      json[r'downloader_id'] = this.downloaderId;
    } else {
      json[r'downloader_id'] = null;
    }
    if (this.savePath != null) {
      json[r'save_path'] = this.savePath;
    } else {
      json[r'save_path'] = null;
    }
    if (this.category != null) {
      json[r'category'] = this.category;
    } else {
      json[r'category'] = null;
    }
    if (this.tags != null) {
      json[r'tags'] = this.tags;
    } else {
      json[r'tags'] = null;
    }
    if (this.days != null) {
      json[r'days'] = this.days;
    } else {
      json[r'days'] = null;
    }
      json[r'items'] = this.items;
    return json;
  }

  /// Returns a new [AppFreeWatchBatchRequest] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppFreeWatchBatchRequest? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'items'), 'Required key "AppFreeWatchBatchRequest[items]" is missing from JSON.');
        assert(json[r'items'] != null, 'Required key "AppFreeWatchBatchRequest[items]" has a null value in JSON.');
        return true;
      }());

      return AppFreeWatchBatchRequest(
        dryRun: mapValueOfType<bool>(json, r'dry_run'),
        downloaderId: mapValueOfType<int>(json, r'downloader_id'),
        savePath: mapValueOfType<String>(json, r'save_path'),
        category: mapValueOfType<String>(json, r'category'),
        tags: mapValueOfType<String>(json, r'tags'),
        days: mapValueOfType<int>(json, r'days'),
        items: AppFreeWatchBatchItem.listFromJson(json[r'items']),
      );
    }
    return null;
  }

  static List<AppFreeWatchBatchRequest> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchBatchRequest>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchBatchRequest.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppFreeWatchBatchRequest> mapFromJson(dynamic json) {
    final map = <String, AppFreeWatchBatchRequest>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppFreeWatchBatchRequest.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppFreeWatchBatchRequest-objects as value to a dart map
  static Map<String, List<AppFreeWatchBatchRequest>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppFreeWatchBatchRequest>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppFreeWatchBatchRequest.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'items',
  };
}

