//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppFreeWatch {
  /// Returns a new [AppFreeWatch] instance.
  AppFreeWatch({
    required this.id,
    required this.site,
    required this.torrentId,
    required this.title,
    this.subtitle,
    required this.size,
    required this.hasHr,
    this.hrSeedTimeH,
    required this.downloaderId,
    required this.downloader,
    this.savePath,
    this.category,
    this.tags,
    this.mediaType,
    this.tmdbId,
    this.season,
    required this.status,
    required this.source_,
    this.endReason,
    this.lastDiscount,
    this.lastDiscountEndAt,
    this.firstFreeAt,
    this.message,
    required this.checkCount,
    required this.failures,
    this.nextCheckAt,
    this.lastCheckAt,
    required this.expiresAt,
    this.infoHash,
    required this.createdAt,
    required this.updatedAt,
  });

  int id;

  String site;

  String torrentId;

  String title;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? subtitle;

  /// 字节；0 是不知道
  int size;

  bool hasHr;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? hrSeedTimeH;

  int downloaderId;

  String downloader;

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

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? mediaType;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? tmdbId;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? season;

  AppFreeWatchStatusEnum status;

  /// 登记来源（search 是网页上的搜索订阅登记的）；以前没有来源的记录写 manual
  AppFreeWatchSource_Enum source_;

  /// 不再等的原因（在等的没有）；pushed 等到免费推送了、duplicate 推送时下载器里已有、elsewhere 已经从别处下载、expired 到期、failed 连续读不到、user 用户取消、blocked 拉黑了、replaced 被同一搜索订阅的新版本换掉了
  AppFreeWatchEndReasonEnum? endReason;

  /// 最近一次读到的优惠（NONE、FREE、2XFREE、PERCENT_50、PERCENT_30、PERCENT_70、2XUP、2X50）；没读过时没有
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? lastDiscount;

  /// Unix 秒；优惠的结束时间，没有时没有
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? lastDiscountEndAt;

  /// Unix 秒；第一次读到免费的时间
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? firstFreeAt;

  /// 最近一次检查的结果说明
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? message;

  int checkCount;

  /// 连续读不到的次数
  int failures;

  /// Unix 秒；不在等时没有
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? nextCheckAt;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  int? lastCheckAt;

  int expiresAt;

  /// 推送成功以后的种子哈希
  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? infoHash;

  int createdAt;

  int updatedAt;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppFreeWatch &&
    other.id == id &&
    other.site == site &&
    other.torrentId == torrentId &&
    other.title == title &&
    other.subtitle == subtitle &&
    other.size == size &&
    other.hasHr == hasHr &&
    other.hrSeedTimeH == hrSeedTimeH &&
    other.downloaderId == downloaderId &&
    other.downloader == downloader &&
    other.savePath == savePath &&
    other.category == category &&
    other.tags == tags &&
    other.mediaType == mediaType &&
    other.tmdbId == tmdbId &&
    other.season == season &&
    other.status == status &&
    other.source_ == source_ &&
    other.endReason == endReason &&
    other.lastDiscount == lastDiscount &&
    other.lastDiscountEndAt == lastDiscountEndAt &&
    other.firstFreeAt == firstFreeAt &&
    other.message == message &&
    other.checkCount == checkCount &&
    other.failures == failures &&
    other.nextCheckAt == nextCheckAt &&
    other.lastCheckAt == lastCheckAt &&
    other.expiresAt == expiresAt &&
    other.infoHash == infoHash &&
    other.createdAt == createdAt &&
    other.updatedAt == updatedAt;

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (id.hashCode) +
    (site.hashCode) +
    (torrentId.hashCode) +
    (title.hashCode) +
    (subtitle == null ? 0 : subtitle!.hashCode) +
    (size.hashCode) +
    (hasHr.hashCode) +
    (hrSeedTimeH == null ? 0 : hrSeedTimeH!.hashCode) +
    (downloaderId.hashCode) +
    (downloader.hashCode) +
    (savePath == null ? 0 : savePath!.hashCode) +
    (category == null ? 0 : category!.hashCode) +
    (tags == null ? 0 : tags!.hashCode) +
    (mediaType == null ? 0 : mediaType!.hashCode) +
    (tmdbId == null ? 0 : tmdbId!.hashCode) +
    (season == null ? 0 : season!.hashCode) +
    (status.hashCode) +
    (source_.hashCode) +
    (endReason == null ? 0 : endReason!.hashCode) +
    (lastDiscount == null ? 0 : lastDiscount!.hashCode) +
    (lastDiscountEndAt == null ? 0 : lastDiscountEndAt!.hashCode) +
    (firstFreeAt == null ? 0 : firstFreeAt!.hashCode) +
    (message == null ? 0 : message!.hashCode) +
    (checkCount.hashCode) +
    (failures.hashCode) +
    (nextCheckAt == null ? 0 : nextCheckAt!.hashCode) +
    (lastCheckAt == null ? 0 : lastCheckAt!.hashCode) +
    (expiresAt.hashCode) +
    (infoHash == null ? 0 : infoHash!.hashCode) +
    (createdAt.hashCode) +
    (updatedAt.hashCode);

  @override
  String toString() => 'AppFreeWatch[id=$id, site=$site, torrentId=$torrentId, title=$title, subtitle=$subtitle, size=$size, hasHr=$hasHr, hrSeedTimeH=$hrSeedTimeH, downloaderId=$downloaderId, downloader=$downloader, savePath=$savePath, category=$category, tags=$tags, mediaType=$mediaType, tmdbId=$tmdbId, season=$season, status=$status, source_=$source_, endReason=$endReason, lastDiscount=$lastDiscount, lastDiscountEndAt=$lastDiscountEndAt, firstFreeAt=$firstFreeAt, message=$message, checkCount=$checkCount, failures=$failures, nextCheckAt=$nextCheckAt, lastCheckAt=$lastCheckAt, expiresAt=$expiresAt, infoHash=$infoHash, createdAt=$createdAt, updatedAt=$updatedAt]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'id'] = this.id;
      json[r'site'] = this.site;
      json[r'torrent_id'] = this.torrentId;
      json[r'title'] = this.title;
    if (this.subtitle != null) {
      json[r'subtitle'] = this.subtitle;
    } else {
      json[r'subtitle'] = null;
    }
      json[r'size'] = this.size;
      json[r'has_hr'] = this.hasHr;
    if (this.hrSeedTimeH != null) {
      json[r'hr_seed_time_h'] = this.hrSeedTimeH;
    } else {
      json[r'hr_seed_time_h'] = null;
    }
      json[r'downloader_id'] = this.downloaderId;
      json[r'downloader'] = this.downloader;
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
    if (this.mediaType != null) {
      json[r'media_type'] = this.mediaType;
    } else {
      json[r'media_type'] = null;
    }
    if (this.tmdbId != null) {
      json[r'tmdb_id'] = this.tmdbId;
    } else {
      json[r'tmdb_id'] = null;
    }
    if (this.season != null) {
      json[r'season'] = this.season;
    } else {
      json[r'season'] = null;
    }
      json[r'status'] = this.status;
      json[r'source'] = this.source_;
    if (this.endReason != null) {
      json[r'end_reason'] = this.endReason;
    } else {
      json[r'end_reason'] = null;
    }
    if (this.lastDiscount != null) {
      json[r'last_discount'] = this.lastDiscount;
    } else {
      json[r'last_discount'] = null;
    }
    if (this.lastDiscountEndAt != null) {
      json[r'last_discount_end_at'] = this.lastDiscountEndAt;
    } else {
      json[r'last_discount_end_at'] = null;
    }
    if (this.firstFreeAt != null) {
      json[r'first_free_at'] = this.firstFreeAt;
    } else {
      json[r'first_free_at'] = null;
    }
    if (this.message != null) {
      json[r'message'] = this.message;
    } else {
      json[r'message'] = null;
    }
      json[r'check_count'] = this.checkCount;
      json[r'failures'] = this.failures;
    if (this.nextCheckAt != null) {
      json[r'next_check_at'] = this.nextCheckAt;
    } else {
      json[r'next_check_at'] = null;
    }
    if (this.lastCheckAt != null) {
      json[r'last_check_at'] = this.lastCheckAt;
    } else {
      json[r'last_check_at'] = null;
    }
      json[r'expires_at'] = this.expiresAt;
    if (this.infoHash != null) {
      json[r'info_hash'] = this.infoHash;
    } else {
      json[r'info_hash'] = null;
    }
      json[r'created_at'] = this.createdAt;
      json[r'updated_at'] = this.updatedAt;
    return json;
  }

  /// Returns a new [AppFreeWatch] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppFreeWatch? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'id'), 'Required key "AppFreeWatch[id]" is missing from JSON.');
        assert(json[r'id'] != null, 'Required key "AppFreeWatch[id]" has a null value in JSON.');
        assert(json.containsKey(r'site'), 'Required key "AppFreeWatch[site]" is missing from JSON.');
        assert(json[r'site'] != null, 'Required key "AppFreeWatch[site]" has a null value in JSON.');
        assert(json.containsKey(r'torrent_id'), 'Required key "AppFreeWatch[torrent_id]" is missing from JSON.');
        assert(json[r'torrent_id'] != null, 'Required key "AppFreeWatch[torrent_id]" has a null value in JSON.');
        assert(json.containsKey(r'title'), 'Required key "AppFreeWatch[title]" is missing from JSON.');
        assert(json[r'title'] != null, 'Required key "AppFreeWatch[title]" has a null value in JSON.');
        assert(json.containsKey(r'size'), 'Required key "AppFreeWatch[size]" is missing from JSON.');
        assert(json[r'size'] != null, 'Required key "AppFreeWatch[size]" has a null value in JSON.');
        assert(json.containsKey(r'has_hr'), 'Required key "AppFreeWatch[has_hr]" is missing from JSON.');
        assert(json[r'has_hr'] != null, 'Required key "AppFreeWatch[has_hr]" has a null value in JSON.');
        assert(json.containsKey(r'downloader_id'), 'Required key "AppFreeWatch[downloader_id]" is missing from JSON.');
        assert(json[r'downloader_id'] != null, 'Required key "AppFreeWatch[downloader_id]" has a null value in JSON.');
        assert(json.containsKey(r'downloader'), 'Required key "AppFreeWatch[downloader]" is missing from JSON.');
        assert(json[r'downloader'] != null, 'Required key "AppFreeWatch[downloader]" has a null value in JSON.');
        assert(json.containsKey(r'status'), 'Required key "AppFreeWatch[status]" is missing from JSON.');
        assert(json[r'status'] != null, 'Required key "AppFreeWatch[status]" has a null value in JSON.');
        assert(json.containsKey(r'source'), 'Required key "AppFreeWatch[source]" is missing from JSON.');
        assert(json[r'source'] != null, 'Required key "AppFreeWatch[source]" has a null value in JSON.');
        assert(json.containsKey(r'check_count'), 'Required key "AppFreeWatch[check_count]" is missing from JSON.');
        assert(json[r'check_count'] != null, 'Required key "AppFreeWatch[check_count]" has a null value in JSON.');
        assert(json.containsKey(r'failures'), 'Required key "AppFreeWatch[failures]" is missing from JSON.');
        assert(json[r'failures'] != null, 'Required key "AppFreeWatch[failures]" has a null value in JSON.');
        assert(json.containsKey(r'expires_at'), 'Required key "AppFreeWatch[expires_at]" is missing from JSON.');
        assert(json[r'expires_at'] != null, 'Required key "AppFreeWatch[expires_at]" has a null value in JSON.');
        assert(json.containsKey(r'created_at'), 'Required key "AppFreeWatch[created_at]" is missing from JSON.');
        assert(json[r'created_at'] != null, 'Required key "AppFreeWatch[created_at]" has a null value in JSON.');
        assert(json.containsKey(r'updated_at'), 'Required key "AppFreeWatch[updated_at]" is missing from JSON.');
        assert(json[r'updated_at'] != null, 'Required key "AppFreeWatch[updated_at]" has a null value in JSON.');
        return true;
      }());

      return AppFreeWatch(
        id: mapValueOfType<int>(json, r'id')!,
        site: mapValueOfType<String>(json, r'site')!,
        torrentId: mapValueOfType<String>(json, r'torrent_id')!,
        title: mapValueOfType<String>(json, r'title')!,
        subtitle: mapValueOfType<String>(json, r'subtitle'),
        size: mapValueOfType<int>(json, r'size')!,
        hasHr: mapValueOfType<bool>(json, r'has_hr')!,
        hrSeedTimeH: mapValueOfType<int>(json, r'hr_seed_time_h'),
        downloaderId: mapValueOfType<int>(json, r'downloader_id')!,
        downloader: mapValueOfType<String>(json, r'downloader')!,
        savePath: mapValueOfType<String>(json, r'save_path'),
        category: mapValueOfType<String>(json, r'category'),
        tags: mapValueOfType<String>(json, r'tags'),
        mediaType: mapValueOfType<String>(json, r'media_type'),
        tmdbId: mapValueOfType<int>(json, r'tmdb_id'),
        season: mapValueOfType<int>(json, r'season'),
        status: AppFreeWatchStatusEnum.fromJson(json[r'status'])!,
        source_: AppFreeWatchSource_Enum.fromJson(json[r'source'])!,
        endReason: AppFreeWatchEndReasonEnum.fromJson(json[r'end_reason']),
        lastDiscount: mapValueOfType<String>(json, r'last_discount'),
        lastDiscountEndAt: mapValueOfType<int>(json, r'last_discount_end_at'),
        firstFreeAt: mapValueOfType<int>(json, r'first_free_at'),
        message: mapValueOfType<String>(json, r'message'),
        checkCount: mapValueOfType<int>(json, r'check_count')!,
        failures: mapValueOfType<int>(json, r'failures')!,
        nextCheckAt: mapValueOfType<int>(json, r'next_check_at'),
        lastCheckAt: mapValueOfType<int>(json, r'last_check_at'),
        expiresAt: mapValueOfType<int>(json, r'expires_at')!,
        infoHash: mapValueOfType<String>(json, r'info_hash'),
        createdAt: mapValueOfType<int>(json, r'created_at')!,
        updatedAt: mapValueOfType<int>(json, r'updated_at')!,
      );
    }
    return null;
  }

  static List<AppFreeWatch> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatch>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatch.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppFreeWatch> mapFromJson(dynamic json) {
    final map = <String, AppFreeWatch>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppFreeWatch.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppFreeWatch-objects as value to a dart map
  static Map<String, List<AppFreeWatch>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppFreeWatch>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppFreeWatch.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'id',
    'site',
    'torrent_id',
    'title',
    'size',
    'has_hr',
    'downloader_id',
    'downloader',
    'status',
    'source',
    'check_count',
    'failures',
    'expires_at',
    'created_at',
    'updated_at',
  };
}


