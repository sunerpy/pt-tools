//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppPurgeScan {
  /// Returns a new [AppPurgeScan] instance.
  AppPurgeScan({
    required this.id,
    required this.status,
    required this.scanned,
    this.error,
    required this.incomplete,
    required this.unsupported,
    required this.torrent,
    this.related = const [],
    this.unknown = const [],
    this.files = const [],
    this.extras = const [],
    this.kept = const [],
    required this.extraBytes,
    required this.unseen,
    required this.unseenFiles,
    this.subscriptions = const [],
    this.partial = const [],
    this.unreachable = const [],
    this.notes = const [],
  });

  String id;

  AppPurgeScanStatusEnum status;

  /// 已经看了多少个文件
  int scanned;

  ///
  /// Please note: This property should have been non-nullable! Since the specification file
  /// does not include a default value (using the "default:" property), however, the generated
  /// source code must fall back to having a nullable type.
  /// Consider adding a "default:" property in the specification file to hide this note.
  ///
  String? error;

  /// 没找完（文件太多或用时太长）
  bool incomplete;

  /// 这个系统上找不了其他链接
  bool unsupported;

  AppPurgeTorrent torrent;

  /// 用着同一份文件、还在下载器里的关联种子（找完以后才有）
  List<AppPurgeTorrent> related;

  /// 可能在用这些文件的种子（读不到文件列表，或路径换不成本地路径、文件名与大小对得上；why 写原因）：不删，它们涉及的链接也不删
  List<AppPurgeTorrent> unknown;

  List<AppPurgeFile> files;

  /// 其他位置的链接。固定保留且无法用 used_by 表达的链接列入 notes
  List<AppPurgeExtra> extras;

  /// 找到的链接里别的整理记录在库里的文件（例如辅种的原种子整理进库的那一集）：不删，删完还在，要删到它的条目详情里删
  List<AppPurgeKept> kept;

  int extraBytes;

  /// 看不到的位置还有几个链接
  int unseen;

  /// 有看不到的链接的文件数（删完也腾不出空间）
  int unseenFiles;

  List<AppPurgeSubscription> subscriptions;

  /// 用着这些文件、另外还有别的文件的种子（例如只有一集在里面的季包）：不删，它们用着的链接也不删
  List<AppPurgeTorrent> partial;

  /// 不为空时这次彻底删除做不了（有下载器读不到、目录有重复挂载），写原因
  List<String> unreachable;

  /// 判断方式的说明（例如有下载器的种子路径换不成本地路径，只按文件名与大小判断）
  List<String> notes;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppPurgeScan &&
    other.id == id &&
    other.status == status &&
    other.scanned == scanned &&
    other.error == error &&
    other.incomplete == incomplete &&
    other.unsupported == unsupported &&
    other.torrent == torrent &&
    _deepEquality.equals(other.related, related) &&
    _deepEquality.equals(other.unknown, unknown) &&
    _deepEquality.equals(other.files, files) &&
    _deepEquality.equals(other.extras, extras) &&
    _deepEquality.equals(other.kept, kept) &&
    other.extraBytes == extraBytes &&
    other.unseen == unseen &&
    other.unseenFiles == unseenFiles &&
    _deepEquality.equals(other.subscriptions, subscriptions) &&
    _deepEquality.equals(other.partial, partial) &&
    _deepEquality.equals(other.unreachable, unreachable) &&
    _deepEquality.equals(other.notes, notes);

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (id.hashCode) +
    (status.hashCode) +
    (scanned.hashCode) +
    (error == null ? 0 : error!.hashCode) +
    (incomplete.hashCode) +
    (unsupported.hashCode) +
    (torrent.hashCode) +
    (related.hashCode) +
    (unknown.hashCode) +
    (files.hashCode) +
    (extras.hashCode) +
    (kept.hashCode) +
    (extraBytes.hashCode) +
    (unseen.hashCode) +
    (unseenFiles.hashCode) +
    (subscriptions.hashCode) +
    (partial.hashCode) +
    (unreachable.hashCode) +
    (notes.hashCode);

  @override
  String toString() => 'AppPurgeScan[id=$id, status=$status, scanned=$scanned, error=$error, incomplete=$incomplete, unsupported=$unsupported, torrent=$torrent, related=$related, unknown=$unknown, files=$files, extras=$extras, kept=$kept, extraBytes=$extraBytes, unseen=$unseen, unseenFiles=$unseenFiles, subscriptions=$subscriptions, partial=$partial, unreachable=$unreachable, notes=$notes]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'id'] = this.id;
      json[r'status'] = this.status;
      json[r'scanned'] = this.scanned;
    if (this.error != null) {
      json[r'error'] = this.error;
    } else {
      json[r'error'] = null;
    }
      json[r'incomplete'] = this.incomplete;
      json[r'unsupported'] = this.unsupported;
      json[r'torrent'] = this.torrent;
      json[r'related'] = this.related;
      json[r'unknown'] = this.unknown;
      json[r'files'] = this.files;
      json[r'extras'] = this.extras;
      json[r'kept'] = this.kept;
      json[r'extra_bytes'] = this.extraBytes;
      json[r'unseen'] = this.unseen;
      json[r'unseen_files'] = this.unseenFiles;
      json[r'subscriptions'] = this.subscriptions;
      json[r'partial'] = this.partial;
      json[r'unreachable'] = this.unreachable;
      json[r'notes'] = this.notes;
    return json;
  }

  /// Returns a new [AppPurgeScan] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppPurgeScan? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'id'), 'Required key "AppPurgeScan[id]" is missing from JSON.');
        assert(json[r'id'] != null, 'Required key "AppPurgeScan[id]" has a null value in JSON.');
        assert(json.containsKey(r'status'), 'Required key "AppPurgeScan[status]" is missing from JSON.');
        assert(json[r'status'] != null, 'Required key "AppPurgeScan[status]" has a null value in JSON.');
        assert(json.containsKey(r'scanned'), 'Required key "AppPurgeScan[scanned]" is missing from JSON.');
        assert(json[r'scanned'] != null, 'Required key "AppPurgeScan[scanned]" has a null value in JSON.');
        assert(json.containsKey(r'incomplete'), 'Required key "AppPurgeScan[incomplete]" is missing from JSON.');
        assert(json[r'incomplete'] != null, 'Required key "AppPurgeScan[incomplete]" has a null value in JSON.');
        assert(json.containsKey(r'unsupported'), 'Required key "AppPurgeScan[unsupported]" is missing from JSON.');
        assert(json[r'unsupported'] != null, 'Required key "AppPurgeScan[unsupported]" has a null value in JSON.');
        assert(json.containsKey(r'torrent'), 'Required key "AppPurgeScan[torrent]" is missing from JSON.');
        assert(json[r'torrent'] != null, 'Required key "AppPurgeScan[torrent]" has a null value in JSON.');
        assert(json.containsKey(r'related'), 'Required key "AppPurgeScan[related]" is missing from JSON.');
        assert(json[r'related'] != null, 'Required key "AppPurgeScan[related]" has a null value in JSON.');
        assert(json.containsKey(r'unknown'), 'Required key "AppPurgeScan[unknown]" is missing from JSON.');
        assert(json[r'unknown'] != null, 'Required key "AppPurgeScan[unknown]" has a null value in JSON.');
        assert(json.containsKey(r'files'), 'Required key "AppPurgeScan[files]" is missing from JSON.');
        assert(json[r'files'] != null, 'Required key "AppPurgeScan[files]" has a null value in JSON.');
        assert(json.containsKey(r'extras'), 'Required key "AppPurgeScan[extras]" is missing from JSON.');
        assert(json[r'extras'] != null, 'Required key "AppPurgeScan[extras]" has a null value in JSON.');
        assert(json.containsKey(r'kept'), 'Required key "AppPurgeScan[kept]" is missing from JSON.');
        assert(json[r'kept'] != null, 'Required key "AppPurgeScan[kept]" has a null value in JSON.');
        assert(json.containsKey(r'extra_bytes'), 'Required key "AppPurgeScan[extra_bytes]" is missing from JSON.');
        assert(json[r'extra_bytes'] != null, 'Required key "AppPurgeScan[extra_bytes]" has a null value in JSON.');
        assert(json.containsKey(r'unseen'), 'Required key "AppPurgeScan[unseen]" is missing from JSON.');
        assert(json[r'unseen'] != null, 'Required key "AppPurgeScan[unseen]" has a null value in JSON.');
        assert(json.containsKey(r'unseen_files'), 'Required key "AppPurgeScan[unseen_files]" is missing from JSON.');
        assert(json[r'unseen_files'] != null, 'Required key "AppPurgeScan[unseen_files]" has a null value in JSON.');
        assert(json.containsKey(r'subscriptions'), 'Required key "AppPurgeScan[subscriptions]" is missing from JSON.');
        assert(json[r'subscriptions'] != null, 'Required key "AppPurgeScan[subscriptions]" has a null value in JSON.');
        assert(json.containsKey(r'partial'), 'Required key "AppPurgeScan[partial]" is missing from JSON.');
        assert(json[r'partial'] != null, 'Required key "AppPurgeScan[partial]" has a null value in JSON.');
        assert(json.containsKey(r'unreachable'), 'Required key "AppPurgeScan[unreachable]" is missing from JSON.');
        assert(json[r'unreachable'] != null, 'Required key "AppPurgeScan[unreachable]" has a null value in JSON.');
        assert(json.containsKey(r'notes'), 'Required key "AppPurgeScan[notes]" is missing from JSON.');
        assert(json[r'notes'] != null, 'Required key "AppPurgeScan[notes]" has a null value in JSON.');
        return true;
      }());

      return AppPurgeScan(
        id: mapValueOfType<String>(json, r'id')!,
        status: AppPurgeScanStatusEnum.fromJson(json[r'status'])!,
        scanned: mapValueOfType<int>(json, r'scanned')!,
        error: mapValueOfType<String>(json, r'error'),
        incomplete: mapValueOfType<bool>(json, r'incomplete')!,
        unsupported: mapValueOfType<bool>(json, r'unsupported')!,
        torrent: AppPurgeTorrent.fromJson(json[r'torrent'])!,
        related: AppPurgeTorrent.listFromJson(json[r'related']),
        unknown: AppPurgeTorrent.listFromJson(json[r'unknown']),
        files: AppPurgeFile.listFromJson(json[r'files']),
        extras: AppPurgeExtra.listFromJson(json[r'extras']),
        kept: AppPurgeKept.listFromJson(json[r'kept']),
        extraBytes: mapValueOfType<int>(json, r'extra_bytes')!,
        unseen: mapValueOfType<int>(json, r'unseen')!,
        unseenFiles: mapValueOfType<int>(json, r'unseen_files')!,
        subscriptions: AppPurgeSubscription.listFromJson(json[r'subscriptions']),
        partial: AppPurgeTorrent.listFromJson(json[r'partial']),
        unreachable: json[r'unreachable'] is Iterable
            ? (json[r'unreachable'] as Iterable).cast<String>().toList(growable: false)
            : const [],
        notes: json[r'notes'] is Iterable
            ? (json[r'notes'] as Iterable).cast<String>().toList(growable: false)
            : const [],
      );
    }
    return null;
  }

  static List<AppPurgeScan> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeScan>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeScan.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppPurgeScan> mapFromJson(dynamic json) {
    final map = <String, AppPurgeScan>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppPurgeScan.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppPurgeScan-objects as value to a dart map
  static Map<String, List<AppPurgeScan>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppPurgeScan>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppPurgeScan.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'id',
    'status',
    'scanned',
    'incomplete',
    'unsupported',
    'torrent',
    'related',
    'unknown',
    'files',
    'extras',
    'kept',
    'extra_bytes',
    'unseen',
    'unseen_files',
    'subscriptions',
    'partial',
    'unreachable',
    'notes',
  };
}


