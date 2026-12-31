//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;

class AppFreeWatchPage {
  /// Returns a new [AppFreeWatchPage] instance.
  AppFreeWatchPage({
    this.items = const [],
    required this.total,
    required this.page,
    required this.pageSize,
    this.counts = const {},
  });

  List<AppFreeWatch> items;

  int total;

  int page;

  int pageSize;

  /// 各状态的条数（不受筛选影响）
  Map<String, int> counts;

  @override
  bool operator ==(Object other) => identical(this, other) || other is AppFreeWatchPage &&
    _deepEquality.equals(other.items, items) &&
    other.total == total &&
    other.page == page &&
    other.pageSize == pageSize &&
    _deepEquality.equals(other.counts, counts);

  @override
  int get hashCode =>
    // ignore: unnecessary_parenthesis
    (items.hashCode) +
    (total.hashCode) +
    (page.hashCode) +
    (pageSize.hashCode) +
    (counts.hashCode);

  @override
  String toString() => 'AppFreeWatchPage[items=$items, total=$total, page=$page, pageSize=$pageSize, counts=$counts]';

  Map<String, dynamic> toJson() {
    final json = <String, dynamic>{};
      json[r'items'] = this.items;
      json[r'total'] = this.total;
      json[r'page'] = this.page;
      json[r'page_size'] = this.pageSize;
      json[r'counts'] = this.counts;
    return json;
  }

  /// Returns a new [AppFreeWatchPage] instance and imports its values from
  /// [value] if it's a [Map], null otherwise.
  // ignore: prefer_constructors_over_static_methods
  static AppFreeWatchPage? fromJson(dynamic value) {
    if (value is Map) {
      final json = value.cast<String, dynamic>();

      // Ensure that the map contains the required keys.
      // Note 1: the values aren't checked for validity beyond being non-null.
      // Note 2: this code is stripped in release mode!
      assert(() {
        assert(json.containsKey(r'items'), 'Required key "AppFreeWatchPage[items]" is missing from JSON.');
        assert(json[r'items'] != null, 'Required key "AppFreeWatchPage[items]" has a null value in JSON.');
        assert(json.containsKey(r'total'), 'Required key "AppFreeWatchPage[total]" is missing from JSON.');
        assert(json[r'total'] != null, 'Required key "AppFreeWatchPage[total]" has a null value in JSON.');
        assert(json.containsKey(r'page'), 'Required key "AppFreeWatchPage[page]" is missing from JSON.');
        assert(json[r'page'] != null, 'Required key "AppFreeWatchPage[page]" has a null value in JSON.');
        assert(json.containsKey(r'page_size'), 'Required key "AppFreeWatchPage[page_size]" is missing from JSON.');
        assert(json[r'page_size'] != null, 'Required key "AppFreeWatchPage[page_size]" has a null value in JSON.');
        assert(json.containsKey(r'counts'), 'Required key "AppFreeWatchPage[counts]" is missing from JSON.');
        assert(json[r'counts'] != null, 'Required key "AppFreeWatchPage[counts]" has a null value in JSON.');
        return true;
      }());

      return AppFreeWatchPage(
        items: AppFreeWatch.listFromJson(json[r'items']),
        total: mapValueOfType<int>(json, r'total')!,
        page: mapValueOfType<int>(json, r'page')!,
        pageSize: mapValueOfType<int>(json, r'page_size')!,
        counts: mapCastOfType<String, int>(json, r'counts')!,
      );
    }
    return null;
  }

  static List<AppFreeWatchPage> listFromJson(dynamic json, {bool growable = false,}) {
    final result = <AppFreeWatchPage>[];
    if (json is List && json.isNotEmpty) {
      for (final row in json) {
        final value = AppFreeWatchPage.fromJson(row);
        if (value != null) {
          result.add(value);
        }
      }
    }
    return result.toList(growable: growable);
  }

  static Map<String, AppFreeWatchPage> mapFromJson(dynamic json) {
    final map = <String, AppFreeWatchPage>{};
    if (json is Map && json.isNotEmpty) {
      json = json.cast<String, dynamic>(); // ignore: parameter_assignments
      for (final entry in json.entries) {
        final value = AppFreeWatchPage.fromJson(entry.value);
        if (value != null) {
          map[entry.key] = value;
        }
      }
    }
    return map;
  }

  // maps a json object with a list of AppFreeWatchPage-objects as value to a dart map
  static Map<String, List<AppFreeWatchPage>> mapListFromJson(dynamic json, {bool growable = false,}) {
    final map = <String, List<AppFreeWatchPage>>{};
    if (json is Map && json.isNotEmpty) {
      // ignore: parameter_assignments
      json = json.cast<String, dynamic>();
      for (final entry in json.entries) {
        map[entry.key] = AppFreeWatchPage.listFromJson(entry.value, growable: growable,);
      }
    }
    return map;
  }

  /// The list of required keys that must be present in a JSON.
  static const requiredKeys = <String>{
    'items',
    'total',
    'page',
    'page_size',
    'counts',
  };
}