enum AppFreeWatchStatusEnum {
  watching._(r'watching'),
  pushed._(r'pushed'),
  expired._(r'expired'),
  canceled._(r'canceled'),
  failed._(r'failed'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppFreeWatchStatusEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppFreeWatchStatusEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppFreeWatchStatusEnum? fromJson(dynamic value) => AppFreeWatchStatusEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppFreeWatchStatusEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppFreeWatchStatusEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchStatusEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchStatusEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppFreeWatchStatusEnum] to String,
/// and [decode] dynamic data back to [AppFreeWatchStatusEnum].
class AppFreeWatchStatusEnumTypeTransformer {
  factory AppFreeWatchStatusEnumTypeTransformer() => _instance ??= const AppFreeWatchStatusEnumTypeTransformer._();

  const AppFreeWatchStatusEnumTypeTransformer._();

  String encode(AppFreeWatchStatusEnum data) => data._value;

  /// Returns the instance of [AppFreeWatchStatusEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppFreeWatchStatusEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppFreeWatchStatusEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'watching': return AppFreeWatchStatusEnum.watching;
        case r'pushed': return AppFreeWatchStatusEnum.pushed;
        case r'expired': return AppFreeWatchStatusEnum.expired;
        case r'canceled': return AppFreeWatchStatusEnum.canceled;
        case r'failed': return AppFreeWatchStatusEnum.failed;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppFreeWatchStatusEnumTypeTransformer? _instance;
}


/// 登记来源（search 是网页上的搜索订阅登记的）；以前没有来源的记录写 manual
enum AppFreeWatchSource_Enum {
  manual._(r'manual'),
  batch._(r'batch'),
  app._(r'app'),
  search._(r'search'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppFreeWatchSource_Enum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppFreeWatchSource_Enum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppFreeWatchSource_Enum? fromJson(dynamic value) => AppFreeWatchSource_EnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppFreeWatchSource_Enum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppFreeWatchSource_Enum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchSource_Enum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchSource_Enum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppFreeWatchSource_Enum] to String,
/// and [decode] dynamic data back to [AppFreeWatchSource_Enum].
class AppFreeWatchSource_EnumTypeTransformer {
  factory AppFreeWatchSource_EnumTypeTransformer() => _instance ??= const AppFreeWatchSource_EnumTypeTransformer._();