enum AppPurgeScanStatusEnum {
  queued._(r'queued'),
  running._(r'running'),
  done._(r'done'),
  failed._(r'failed'),
  ;

  /// Instantiate a new enum with the provided value.
  const AppPurgeScanStatusEnum._(this._value);

  /// The underlying value of this enum member.
  final String _value;

  @override
  String toString() => _value;

  /// Encodes this enum as a value suitable for JSON.
  String toJson() => _value;

  /// Returns the instance of [AppPurgeScanStatusEnum] that was successfully decoded
  /// from the passed [value] on success, null otherwise.
  static AppPurgeScanStatusEnum? fromJson(dynamic value) => AppPurgeScanStatusEnumTypeTransformer().decode(value);

  /// Returns a [List] containing instances of [AppPurgeScanStatusEnum]
  /// that were successfully decoded from the passed [JSON][json].
  static List<AppPurgeScanStatusEnum> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppPurgeScanStatusEnum>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppPurgeScanStatusEnum.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }
}

/// Transformation class that can [encode] an instance of [AppPurgeScanStatusEnum] to String,
/// and [decode] dynamic data back to [AppPurgeScanStatusEnum].
class AppPurgeScanStatusEnumTypeTransformer {
  factory AppPurgeScanStatusEnumTypeTransformer() => _instance ??= const AppPurgeScanStatusEnumTypeTransformer._();

