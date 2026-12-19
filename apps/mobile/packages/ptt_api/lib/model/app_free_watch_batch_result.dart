//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppFreeWatchBatchResult {
  /// Returns a new [AppFreeWatchBatchResult] instance.
  AppFreeWatchBatchResult({
    required this.dryRun,
    required this.total,
    required this.created,
    this.skipped = const {},
    required this.totalSize,
    required this.unknownSize,
    required this.watching,
    required this.limit,
    required this.downloaderId,
    required this.downloader,
    this.items = const [],
  });

  bool dryRun;

  int total;

  /// 登记了几条（dry_run 时是会登记几条）
  int created;

  /// 按原因数的跳过条数
  Map<String, int> skipped;

  /// 登记（或会登记）的合计体积
  int totalSize;

  /// 其中体积不明的个数
  int unknownSize;

  /// 登记以后在等的条数（dry_run 时是登记以前）
  int watching;

  /// 最多同时在等几条
  int limit;

  int downloaderId;

  String downloader;

  List<AppFreeWatchBatchItemResult> items;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppFreeWatchBatchResult &&
    other.dryRun == dryRun &&
    other.total == total &&
    other.created == created &&
    _deepEquality.equals(other.skipped, skipped) &&
    other.totalSize == totalSize &&
    other.unknownSize == unknownSize &&
    other.watching == watching &&
    other.limit == limit &&
    other.downloaderId == downloaderId &&
    other.downloader == downloader &&
    _deepEquality.equals(other.items, items);

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (dryRun.hashCode) +
    (total.hashCode) +
    (created.hashCode) +
    (skipped.hashCode) +
    (totalSize.hashCode) +
    (unknownSize.hashCode) +
    (watching.hashCode) +
    (limit.hashCode) +
    (downloaderId.hashCode) +
    (downloader.hashCode) +
    (items.hashCode);

  @override
  String toString() => 'AppFreeWatchBatchResult[dryRun=$dryRun, total=$total, created=$created, skipped=$skipped, totalSize=$totalSize, unknownSize=$unknownSize, watching=$watching, limit=$limit, downloaderId=$downloaderId, downloader=$downloader, items=$items]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'dry_run'] = this.dryRun;
      json[r'total'] = this.total;
      json[r'created'] = this.created;
      json[r'skipped'] = this.skipped;
      json[r'total_size'] = this.totalSize;
      json[r'unknown_size'] = this.unknownSize;
      json[r'watching'] = this.watching;
      json[r'limit'] = this.limit;
      json[r'downloader_id'] = this.downloaderId;
      json[r'downloader'] = this.downloader;
      json[r'items'] = this.items;
    return json;
  }

  /// Returns a new [AppFreeWatchBatchResult] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppFreeWatchBatchResult? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'dry_run'), 'Required key "AppFreeWatchBatchResult[dry_run]" is missing from JSON.');
        assert(json[r'dry_run'] != null, 'Required key "AppFreeWatchBatchResult[dry_run]" has a null value in JSON.');
        assert(json.containsKey(r'total'), 'Required key "AppFreeWatchBatchResult[total]" is missing from JSON.');
        assert(json[r'total'] != null, 'Required key "AppFreeWatchBatchResult[total]" has a null value in JSON.');
        assert(json.containsKey(r'created'), 'Required key "AppFreeWatchBatchResult[created]" is missing from JSON.');
        assert(json[r'created'] != null, 'Required key "AppFreeWatchBatchResult[created]" has a null value in JSON.');
        assert(json.containsKey(r'skipped'), 'Required key "AppFreeWatchBatchResult[skipped]" is missing from JSON.');
        assert(json[r'skipped'] != null, 'Required key "AppFreeWatchBatchResult[skipped]" has a null value in JSON.');
        assert(json.containsKey(r'total_size'), 'Required key "AppFreeWatchBatchResult[total_size]" is missing from JSON.');
        assert(json[r'total_size'] != null, 'Required key "AppFreeWatchBatchResult[total_size]" has a null value in JSON.');
        assert(json.containsKey(r'unknown_size'), 'Required key "AppFreeWatchBatchResult[unknown_size]" is missing from JSON.');
        assert(json[r'unknown_size'] != null, 'Required key "AppFreeWatchBatchResult[unknown_size]" has a null value in JSON.');
        assert(json.containsKey(r'watching'), 'Required key "AppFreeWatchBatchResult[watching]" is missing from JSON.');
        assert(json[r'watching'] != null, 'Required key "AppFreeWatchBatchResult[watching]" has a null value in JSON.');
        assert(json.containsKey(r'limit'), 'Required key "AppFreeWatchBatchResult[limit]" is missing from JSON.');
        assert(json[r'limit'] != null, 'Required key "AppFreeWatchBatchResult[limit]" has a null value in JSON.');
        assert(json.containsKey(r'downloader_id'), 'Required key "AppFreeWatchBatchResult[downloader_id]" is missing from JSON.');
        assert(json[r'downloader_id'] != null, 'Required key "AppFreeWatchBatchResult[downloader_id]" has a null value in JSON.');
        assert(json.containsKey(r'downloader'), 'Required key "AppFreeWatchBatchResult[downloader]" is missing from JSON.');
        assert(json[r'downloader'] != null, 'Required key "AppFreeWatchBatchResult[downloader]" has a null value in JSON.');
        assert(json.containsKey(r'items'), 'Required key "AppFreeWatchBatchResult[items]" is missing from JSON.');
        assert(json[r'items'] != null, 'Required key "AppFreeWatchBatchResult[items]" has a null value in JSON.');
        return true;
      }());

      return AppFreeWatchBatchResult(
        dryRun: mapValueOfType<bool>(json, r'dry_run')!,
        total: mapValueOfType<int>(json, r'total')!,
        created: mapValueOfType<int>(json, r'created')!,
        skipped: mapCastOfType<String, int>(json, r'skipped')!,
        totalSize: mapValueOfType<int>(json, r'total_size')!,
        unknownSize: mapValueOfType<int>(json, r'unknown_size')!,
        watching: mapValueOfType<int>(json, r'watching')!,
        limit: mapValueOfType<int>(json, r'limit')!,
        downloaderId: mapValueOfType<int>(json, r'downloader_id')!,
        downloader: mapValueOfType<String>(json, r'downloader')!,
        items: AppFreeWatchBatchItemResult.listFromJson(json[r'items']),
      );
    }
    return null;
  }

  static List<AppFreeWatchBatchResult> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchBatchResult>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchBatchResult.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppFreeWatchBatchResult> mapFromJson(dynamic json) {
    final map = <String, AppFreeWatchBatchResult>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppFreeWatchBatchResult.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppFreeWatchBatchResult-objects as value to a dart map
  static Map<String, List<AppFreeWatchBatchResult>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppFreeWatchBatchResult>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppFreeWatchBatchResult.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'dry_run',
    'total',
    'created',
    'skipped',
    'total_size',
    'unknown_size',
    'watching',
    'limit',
    'downloader_id',
    'downloader',
    'items',
  };
}

