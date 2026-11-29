//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeScanRequest {
  /// Returns a new [AppPurgeScanRequest] instance.
  AppPurgeScanRequest({
    required this.downloaderId,
    required this.taskId,
  });

  /// Minimum value: 1
  int downloaderId;

  String taskId;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeScanRequest &&
    other.downloaderId == downloaderId &&
    other.taskId == taskId;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (downloaderId.hashCode) +
    (taskId.hashCode);

  @override
  String toString() => 'AppPurgeScanRequest[downloaderId=$downloaderId, taskId=$taskId]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'downloader_id'] = this.downloaderId;
      json[r'task_id'] = this.taskId;
    return json;
  }

  /// Returns a new [AppPurgeScanRequest] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeScanRequest? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'downloader_id'), 'Required key "AppPurgeScanRequest[downloader_id]" is missing from JSON.');
        assert(json[r'downloader_id'] != null, 'Required key "AppPurgeScanRequest[downloader_id]" has a null value in JSON.');
        assert(json.containsKey(r'task_id'), 'Required key "AppPurgeScanRequest[task_id]" is missing from JSON.');
        assert(json[r'task_id'] != null, 'Required key "AppPurgeScanRequest[task_id]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeScanRequest(
        downloaderId: mapValueOfType<int>(json, r'downloader_id')!,
        taskId: mapValueOfType<String>(json, r'task_id')!,
      );
    }
    return null;
  }

  static List<AppPurgeScanRequest> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeScanRequest>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeScanRequest.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeScanRequest> mapFromJson(dynamic json) {
    final map = <String, AppPurgeScanRequest>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeScanRequest.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeScanRequest-objects as value to a dart map
  static Map<String, List<AppPurgeScanRequest>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeScanRequest>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeScanRequest.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'downloader_id',
    'task_id',
  };
}