  const AppPurgeScanStatusEnumTypeTransformer._();

  String encode(AppPurgeScanStatusEnum data) => data._value;

  /// Returns the instance of [AppPurgeScanStatusEnum] that was successfully decoded
  /// from the passed [data] value on success, null otherwise.
  ///
  /// If [allowNull] is true and the [dynamic value][data] cannot be decoded successfully,
  /// then null is returned. However, if [allowNull] is false and the [dynamic value][data]
  /// cannot be decoded successfully, then an [UnimplementedError] is thrown.
  ///
  /// The [allowNull] is very handy when an API changes and a new enum value is added or removed,
  /// and users are still using an old app with the old code.
  AppPurgeScanStatusEnum? decode(dynamic data, {bool allowNull = true}) {
    if (data is AppPurgeScanStatusEnum) {
      return data;
    }
    if (data != null) {
      switch (data) {
        case r'queued': return AppPurgeScanStatusEnum.queued;
        case r'running': return AppPurgeScanStatusEnum.running;
        case r'done': return AppPurgeScanStatusEnum.done;
        case r'failed': return AppPurgeScanStatusEnum.failed;
        default:
          if (!allowNull) {
            throw ArgumentError('Unknown enum value to decode: $data');
          }
      }
    }
    return null;
  }

  /// The singleton instance of this transformer.
  static AppPurgeScanStatusEnumTypeTransformer? _instance;
}