  const AppFreeWatchSource_EnumTypeTransformer._();

  String encode(AppFreeWatchSource_Enum data) => data._value;

  /// Returns the instance of [AppFreeWatchSource_Enum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppFreeWatchSource_Enum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppFreeWatchSource_Enum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'manual': return AppFreeWatchSource_Enum.manual;
        case r'batch': return AppFreeWatchSource_Enum.batch;
        case r'app': return AppFreeWatchSource_Enum.app;
        case r'search': return AppFreeWatchSource_Enum.search;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppFreeWatchSource_EnumTypeTransformer? _instance;
}


/// 不再等的原因（在等的没有）；pushed 等到免费推送了、duplicate 推送时下载器里已有、elsewhere 已经从别处下载、expired 到期、failed 连续读不到、user 用户取消、blocked 拉黑了、replaced 被同一搜索订阅的新版本换掉了
enum AppFreeWatchEndReasonEnum {
  pushed._(r'pushed'),
  duplicate._(r'duplicate'),
  elsewhere._(r'elsewhere'),
  expired._(r'expired'),
  failed._(r'failed'),
  user._(r'user'),
  blocked._(r'blocked'),
  replaced._(r'replaced'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppFreeWatchEndReasonEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppFreeWatchEndReasonEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppFreeWatchEndReasonEnum? fromJson(dynamic value) => AppFreeWatchEndReasonEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppFreeWatchEndReasonEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppFreeWatchEndReasonEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchEndReasonEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchEndReasonEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppFreeWatchEndReasonEnum] to String,
/// and [decode] dynamic data back to [AppFreeWatchEndReasonEnum].
class AppFreeWatchEndReasonEnumTypeTransformer {
  factory AppFreeWatchEndReasonEnumTypeTransformer() => _instance ??= const AppFreeWatchEndReasonEnumTypeTransformer._();

  const AppFreeWatchEndReasonEnumTypeTransformer._();

  String encode(AppFreeWatchEndReasonEnum data) => data._value;

  /// Returns the instance of [AppFreeWatchEndReasonEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppFreeWatchEndReasonEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppFreeWatchEndReasonEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'pushed': return AppFreeWatchEndReasonEnum.pushed;
        case r'duplicate': return AppFreeWatchEndReasonEnum.duplicate;
        case r'elsewhere': return AppFreeWatchEndReasonEnum.elsewhere;
        case r'expired': return AppFreeWatchEndReasonEnum.expired;
        case r'failed': return AppFreeWatchEndReasonEnum.failed;
        case r'user': return AppFreeWatchEndReasonEnum.user;
        case r'blocked': return AppFreeWatchEndReasonEnum.blocked;
        case r'replaced': return AppFreeWatchEndReasonEnum.replaced;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppFreeWatchEndReasonEnumTypeTransformer? _instance;
}


