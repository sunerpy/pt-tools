// 界面测试：整个 App 对着内存里的假主机（罐头 App API）跑，中文界面。
import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:pt_tools_app/src/app/app.dart';
import 'package:pt_tools_app/src/app/appearance.dart';
import 'package:pt_tools_app/src/app/pages/assistant_page.dart';
import 'package:pt_tools_app/src/app/pages/torrent_purge_page.dart';
import 'package:pt_tools_app/src/app/providers.dart';
import 'package:pt_tools_app/src/app/sorting.dart';
import 'package:pt_tools_app/src/app/storage.dart';
import 'package:pt_tools_app/src/app/theme.dart';
import 'package:pt_tools_app/src/app/voice.dart';
import 'package:pt_tools_app/src/app/widgets/common.dart';
import 'package:pt_tools_app/src/remote/bytes.dart';
import 'package:pt_tools_app/src/remote/host_record.dart';
import 'package:pt_tools_app/src/remote/noise.dart';
import 'package:pt_tools_app/src/remote/session.dart';

import '../remote/fake_host.dart';

const _hostId = 'ph5tr32bj27nk7zphjn2qf4z5v';

Map<String, Object?> _meta(List<String> scopes) => {
  'name': 'pt-tools',
  'version': 'v1.0.0-test',
  'remote_api_level': 1,
  'features': ['overview', 'assistant'],
  'principal': {'kind': 'remote_device', 'name': '测试手机', 'scopes': scopes},
};

const _at = '2026-10-11T08:00:00Z';

/// AI 助手：一个会话，最后一条是要确认的暂停（确认以后变 approved）。
Map<String, Object?> _assistantDetail(String status) => {
  'id': 7,
  'title': '暂停那个种子',
  'entry': 'app',
  'running': status == 'pending',
  'created_at': _at,
  'updated_at': _at,
  'run_id': status == 'pending' ? 'r1' : null,
  'last_seq': 100,
  'messages': [
    {
      'id': 1,
      'role': 'user',
      'content': '暂停 abc',
      'run_id': 'r1',
      'created_at': _at,
    },
    {
      'id': 2,
      'role': 'assistant',
      'content': '**好的**，暂停这个种子。',
      'run_id': 'r1',
      'created_at': _at,
      'tool_calls': [
        {
          'id': 'c1',
          'name': 'pause_torrent',
          'arguments': '{"task_id":"abc"}',
          'write': true,
        },
      ],
    },
  ],
  'confirmations': [
    {
      'id': 9,
      'run_id': 'r1',
      'tool_call_id': 'c1',
      'tool': 'pause_torrent',
      'summary': '暂停种子：下载器 1，任务 abc',
      'arguments': {'task_id': 'abc'},
      'status': status,
      'expires_at': _at,
      'created_at': _at,
    },
  ],
}..removeWhere((k, v) => v == null);

const _gib = 1024 * 1024 * 1024;

String _ymd(DateTime d) =>
    '${d.year}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

/// GET /brush/stats 的罐头：按日 30 段（今天 5 GiB），按周 12 段（8 月 17 日那一周起，上周 20 GiB、本周 30 GiB）；
/// 任务 1 本期按日 5 GiB / 1 GiB、按周 7 GiB / 2 GiB。
Map<String, Object?> _brushStats(String gran) {
  final week = gran == 'week';
  final n = week ? 12 : 30;
  Map<String, Object?> point(int i, int up, int down) {
    final start = week
        ? DateTime(2026, 8, 17 + i * 7)
        : DateTime(2026, 9, 30 + i);
    final end = week ? start.add(const Duration(days: 6)) : start;
    return {
      'start': _ymd(start),
      'end': _ymd(end),
      'uploaded': up,
      'downloaded': down,
      'added': i,
      'removed': 0,
    };
  }

  final last = n - 1;
  return {
    'granularity': week ? 'week' : 'day',
    'periods': n,
    'from': point(0, 0, 0)['start'],
    'to': '2026-10-29',
    'totals': [
      for (var i = 0; i < n; i++)
        point(
          i,
          i == last
              ? (week ? 30 : 5) * _gib
              : (i == last - 1 ? (week ? 20 : 4) * _gib : 0),
          i == last ? 4 * _gib : 0,
        ),
    ],
    'tasks': [
      {
        'id': 1,
        'name': '测试刷流',
        'periods': [
          for (var i = 0; i < n; i++)
            point(
              i,
              i == last ? (week ? 7 : 5) * _gib : 0,
              i == last ? (week ? 2 : 1) * _gib : 0,
            ),
        ],
      },
    ],
  };
}

final _overview = {
  'totals': {
    'uploaded': 11544872091648,
    'downloaded': 2199023255552,
    'ratio': 5.25,
    'seeding': 8,
    'leeching': 1,
    'bonus': 4567.8,
    'bonus_per_hour': 12.5,
    'seeding_size': 1099511627776,
    'site_count': 3,
    'unread_messages': 2,
  },
  'today': {
    'from': '2026-10-09',
    'to': '2026-10-09',
    'uploaded': 1073741824,
    'downloaded': 0,
    'bonus': 10,
    'sites': [],
  },
  'updated_at': 1791500000,
};

/// 下载器做种：一台在做种（另有下载完了没在做种的），一台连不上（原因很长）
final _seeding = {
  'total_seeding_count': 3,
  'total_seeding_size': 101468602368,
  'items': [
    {
      'id': 1,
      'name': 'qb-nas',
      'type': 'qbittorrent',
      'reachable': true,
      'seeding_count': 3,
      'seeding_size': 101468602368,
      'idle_count': 1,
      'idle_size': 12884901888,
    },
    {
      'id': 2,
      'name': 'qb-offline',
      'type': 'qbittorrent',
      'reachable': false,
      'error': '下载器 qb-offline 暂不可用，26s 前创建失败，33s 后重试: failed to create downloader qb-offline after 6 attempts: 连接被拒绝，请检查: 1) qBittorrent 是否正在运行 2) WebUI 是否已启用 3) 端口是否正确 (原始错误: Post "<地址>": dial tcp <地址>: connect: connection refused)',
      'seeding_count': 0,
      'seeding_size': 0,
      'idle_count': 0,
      'idle_size': 0,
    },
  ],
};

/// 站点列表：一个站点，带站点上的用户数据
final _sites = {
  'items': [
    {
      'name': 'hdsky',
      'display_name': 'HDSky',
      'enabled': true,
      'login': {'tier': 'none', 'days_remaining': 30},
      'attendance': {'supported': false, 'enabled': false, 'day': '2026-10-09'},
      'user': {
        'username': 'fakeuser',
        'uploaded': 11544872091648,
        'downloaded': 2199023255552,
        'ratio': 5.25,
        'bonus': 4567.8,
        'seeding': 8,
        'leeching': 1,
        'unread_messages': 0,
        'updated_at': 1791500000,
      },
    },
  ],
};

final _torrents = {
  'items': [
    {
      'downloader_id': 1,
      'downloader': 'qb',
      'task_id': 'h1',
      'info_hash': 'h1',
      'title': 'Some.Movie.2026.1080p',
      'progress': 42.5,
      'size': 2147483648,
      'state': 'downloading',
      'ratio': 0.1,
      'seeds': 5,
      'peers': 2,
      'upload_speed': 1024,
      'download_speed': 2048000,
      'eta': 600,
      'added_at': 1791400000,
      'completed_at': 0,
    },
  ],
  'total': 1,
  'page': 1,
  'page_size': 200,
  'failures': [],
};

/// 彻底删除的查找：进行中时只有种子与库文件，做完以后有辅种（受保护）、其他位置的链接与看不到的链接
Map<String, Object?> _purgeScan(String status, {bool blocked = false}) {
  final done = status == 'done';
  return {
    'id': 's1',
    'status': status,
    'scanned': done ? 3200 : 120,
    'incomplete': false,
    'unsupported': false,
    'torrent': {
      'downloader_id': 1,
      'downloader': 'qb',
      'hash': 'h1',
      'name': 'Some.Movie.2026.1080p',
      'present': true,
      'deletable': true,
      'files': <Object?>[],
      if (done) 'keep_data': '数据还有种子「Some.Movie.Collection」在用',
    },
    'related': [
      if (done)
        {
          'downloader_id': 1,
          'downloader': 'qb',
          'hash': 'x9',
          'name': 'Some.Movie.Other',
          'present': true,
          'deletable': false,
          'why': 'H&R 要求做种 3 天，还差 2 天',
          'files': ['movie.mkv'],
        },
    ],
    'unknown': <Object?>[],
    'files': [
      {
        'id': 7,
        'name': 'Some Movie (2026).mkv',
        'library': '电影',
        'mode': 'hardlink',
        'size': 2147483648,
        'season': 0,
        'episode': 0,
        'deletable': true,
      },
      {
        'id': 8,
        'name': 'Some Movie (2026).Featurette.mkv',
        'library': '电影',
        'mode': 'move',
        'size': 1048576,
        'season': 0,
        'episode': 0,
        'deletable': false,
        'note': '移动整理的文件是唯一的一份，不在这里删',
      },
    ],
    // 第一个是辅种 x9 用着的（受保护，勾了「仍然删除」才删），第二个是只用着一部分的 p1 用着的（不删），第三个没有种子在用
    'extras': [
      if (done) ...[
        {
          'name': 'movie.mkv',
          'root': 'downloads',
          'size': 2147483648,
          'used_by': [
            {'downloader_id': 1, 'hash': 'x9'},
          ],
        },
        {
          'name': 'movie.mkv',
          'root': 'collection',
          'size': 2147483648,
          'used_by': [
            {'downloader_id': 1, 'hash': 'p1'},
          ],
        },
        {
          'name': 'movie.mkv',
          'root': 'backup',
          'size': 2147483648,
          'used_by': <Object?>[],
        },
      ],
    ],
    'kept': [
      if (done)
        {'name': 'Some Movie (2026).mkv', 'root': 'movies', 'label': '《某电影》'},
    ],
    'extra_bytes': done ? 2147483648 : 0,
    'unseen': done ? 1 : 0,
    'unseen_files': done ? 1 : 0,
    'subscriptions': [
      {'id': 5, 'title': '某电影', 'status': 'active'},
    ],
    'partial': [
      if (done)
        {
          'downloader_id': 1,
          'downloader': 'qb',
          'hash': 'p1',
          'name': 'Some.Movie.Collection',
          'present': true,
          'deletable': true,
          'files': ['movie.mkv'],
          'other': 3,
          'other_bytes': 3221225472,
        },
    ],
    'unreachable': [if (done && blocked) '读不到下载器「tr」的种子'],
    'notes': <Object?>[],
  };
}

final _purgeResult = {
  'steps': [
    {'kind': 'subscription', 'target': '某电影', 'ok': true, 'message': '暂停了'},
    {
      'kind': 'torrent',
      'target': 'Some.Movie.2026.1080p',
      'ok': true,
      'message': '连数据删了',
    },
    {
      'kind': 'torrent',
      'target': 'Some.Movie.Other',
      'ok': true,
      'message': '连数据删了；受保护（H&R 要求做种 3 天，还差 2 天），确认了删除',
    },
    {
      'kind': 'file',
      'target': 'Some Movie (2026).mkv',
      'ok': true,
      'message': '删了库里的文件与整理记录',
    },
  ],
  'failed': 0,
  'extra_steps': [
    {'name': 'movie.mkv', 'root': 'downloads', 'ok': true, 'message': '删了'},
    {
      'name': 'movie.mkv',
      'root': 'collection',
      'ok': false,
      'skipped': true,
      'message': '种子「Some.Movie.Collection」还在用它，没有删',
    },
  ],
  'freed_bytes': 0,
  'left': [
    {'name': 'Some Movie (2026).mkv', 'remaining': 0, 'missing': 1},
  ],
  'incomplete': false,
  'unsupported': false,
};

/// 搜索结果：主机给的先后是 A、B、C（C 没有发布时间）
final _searchResult = {
  'items': [
    {
      'site': 'hdsky',
      'torrent_id': '101',
      'title': '沙丘 A 2160p',
      'size': 3 * _gib,
      'seeders': 5,
      'leechers': 1,
      'uploaded_at': 1791400000,
      'free': false,
      'has_hr': false,
    },
    {
      'site': 'hdsky',
      'torrent_id': '102',
      'title': '沙丘 B 1080p',
      'size': 1 * _gib,
      'seeders': 50,
      'leechers': 3,
      'uploaded_at': 1791600000,
      'free': true,
      'has_hr': false,
    },
    {
      'site': 'hdsky',
      'torrent_id': '103',
      'title': '沙丘 C 720p',
      'size': 2 * _gib,
      'seeders': 20,
      'leechers': 9,
      'free': false,
      'has_hr': false,
    },
  ],
  'total': 3,
  'sites': {'hdsky': 3},
  'errors': [],
  'duration_ms': 1200,
};

/// 推送用的两台下载器：qb 是默认的 qBittorrent，tr 是 Transmission
const _pushDownloaders = [
  {
    'id': 1,
    'name': 'qb',
    'type': 'qbittorrent',
    'default': true,
    'reachable': true,
    'upload_speed': 0,
    'download_speed': 0,
    'uploaded': 0,
    'downloaded': 0,
    'free_space': 1099511627776,
  },
  {
    'id': 2,
    'name': 'tr',
    'type': 'transmission',
    'default': false,
    'reachable': true,
    'upload_speed': 0,
    'download_speed': 0,
    'uploaded': 0,
    'downloaded': 0,
    'free_space': 1073741824,
  },
];

/// 网页「下载器设置」里预设的目录：qb 两个（电影是默认，配置里排在剧集后面），tr 一个
final _mobileOptions = {
  'sites': [],
  'downloaders': [],
  'profiles': [],
  'libraries': [],
  'directories': [
    {'downloader_id': 1, 'path': '/data/tv', 'alias': '剧集'},
    {
      'downloader_id': 1,
      'path': '/data/movies',
      'alias': '电影',
      'is_default': true,
    },
    {'downloader_id': 2, 'path': '/tr/downloads', 'is_default': true},
  ],
};

/// 安全存储写不进去（例如 Keystore 出错）。
class _BrokenStore extends MemoryHostStore {
  @override
  Future<void> save(HostRecord h) async => throw StateError('keystore 坏了');
}

class _World {
  _World(
    this.scopes, {
    this.mode = 'device',
    this.mobileFeatures = false,
    this.brushStats = false,
    this.downloaderSeeding = false,
    this.labels = false,
    this.mediaLibrary = false,
    this.downloaders = const [],
    this.purge = false,
    this.ratioGuard = false,
  });
  final bool mobileFeatures;

  /// 主机提供分享率保护（features 里有 ratio_guard）
  final bool ratioGuard;

  /// HDSky 的分享率保护触发着（恢复以后变 false）
  bool guardTripped = true;

  /// 接下来几次 GET /guard 回 502
  int failGuard = 0;

  /// 主机提供彻底删除（features 里有 torrent_purge）
  final bool purge;

  /// 读了几次查找的进度（第一次回进行中，以后回做完）
  int purgeReads = 0;

  /// 下一次 POST /torrents/purge 回 409（查找以后变了）
  bool purgeStale = false;

  /// 下一次 POST /torrents/purge 回 404（查找结果过期了）
  bool purgeGone = false;

  /// 查找结果写着有下载器读不到（这次做不了）
  bool purgeBlocked = false;

  /// 直接返回已查完的原始 JSON，覆盖不同主机版本和共享路径。
  Map<String, Object?>? purgePreview;

  /// 不为空时 POST /torrents/actions 的成功结果带这句说明（例如连数据删时只删了种子）
  String? actionsNote;

  /// 主机提供媒体库的内容（features 里有 media_library）
  final bool mediaLibrary;

  /// 媒体库内容：设了某个库的 Completer 时，这个库的请求等它完成才回（模拟回得慢）
  final holdLibrary = <int, Completer<void>>{};

  /// 剧集库那一项的片名（下拉刷新以后换一个，看列表是不是换成了新的）
  String tvTitle = '最后生还者';

  /// 电影库最前面新入库了几部（取完第 1 页以后设，模拟翻页期间库里有了新的）
  int movieShift = 0;

  /// 主机提供下载器的分类与标签（features 里有 downloader_labels）
  final bool labels;

  /// GET /downloaders 的下载器
  final List<Map<String, Object?>> downloaders;

  /// 接下来几次 GET /downloaders/1/labels 回 502
  int failLabels = 0;

  /// 主机提供各台下载器的做种情况（features 里有 downloader_seeding）
  final bool downloaderSeeding;

  /// 接下来几次 GET /downloaders/seeding 回 502
  int failSeeding = 0;

  /// 主机提供按周期分段的刷流统计（features 里有 brush_stats）
  final bool brushStats;

  /// 这些周期的 GET /brush/stats 回 502
  final Set<String> failStats = {};

  /// 刷流任务的 add_paused（运行时段让它暂停加种时的说明）；null 时不给
  String? brushAddPaused;
  List<String> scopes;
  final String mode;
  final hosts = <FakeHost>[];
  final requests = <String>[];
  late DhKey hostKey;

  /// 种子列表回 502（下载器连不上）
  bool failTorrents = false;

  /// 探索里第一部是不是已订阅（模拟在网页上删掉或建了这部剧的订阅）
  bool exploreSubscribed = true;

  /// 订阅 5 的版本锁：开没开、锁住的组与分辨率
  bool lockOn = true;
  String lockGroup = 'HHWEB';
  String lockRes = '1080p';

  /// AI 助手启用没有
  bool assistantEnabled = true;

  /// 主机配了语音输入没有；识别回的文字，transcribeReply 设了时回它（模拟出错）
  bool voice = false;
  String transcript = '暂停所有下载';
  ApiReply? transcribeReply;

  /// 确认过了没有
  bool approved = false;

  /// 接下来几次长轮询回 reset（每回一次，下一次读会话先失败一次）
  int eventsReset = 0;

  /// 接下来几次读会话回 502
  int detailFailures = 0;

  /// 设了以后长轮询一直等着它（模拟主机上没有新事件）
  Completer<void>? holdEvents;

  /// 设了以后发消息等着它才回
  Completer<void>? holdSend;

  Object? api(String method, String path) {
    requests.add('$method $path');
    final p = Uri.parse(path).path;
    return switch (p) {
      '/api/app/v1/meta' =>
        _meta(scopes)
          ..['features'] = [
            'overview',
            'assistant',
            if (mobileFeatures) ...[
              'mobile_editors',
              'brush_manage',
              'stats_export',
            ],
            if (brushStats) 'brush_stats',
            if (downloaderSeeding) 'downloader_seeding',
            if (labels) 'downloader_labels',
            if (purge) 'torrent_purge',
            if (mediaLibrary) 'media_library',
            if (ratioGuard) 'ratio_guard',
          ],
      '/api/app/v1/overview' => _overview,
      '/api/app/v1/downloaders' => {'items': downloaders},
      '/api/app/v1/search' => _searchResult,
      '/api/app/v1/push' => {
        'success': true,
        'skipped': false,
        'downloader_id': 1,
        'downloader': 'qb',
      },
      '/api/app/v1/mobile/options' => _mobileOptions,
      '/api/app/v1/media/libraries' => [
        _library(2, '剧集', 'tv'),
        _library(3, '电影', 'movie'),
        _library(4, '旧电影', 'movie', enabled: false),
        _library(5, '空库', 'movie'),
      ],
      final lp
          when lp.startsWith('/api/app/v1/media/libraries/') &&
              lp.endsWith('/items') =>
        () {
          final id = int.parse(lp.split('/')[6]);
          final reply = _libraryItems(id, Uri.parse(path).queryParameters);
          final hold = holdLibrary[id];
          return hold == null ? reply : hold.future.then<Object?>((_) => reply);
        }(),
      '/api/app/v1/downloaders/1/labels' when failLabels > 0 => () {
        failLabels--;
        return const ApiReply(502, {
          'error': 'upstream',
          'message': '读取下载器 qb 的分类与标签失败: EOF',
        });
      }(),
      '/api/app/v1/downloaders/1/labels' => {
        'downloader_id': 1,
        'downloader': 'qb',
        'type': 'qbittorrent',
        'supports_category': true,
        'categories': ['movie', 'tv'],
        'tags': ['hd', 'pt'],
      },
      '/api/app/v1/downloaders/2/labels' => {
        'downloader_id': 2,
        'downloader': 'tr',
        'type': 'transmission',
        'supports_category': false,
        'categories': [],
        'tags': ['keep'],
      },
      '/api/app/v1/downloaders/seeding' when failSeeding > 0 => () {
        failSeeding--;
        return const ApiReply(502, {'error': 'internal', 'message': '主机在重启'});
      }(),
      '/api/app/v1/downloaders/seeding' => _seeding,
      '/api/app/v1/guard' when failGuard > 0 => () {
        failGuard--;
        return const ApiReply(502, {'error': 'internal', 'message': '主机在重启'});
      }(),
      '/api/app/v1/guard' => _guardStatus(guardTripped),
      '/api/app/v1/guard/hdsky/resume' when !guardTripped => const ApiReply(
        409,
        {'error': 'conflict', 'message': '站点 HDSky 的分享率保护没有触发'},
      ),
      '/api/app/v1/guard/hdsky/resume' => () {
        guardTripped = false;
        return {
          'site': 'hdsky',
          'resume_torrents': false,
          'resumed': 0,
          'pending': 0,
          'gone': 0,
          'kept': 3,
          'message': 'HDSky 的分享率保护已恢复，可以新增下载了；保护暂停的 3 个种子保持暂停',
        };
      }(),
      '/api/app/v1/stats/summary' => {
        'totalUploaded': 1073741824,
        'totalDownloaded': 1024,
        'totalBonus': 12,
        'sites': [
          {'site': 'hdsky', 'hasBaseline': true},
        ],
      },
      '/api/app/v1/brush/tasks' => [
        {
          'id': 1,
          'name': '测试刷流',
          'enabled': true,
          'site': 'hdsky',
          'site_enabled': true,
          'downloader': 'qb',
          'active': 1,
          'downloading': 0,
          'active_size': 0,
          'today': {'uploaded': 0, 'downloaded': 0, 'added': 0, 'removed': 0},
          'total': {'uploaded': 0, 'downloaded': 0, 'added': 0, 'removed': 0},
          if (brushAddPaused != null) 'add_paused': brushAddPaused,
        },
      ],
      '/api/app/v1/brush/stats'
          when failStats.contains(
            Uri.parse(path).queryParameters['granularity'],
          ) =>
        const ApiReply(502, {'error': 'unavailable', 'message': '主机在重启'}),
      '/api/app/v1/brush/stats' => _brushStats(
        Uri.parse(path).queryParameters['granularity'] ?? 'day',
      ),
      '/api/app/v1/brush/tasks/1' => {'id': 1, 'name': '测试刷流', 'enabled': true},
      '/api/app/v1/brush/tasks/1/runs' => {
        'total': 1,
        'items': [
          {
            'id': 1,
            'status': 'partial',
            'summary': '一轮结束',
            'error': '下载器暂不可用',
            'started_at': _at,
            'steps': [
              {'kind': 'error', 'text': '磁盘查询失败'},
            ],
          },
        ],
      },
      '/api/app/v1/sites' => _sites,
      '/api/app/v1/explore' => {
        'items': [
          for (final (i, t) in const [
            '一部名字很长很长的剧集，标题要占满两行',
            '短名',
            '第三部',
          ].indexed)
            {
              'id': 100 + i,
              'media_type': 'tv',
              'title': t,
              'year': 2026,
              'vote_average': 7.9,
              'in_library': false,
              'subscribed': i == 0 && exploreSubscribed,
            },
        ],
        'page': 1,
        'total_pages': 1,
      },
      '/api/app/v1/subscriptions' => <Object?>[],
      '/api/app/v1/subscriptions/5' => {
        'id': 5,
        'media_type': 'tv',
        'tmdb_id': 100,
        'season': 4,
        'title': '现在就出发',
        'status': 'active',
        'upgrade': false,
        'source': 'manual',
        'progress': {
          'total': 6,
          'aired': 3,
          'in_library': 2,
          'downloading': 0,
          'missing': 1,
        },
        'created_at': 1791400000,
        'sites': <Object?>[],
        'lock_version': lockOn,
        'lock_group': lockGroup,
        'lock_resolution': lockRes,
        'episodes': <Object?>[],
        'torrents': <Object?>[],
      },
      '/api/app/v1/favicon/hdsky' => const ApiReply(404, {
        'error': 'not_found',
        'message': '没有图标',
      }),
      '/api/app/v1/torrents' =>
        failTorrents
            ? const ApiReply(502, {
                'error': 'downloader_unavailable',
                'message': '下载器 qb 连不上',
              })
            : _torrents,
      '/api/app/v1/torrents/actions' => {
        'succeeded': 1,
        'failed': 0,
        'results': [
          if (actionsNote != null)
            {
              'downloader_id': 1,
              'task_id': 'h1',
              'success': true,
              'message': actionsNote,
            },
        ],
      },
      '/api/app/v1/torrents/purge/scan' =>
        purgePreview ?? _purgeScan('running'),
      '/api/app/v1/torrents/purge/scans/s1' => _purgeScan(
        ++purgeReads > 1 ? 'done' : 'running',
        blocked: purgeBlocked,
      ),
      '/api/app/v1/torrents/purge' when purgeGone => () {
        purgeGone = false;
        return const ApiReply(404, {
          'error': 'not_found',
          'message': '查找结果不在了（只留 30 分钟）：重新查找',
        });
      }(),
      '/api/app/v1/torrents/purge' when purgeStale => () {
        purgeStale = false;
        return const ApiReply(409, {
          'error': 'stale',
          'message': '查找以后库或种子变了：重新查找',
        });
      }(),
      '/api/app/v1/torrents/purge' => _purgeResult,
      '/api/app/v1/assistant/status' => {
        'enabled': assistantEnabled,
        'model': assistantEnabled ? 'deepseek-flash' : '',
        'can_confirm': assistantEnabled && scopes.contains('app:write'),
        'chatops': false,
        if (voice) 'voice': true,
      },
      '/api/app/v1/assistant/transcribe' =>
        transcribeReply ?? {'text': transcript},
      '/api/app/v1/assistant/conversations' => [
        {
          'id': 7,
          'title': '暂停那个种子',
          'entry': 'app',
          'running': !approved,
          'created_at': _at,
          'updated_at': _at,
        },
      ],
      '/api/app/v1/assistant/conversations/7' when detailFailures > 0 => () {
        detailFailures--;
        return const ApiReply(502, {
          'error': 'unavailable',
          'message': '主机在重启',
        });
      }(),
      '/api/app/v1/assistant/conversations/7' => _assistantDetail(
        approved ? 'approved' : 'pending',
      ),
      '/api/app/v1/assistant/conversations/7/events' when eventsReset > 0 =>
        () {
          eventsReset--;
          detailFailures++;
          return {'events': [], 'reset': true, 'last': 0, 'running': true};
        }(),
      '/api/app/v1/assistant/conversations/7/events' when holdEvents != null =>
        holdEvents!.future.then<Object?>(
          (_) => {'events': [], 'reset': false, 'last': 100, 'running': false},
        ),
      '/api/app/v1/assistant/conversations/7/events' => {
        'events': [],
        'reset': false,
        'last': 100,
        'running': !approved,
      },
      '/api/app/v1/assistant/conversations/7/messages' =>
        (holdSend?.future ?? Future<void>.value()).then<Object?>(
          (_) => {
            'run_id': 'r2',
            'message': {
              'id': 3,
              'role': 'user',
              'content': '再问一句',
              'run_id': 'r2',
              'created_at': _at,
            },
          },
        ),
      '/api/app/v1/assistant/confirmations/9' => () {
        approved = true;
        return (_assistantDetail('approved')['confirmations'] as List).first;
      }(),
      _ => null,
    };
  }

  Map<String, Object?> _library(
    int id,
    String name,
    String kind, {
    bool enabled = true,
  }) => {
    'id': id,
    'name': name,
    'kind': kind,
    'anime': false,
    'path': '/medias/$name',
    'mode': '',
    'scrape': true,
    'classify_dir': false,
    'overwrite_mode': '',
    'enabled': enabled,
    'download_downloader_id': 0,
    'download_save_path': '',
    'download_category': '',
    'download_tags': '',
  };

  /// 媒体库的内容：电影库 35 部（每页 30），剧集库一季，空库什么都没有；q 按片名筛
  Map<String, Object?> _libraryItems(int id, Map<String, String> query) {
    final all = <Map<String, Object?>>[
      if (id == 2)
        {
          'media_type': 'tv',
          'tmdb_id': 100088,
          'title': tvTitle,
          'year': 2023,
          'season': 1,
          'episodes': [1, 2, 3, 5],
          'files': 4,
          'size': 4 << 30,
          'latest_at': 1795000000,
        },
      if (id == 3)
        for (var i = 1; i <= movieShift; i++)
          {
            'media_type': 'movie',
            'tmdb_id': 2000 + i,
            'title': '新电影 $i',
            'year': 2026,
            'season': 0,
            'episodes': <int>[],
            'files': 1,
            'size': 1 << 30,
            'latest_at': 1796000000 - i,
          },
      if (id == 3)
        for (var i = 1; i <= 35; i++)
          {
            'media_type': 'movie',
            'tmdb_id': 1000 + i,
            'title': '电影 $i',
            'year': 2000 + i,
            'season': 0,
            'episodes': <int>[],
            'files': i == 1 ? 2 : 1,
            'size': 1 << 30,
            'latest_at': 1795000000 - i,
          },
    ];
    final q = query['q'];
    final hits = q == null
        ? all
        : all.where((it) => (it['title'] as String).contains(q)).toList();
    final page = int.parse(query['page'] ?? '1');
    final size = int.parse(query['page_size'] ?? '20');
    return {
      'items': hits.skip((page - 1) * size).take(size).toList(),
      'total': hits.length,
      'page': page,
      'page_size': size,
    };
  }

  Future<MsgChannel> dial(Uri url, Duration timeout) async {
    final (dev, host) = Pipe.pair();
    final fake = FakeHost(host, hostKey, _hostId, mode: mode, api: api);
    hosts.add(fake);
    unawaited(fake.run());
    return dev;
  }
}

/// 读主机记录要等 [gate]（模拟冷启动时安全存储读得慢）。
class _SlowHostStore extends MemoryHostStore {
  _SlowHostStore(super.host, this.gate);
  final Future<void> gate;

  @override
  Future<HostRecord?> load() async {
    await gate;
    return super.load();
  }
}

/// GET /guard 的罐头：HDSky 触发了计费下载异常（保护暂停了 2 个、还有 1 个在暂停），M-Team 正常。
Map<String, Object?> _guardStatus(bool tripped) => {
  'enabled': true,
  'tripped': tripped ? 1 : 0,
  'sites': [
    {
      'site': 'hdsky',
      'name': 'HDSky',
      'state': tripped ? 'tripped' : 'ok',
      if (tripped) ...{
        'signal': 'billable',
        'signal_label': '计费下载异常',
        'reason': '24 小时内站点计费下载增加 1.56 TiB，pt-tools 预计 166.0 GiB，多出 1.40 TiB（阈值 50.0 GiB）',
        'tripped_at': 1797561000,
        'metrics': {
          'window_hours': 24,
          'baseline_at': 1797474600,
          'at': 1797561000,
          'billed_bytes': 1600 * _gib,
          'expected_bytes': 166 * _gib,
          'unexplained_bytes': 1434 * _gib,
          'ratio_before': 3.2,
          'ratio_now': 1.9,
          'ratio_adjusted': 2.1,
          'drop_pct': 34.4,
          'threshold_bytes': 50 * _gib,
          'threshold_pct': 15,
          'ledger_partial': false,
          'partial_judged': false,
        },
      },
      'disabled': false,
      'active': true,
      'paused': tripped ? 2 : 0,
      'pause_pending': tripped ? 1 : 0,
      'resume_pending': 0,
    },
    {
      'site': 'mteam',
      'name': 'M-Team',
      'state': 'ok',
      'disabled': false,
      'active': true,
      'paused': 0,
      'pause_pending': 0,
      'resume_pending': 0,
    },
  ],
};

Future<_World> _pumpApp(
  WidgetTester tester, {
  List<String> scopes = const ['app:read', 'app:write'],
  bool paired = true,
  String mode = 'device',
  bool mobileFeatures = false,
  bool brushStats = false,
  bool downloaderSeeding = false,
  bool labels = false,
  bool purge = false,
  bool mediaLibrary = false,
  bool ratioGuard = false,
  List<Map<String, Object?>> downloaders = const [],
  HostStore? store,
  Future<void>? hostLoaded,
  AppearanceStore? appearance,
  SortStore? sorts,
  UrlOpener? openUrl,
  VoiceRecorder Function()? recorder,
}) async {
  tester.platformDispatcher.localesTestValue = const [Locale('zh')];
  addTearDown(tester.platformDispatcher.clearLocalesTestValue);
  tester.view.physicalSize = const Size(1170, 2532);
  tester.view.devicePixelRatio = 3;
  addTearDown(tester.view.reset);
  final w = _World(
    [...scopes],
    mode: mode,
    mobileFeatures: mobileFeatures,
    brushStats: brushStats,
    downloaderSeeding: downloaderSeeding,
    labels: labels,
    mediaLibrary: mediaLibrary,
    downloaders: downloaders,
    purge: purge,
    ratioGuard: ratioGuard,
  );
  // 和 main 一样：启动前读出选过的排序
  final sortStore = sorts ?? MemorySortStore();
  late Map<SortList, SortChoice> initialSorts;
  late HostRecord rec;
  await tester.runAsync(() async {
    initialSorts = await loadInitialSorts(sortStore);
    w.hostKey = await DhKey.generate();
    final device = await DhKey.generate();
    rec = HostRecord(
      hostId: _hostId,
      hostKey: w.hostKey.publicKey,
      devicePrivate: device.privateKey,
      relays: const ['wss://relay.example.com'],
      deviceId: 1,
      deviceName: '测试手机',
      scopes: scopes,
      pairedAt: DateTime(2026, 10, 9),
    );
  });
  await tester.pumpWidget(
    ProviderScope(
      retry: (_, _) => null,
      overrides: [
        hostStoreProvider.overrideWithValue(
          store ??
              (hostLoaded != null
                  ? _SlowHostStore(paired ? rec : null, hostLoaded)
                  : MemoryHostStore(paired ? rec : null)),
        ),
        channelFactoryProvider.overrideWithValue(w.dial),
        refreshIntervalProvider.overrideWithValue(const Duration(days: 1)),
        appearanceStoreProvider.overrideWithValue(
          appearance ?? MemoryAppearanceStore(),
        ),
        sortStoreProvider.overrideWithValue(sortStore),
        initialSortsProvider.overrideWithValue(initialSorts),
        if (openUrl != null) urlOpenerProvider.overrideWithValue(openUrl),
        if (recorder != null) voiceRecorderFactory.overrideWithValue(recorder),
      ],
      child: const PtToolsApp(),
    ),
  );
  return w;
}

/// 等真的异步（握手里的加密是 Future）走完，再画几帧。
Future<void> _settle(WidgetTester tester, [int rounds = 8]) async {
  for (var i = 0; i < rounds; i++) {
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 30)),
    );
    await tester.pump(const Duration(milliseconds: 50));
  }
}

void main() {
  testWidgets('站点周期选择通过加密通道请求正确周期，海报有入口', (tester) async {
    final w = await _pumpApp(tester, mobileFeatures: true);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.text('站点'));
    await _settle(tester);
    expect(w.requests, contains('GET /api/app/v1/stats/summary?range=today'));
    await tester.tap(find.text('本周'));
    await _settle(tester);
    expect(w.requests, contains('GET /api/app/v1/stats/summary?range=7d'));
    expect(find.byTooltip('分享统计海报'), findsOneWidget);
    expect(find.textContaining('1.0 GiB'), findsOneWidget);
  });
  testWidgets('更多页底部的 Star 提示：点开仓库，打不开浏览器时复制地址', (tester) async {
    final opened = <Uri>[];
    var canOpen = true;
    await _pumpApp(
      tester,
      openUrl: (uri) async {
        opened.add(uri);
        return canOpen;
      },
    );
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') {
          copied = (call.arguments as Map)['text'] as String?;
        }
        return null;
      },
    );
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        null,
      ),
    );
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    final star = find.text('如果 pt-tools 对你有帮助，\n还请动动小手到 GitHub 点个 Star');
    await tester.ensureVisible(star);
    await tester.tap(star);
    await _settle(tester, 2);
    expect(opened, [Uri.parse('https://github.com/sunerpy/pt-tools')]);
    expect(copied, isNull);

    canOpen = false;
    await tester.tap(star);
    await _settle(tester, 2);
    expect(opened, hasLength(2));
    expect(copied, 'https://github.com/sunerpy/pt-tools');
    expect(find.text('打不开浏览器，仓库地址已复制'), findsOneWidget);
  });
  testWidgets('刷流显示运行错误与步骤，取消删除不会写入', (tester) async {
    final w = await _pumpApp(tester, mobileFeatures: true);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.text('刷流'));
    await _settle(tester);
    await tester.tap(find.text('测试刷流'));
    await _settle(tester);
    expect(find.textContaining('下载器暂不可用'), findsOneWidget);
    await tester.tap(find.textContaining('一轮结束'));
    await tester.pumpAndSettle();
    expect(find.text('磁盘查询失败'), findsOneWidget);
    await tester.tap(find.byType(PopupMenuButton<String>));
    await tester.pumpAndSettle();
    await tester.tap(find.text('删除'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('取消'));
    await tester.pumpAndSettle();
    expect(w.requests.where((r) => r.startsWith('DELETE')), isEmpty);
  });

  /// 打开「更多」里的刷流页
  Future<void> openBrush(WidgetTester tester) async {
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.text('刷流'));
    await _settle(tester);
  }

  String subtitleOf(WidgetTester tester, String title) {
    final tile = tester.widget<ListTile>(
      find.ancestor(of: find.text(title), matching: find.byType(ListTile)),
    );
    return (tile.subtitle! as Text).data!;
  }

  String readout(WidgetTester tester) => tester
      .widget<Text>(find.byKey(const ValueKey('brush-trend-readout')))
      .textSpan!
      .toPlainText();

  // 2026-10-28 用户：刷流任务要能按天、周、月、季度、年看统计，手机端也要同步
  testWidgets('刷流：按周期看收益，换成按周时重新请求，本期数字与任务的本期收益跟着换', (tester) async {
    final w = await _pumpApp(tester, mobileFeatures: true, brushStats: true);
    await openBrush(tester);
    expect(
      w.requests,
      contains('GET /api/app/v1/brush/stats?granularity=day&periods=30'),
    );
    expect(find.text('今日上传'), findsOneWidget);
    expect(find.text('昨日 4.0 GiB'), findsOneWidget);
    expect(subtitleOf(tester, '测试刷流'), contains('今日 ↑5.0 GiB ↓1.0 GiB'));
    expect(readout(tester), contains('（今日）'));

    await tester.tap(find.text('周'));
    await _settle(tester);
    expect(
      w.requests,
      contains('GET /api/app/v1/brush/stats?granularity=week&periods=12'),
    );
    expect(find.text('本周上传'), findsOneWidget);
    expect(find.text('30.0 GiB'), findsOneWidget);
    expect(find.text('上周 20.0 GiB'), findsOneWidget);
    expect(find.text('最近 12 周收益'), findsOneWidget);
    expect(subtitleOf(tester, '测试刷流'), contains('本周 ↑7.0 GiB ↓2.0 GiB'));
    expect(readout(tester), contains('11月2日–11月8日（本周）'));

    // 点第一根柱子：读数换成那一周
    final plot = tester.getTopLeft(
      find.byKey(const ValueKey('brush-trend-plot')),
    );
    await tester.tapAt(plot + const Offset(3, 40));
    await tester.pump();
    expect(readout(tester), contains('8月17日–8月23日'));
  });

  testWidgets('刷流：统计读取失败时说明并能重试，不拿今天的冒充本周', (tester) async {
    final w = await _pumpApp(tester, mobileFeatures: true, brushStats: true);
    w.failStats.add('week');
    await openBrush(tester);
    await tester.tap(find.text('周'));
    await _settle(tester);
    expect(find.text('收益统计读取失败'), findsOneWidget);
    expect(subtitleOf(tester, '测试刷流'), contains('本周 ↑— ↓—'));

    w.failStats.clear();
    await tester.tap(find.text('重试'));
    await _settle(tester);
    expect(find.text('收益统计读取失败'), findsNothing);
    expect(subtitleOf(tester, '测试刷流'), contains('本周 ↑7.0 GiB ↓2.0 GiB'));
  });

  // #932：运行时段让任务暂停加种时，列表里写出主机给的说明；手机上不编辑运行时段
  testWidgets('刷流：任务暂停加种时写出原因，能加种时不写', (tester) async {
    final w = await _pumpApp(tester, mobileFeatures: true);
    w.brushAddPaused = '暂停加种，17:30 起恢复';
    await openBrush(tester);
    expect(subtitleOf(tester, '测试刷流'), contains('暂停加种，17:30 起恢复'));

    w.brushAddPaused = null;
    await tester.drag(find.text('测试刷流'), const Offset(0, 400));
    await _settle(tester);
    expect(subtitleOf(tester, '测试刷流'), isNot(contains('暂停加种')));
  });

  testWidgets('刷流：主机没有分段统计时不显示周期，任务照旧写今天', (tester) async {
    final w = await _pumpApp(tester, mobileFeatures: true);
    await openBrush(tester);
    expect(find.byKey(const ValueKey('brush-period')), findsNothing);
    expect(subtitleOf(tester, '测试刷流'), contains('今天 ↑0 B ↓0 B'));
    expect(w.requests.where((r) => r.contains('/brush/stats')), isEmpty);
  });

  testWidgets('外观：点一套主题马上换上并存下来，打开跟随系统又回到明亮与暗黑', (tester) async {
    final store = MemoryAppearanceStore();
    await _pumpApp(tester, appearance: store);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    expect(find.text('跟随系统'), findsOneWidget, reason: '外观那一行写着现在的选择');
    await tester.tap(find.byKey(const Key('more-appearance')));
    await _settle(tester);
    expect(find.text('暖纸'), findsOneWidget);
    expect(find.text('石墨'), findsOneWidget);
    await tester.tap(find.byKey(const Key('theme-warm')));
    await _settle(tester);
    MaterialApp app() => tester.widget<MaterialApp>(find.byType(MaterialApp));
    expect(app().themeMode, ThemeMode.light);
    expect(app().theme!.scaffoldBackgroundColor, PtPalette.warm.canvas);
    expect(store.choice, ThemeChoice.warm);
    final follow = find.byKey(const Key('appearance-follow-system'));
    expect(tester.widget<SwitchListTile>(follow).value, isFalse);
    await tester.tap(follow);
    await _settle(tester);
    expect(store.choice, ThemeChoice.system);
    expect(app().themeMode, ThemeMode.system);
    expect(app().theme!.scaffoldBackgroundColor, PtPalette.light.canvas);
    expect(app().darkTheme!.scaffoldBackgroundColor, PtPalette.dark.canvas);
  });

  testWidgets('概览：显示主机的合计数字与站内信未读', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    expect(find.text('上传'), findsOneWidget);
    expect(find.text('下载（计费）'), findsOneWidget, reason: '账号的下载量写明是计费口径');
    expect(find.textContaining('每日快照只存这个口径'), findsOneWidget);
    expect(find.text('10.5 TiB'), findsOneWidget);
    expect(find.text('5.25'), findsOneWidget);
    expect(find.text('4,567.8'), findsOneWidget);
    expect(find.text('2'), findsWidgets);
    expect(find.text('pt-tools v1.0.0-test'), findsOneWidget);
    expect(w.requests, contains('GET /api/app/v1/overview'));
  });

  testWidgets('概览：每台下载器正在做种的个数与体积，没在做种的写在下面，连不上的写原因', (tester) async {
    final w = await _pumpApp(tester, downloaderSeeding: true);
    await _settle(tester);
    await tester.scrollUntilVisible(find.text('下载器做种'), 200);
    await tester.scrollUntilVisible(find.textContaining('各算一次'), 200);
    expect(w.requests, contains('GET /api/app/v1/downloaders/seeding'));
    // 卡头的合计与 qb-nas 那一行一样
    expect(find.text('3 个 · 94.5 GiB'), findsNWidgets(2));
    expect(find.text('另有 1 个下载完了没在做种（12.0 GiB）'), findsOneWidget);
    expect(find.text('连不上'), findsOneWidget);
    final reason = tester.widget<Text>(find.textContaining('暂不可用'));
    expect(reason.maxLines, 2, reason: '原因很长，只留两行');
  });

  testWidgets('概览：主机的版本没有下载器做种时不显示，也不请求', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.scrollUntilVisible(find.textContaining('更新于'), 200);
    expect(find.text('下载器做种'), findsNothing);
    expect(
      w.requests.where((r) => r.contains('/downloaders/seeding')),
      isEmpty,
    );
  });

  testWidgets('概览：下载器做种读不到时写一句，点重试再读', (tester) async {
    final w = await _pumpApp(tester, downloaderSeeding: true);
    w.failSeeding = 1;
    await _settle(tester);
    await tester.scrollUntilVisible(find.text('没取到下载器的做种情况'), 200);
    await tester.tap(find.widgetWithText(TextButton, '重试'));
    await _settle(tester);
    await tester.scrollUntilVisible(find.text('下载器做种'), 200);
    expect(find.text('3 个 · 94.5 GiB'), findsWidgets);
    expect(
      w.requests.where((r) => r == 'GET /api/app/v1/downloaders/seeding'),
      hasLength(2),
    );
  });

  for (final (width, scale) in const [(320.0, 2.0), (390.0, 1.3)]) {
    testWidgets('概览：$width 宽、字号 $scale 倍时下载器做种不溢出', (tester) async {
      await _pumpApp(tester, downloaderSeeding: true);
      tester.view.physicalSize = Size(width * 3, 2532);
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await _settle(tester);
      // 溢出时 Flutter 报 RenderFlex overflowed，测试就失败
      await tester.scrollUntilVisible(find.textContaining('各算一次'), 200);
      expect(find.text('qb-nas'), findsOneWidget);
      expect(find.text('连不上'), findsOneWidget);
    });
  }

  testWidgets('站点：站点上的下载量写明是计费口径', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.text('站点'));
    await _settle(tester);
    expect(w.requests, contains('GET /api/app/v1/sites'));
    expect(find.text('↓2.0 TiB（计费）'), findsOneWidget);
  });

  testWidgets('种子：完全控制的设备有操作菜单，删除要确认，取消以后不发请求', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.tap(find.text('种子'));
    await _settle(tester);
    expect(find.text('Some.Movie.2026.1080p'), findsOneWidget);
    expect(find.text('下载中'), findsWidgets);
    await tester.tap(find.byTooltip('操作'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('删除').last);
    await tester.pumpAndSettle();
    expect(find.text('删除这个种子？'), findsOneWidget);
    expect(find.text('只删种子（保留数据）'), findsOneWidget);
    expect(find.text('下载器删除（连数据）'), findsOneWidget);
    expect(find.text('彻底删除'), findsNothing, reason: '主机没有 torrent_purge');
    await tester.tap(find.text('取消'));
    await _settle(tester, 3);
    expect(w.requests.where((r) => r.contains('/torrents/actions')), isEmpty);
  });

  /// 发到主机的一个接口的请求体（按先后）
  List<Map<String, Object?>> bodiesOf(_World w, String method, String path) => [
    for (final h in w.hosts)
      for (final r in h.requests)
        if (r['method'] == method && r['path'] == path)
          jsonDecode(utf8.decode(h.bodies[r['id']]!.toBytes()))
              as Map<String, Object?>,
  ];

  Future<void> openDelete(WidgetTester tester) async {
    await tester.tap(find.text('种子'));
    await _settle(tester);
    await tester.tap(find.byTooltip('操作'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('删除').last);
    await tester.pumpAndSettle();
  }

  testWidgets('概览：分享率保护触发时在最上面写明站点、信号、原因与暂停的种子，正常的站点不列', (tester) async {
    final w = await _pumpApp(tester, ratioGuard: true);
    await _settle(tester);
    expect(w.requests, contains('GET /api/app/v1/guard'));
    expect(find.text('分享率保护已触发'), findsOneWidget);
    expect(find.text('HDSky'), findsOneWidget);
    expect(find.textContaining('计费下载异常 · '), findsOneWidget);
    expect(find.textContaining('多出 1.40 TiB'), findsOneWidget);
    expect(find.text('保护暂停的种子：3 个'), findsOneWidget, reason: '暂停着的加上还在暂停的');
    expect(find.text('M-Team'), findsNothing);
    // 提示卡在合计数字之前
    expect(
      tester.getTopLeft(find.text('分享率保护已触发')).dy,
      lessThan(tester.getTopLeft(find.text('上传')).dy),
    );
  });

  testWidgets('概览：恢复分享率保护要先确认，取消不发请求；确认时带上是否开始暂停的种子，恢复以后卡片去掉', (tester) async {
    final w = await _pumpApp(tester, ratioGuard: true);
    await _settle(tester);
    await tester.tap(find.byKey(const ValueKey('guard-resume-hdsky')));
    await tester.pumpAndSettle();
    expect(find.text('恢复 HDSky 的分享率保护？'), findsOneWidget);
    expect(find.text('同时开始保护暂停的 3 个种子'), findsOneWidget);
    await tester.tap(find.text('取消'));
    await _settle(tester, 3);
    expect(bodiesOf(w, 'POST', '/api/app/v1/guard/hdsky/resume'), isEmpty);

    await tester.tap(find.byKey(const ValueKey('guard-resume-hdsky')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('guard-resume-torrents')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('guard-resume-confirm')));
    await _settle(tester);
    expect(bodiesOf(w, 'POST', '/api/app/v1/guard/hdsky/resume'), [
      {'resume_torrents': false},
    ]);
    expect(find.textContaining('保护暂停的 3 个种子保持暂停'), findsOneWidget);
    expect(find.text('分享率保护已触发'), findsNothing, reason: '恢复以后重新读，没有触发的站点');
    expect(w.requests.where((r) => r == 'GET /api/app/v1/guard'), hasLength(2));
  });

  testWidgets('概览：默认同时开始暂停的种子；已在别处恢复（409）时写明原因并重新读', (tester) async {
    final w = await _pumpApp(tester, ratioGuard: true);
    await _settle(tester);
    w.guardTripped = false; // 网页上已经恢复了，App 里的卡片还是旧的
    await tester.tap(find.byKey(const ValueKey('guard-resume-hdsky')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('guard-resume-confirm')));
    await _settle(tester);
    expect(bodiesOf(w, 'POST', '/api/app/v1/guard/hdsky/resume'), [
      {'resume_torrents': true},
    ]);
    expect(find.textContaining('分享率保护没有触发'), findsOneWidget);
    expect(find.text('分享率保护已触发'), findsNothing);
  });

  testWidgets('概览：只读设备看得到分享率保护的提示，没有恢复按钮', (tester) async {
    await _pumpApp(tester, ratioGuard: true, scopes: const ['app:read']);
    await _settle(tester);
    expect(find.text('分享率保护已触发'), findsOneWidget);
    expect(find.byKey(const ValueKey('guard-resume-hdsky')), findsNothing);
    expect(find.textContaining('这台设备只读，不能恢复'), findsOneWidget);
  });

  testWidgets('概览：主机的版本没有分享率保护时不显示，也不请求', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    expect(find.text('分享率保护已触发'), findsNothing);
    expect(w.requests.where((r) => r.contains('/guard')), isEmpty);
  });

  testWidgets('概览：分享率保护读不到时写一句，点重试再读', (tester) async {
    final w = await _pumpApp(tester, ratioGuard: true);
    w.failGuard = 1;
    await _settle(tester);
    expect(find.text('读取分享率保护的状态失败'), findsOneWidget);
    await tester.tap(find.widgetWithText(TextButton, '重试').first);
    await _settle(tester);
    expect(find.text('分享率保护已触发'), findsOneWidget);
    expect(w.requests.where((r) => r == 'GET /api/app/v1/guard'), hasLength(2));
  });

  for (final (width, scale) in const [(320.0, 2.0), (390.0, 1.3)]) {
    testWidgets('概览：$width 宽、字号 $scale 倍时分享率保护的提示不溢出', (tester) async {
      await _pumpApp(tester, ratioGuard: true);
      tester.view.physicalSize = Size(width * 3, 2532);
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await _settle(tester);
      // 溢出时 Flutter 报 RenderFlex overflowed，测试就失败
      await tester.scrollUntilVisible(
        find.byKey(const ValueKey('guard-resume-hdsky')),
        200,
      );
      expect(find.text('HDSky'), findsOneWidget);
    });
  }

  // 2026-11-29 用户：硬链接入库的要能「下载器删除」与「彻底删除」，入口要有手机 App 的种子页
  testWidgets('种子：主机支持彻底删除时有三种删法，下载器删除发 delete_with_files', (tester) async {
    final w = await _pumpApp(tester, purge: true);
    await _settle(tester);
    await openDelete(tester);
    expect(find.text('彻底删除'), findsOneWidget);
    expect(find.text('库里是硬链接时，空间腾不出来'), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('delete-how-withData')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('delete-confirm')));
    await _settle(tester);
    final sent = bodiesOf(w, 'POST', '/api/app/v1/torrents/actions');
    expect(sent.single['action'], 'delete_with_files');
  });

  testWidgets('种子：下载器删除时数据还被别的种子用着、只删了种子，提示里写明', (tester) async {
    final w = await _pumpApp(tester, purge: true);
    w.actionsNote = '数据还被这台下载器里别的种子用着（例如辅种），只删了种子、留下数据';
    await _settle(tester);
    await openDelete(tester);
    await tester.tap(find.byKey(const ValueKey('delete-how-withData')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('delete-confirm')));
    await _settle(tester);
    expect(find.textContaining('只删了种子、留下数据'), findsOneWidget);
  });

  testWidgets('种子：彻底删除先查找（每 2 秒看一次进度），找完才能删；受保护的辅种要勾「仍然删除」，删完写每一步与没腾出来的', (
    tester,
  ) async {
    final w = await _pumpApp(tester, purge: true);
    await _settle(tester);
    await openDelete(tester);
    await tester.tap(find.byKey(const ValueKey('delete-how-purge')));
    await tester.pumpAndSettle();
    expect(find.text('下一步'), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('delete-confirm')));
    await _settle(tester);
    expect(bodiesOf(w, 'POST', '/api/app/v1/torrents/purge/scan').single, {
      'downloader_id': 1,
      'task_id': 'h1',
    });
    expect(find.text('正在查找其他位置的硬链接：已看 120 个文件…'), findsOneWidget);
    expect(find.text('Some Movie (2026).mkv'), findsOneWidget);
    FilledButton run() =>
        tester.widget<FilledButton>(find.byKey(const ValueKey('purge-run')));
    expect(run().onPressed, isNull, reason: '找完以前不能删');

    // 第一次看还在找，第二次找完了
    for (var i = 0; i < 2; i++) {
      await tester.pump(purgePollInterval);
      await _settle(tester);
    }
    expect(
      w.requests.where((r) => r == 'GET /api/app/v1/torrents/purge/scans/s1'),
      hasLength(2),
    );
    // 辅种受保护、没勾「仍然删除」：它用着的链接也不删；只用着一部分的种子用着的不删
    expect(find.text('找到 3 个（2.0 GiB），删其中 1 个，2 个还有种子在用、不删'), findsOneWidget);
    expect(find.text('downloads/movie.mkv（不删：还有种子在用）'), findsOneWidget);
    expect(find.text('collection/movie.mkv（不删：还有种子在用）'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('backup/movie.mkv'),
      100,
      scrollable: find
          .descendant(
            of: find.byType(ListView),
            matching: find.byType(Scrollable),
          )
          .last,
    );
    expect(find.text('backup/movie.mkv'), findsOneWidget);
    expect(
      find.text('1 个文件是别的整理记录在用的（《某电影》），不删、空间也腾不出来：要删到它的条目详情里删'),
      findsOneWidget,
    );
    expect(
      find.text('1 个文件还有 1 个链接在 pt-tools 看不到的地方，删完也腾不出这些文件的空间'),
      findsOneWidget,
    );
    expect(find.text('辅种 · Some.Movie.Other'), findsOneWidget);
    expect(find.text('受保护：H&R 要求做种 3 天，还差 2 天'), findsOneWidget);
    expect(find.text('也用着这些文件 · Some.Movie.Collection'), findsOneWidget);
    expect(
      find.text('删的时候只删种子、数据留着：数据还有种子「Some.Movie.Collection」在用'),
      findsOneWidget,
    );
    expect(find.text('另外还有 3 个别的文件（3.0 GiB），不删，它用着的链接也不删'), findsOneWidget);
    expect(find.text('不删：移动整理的文件是唯一的一份，不在这里删'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('暂停下载过它的订阅'),
      200,
      scrollable: find
          .descendant(
            of: find.byType(ListView),
            matching: find.byType(Scrollable),
          )
          .last,
    );
    expect(find.text('暂停下载过它的订阅'), findsOneWidget);
    expect(run().onPressed, isNotNull);

    // 先碰上「查找结果过期了」：提示并重新查找
    w.purgeGone = true;
    await tester.tap(find.byKey(const ValueKey('purge-run')));
    await _settle(tester);
    expect(find.text('查找结果不在了（只留 30 分钟），已经重新查找'), findsOneWidget);
    expect(
      bodiesOf(w, 'POST', '/api/app/v1/torrents/purge/scan'),
      hasLength(2),
    );
    await tester.pump(purgePollInterval);
    await _settle(tester);

    // 再碰上「查找以后变了」：提示并重新查找
    w.purgeStale = true;
    await tester.ensureVisible(find.byKey(const ValueKey('purge-force-1|x9')));
    await tester.tap(find.byKey(const ValueKey('purge-force-1|x9')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('purge-run')));
    await _settle(tester);
    expect(find.text('查找以后种子或库里的文件变了，已经重新查找'), findsOneWidget);
    expect(
      bodiesOf(w, 'POST', '/api/app/v1/torrents/purge/scan'),
      hasLength(3),
    );
    await tester.pump(purgePollInterval);
    await _settle(tester);
    expect(
      find.text('找到 3 个（2.0 GiB），删其中 1 个，2 个还有种子在用、不删'),
      findsOneWidget,
      reason: '重新查找以后「仍然删除」要重新勾',
    );

    await tester.ensureVisible(find.byKey(const ValueKey('purge-force-1|x9')));
    await tester.tap(find.byKey(const ValueKey('purge-force-1|x9')));
    await tester.pump();
    expect(
      find.text('找到 3 个（2.0 GiB），删其中 2 个，1 个还有种子在用、不删'),
      findsOneWidget,
      reason: '勾了辅种的「仍然删除」：它用着的链接照删',
    );
    expect(find.text('downloads/movie.mkv'), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('purge-run')));
    await _settle(tester);
    final sent = bodiesOf(w, 'POST', '/api/app/v1/torrents/purge');
    expect(sent.last, {
      'scan_id': 's1',
      'confirm_protected': [
        {'downloader_id': 1, 'hash': 'x9'},
      ],
      'subscription': 'pause',
    });
    expect(find.text('删完了，5 步都做成了；另外 1 个链接没删，原因写在下面'), findsOneWidget);
    expect(find.text('种子「Some.Movie.Collection」还在用它，没有删'), findsOneWidget);
    expect(find.text('没有腾出空间'), findsOneWidget);
    expect(
      find.text('Some Movie (2026).mkv：还有 1 个链接在看不到的地方，空间没腾出来'),
      findsOneWidget,
    );
    expect(find.text('downloads/movie.mkv'), findsOneWidget);
    final before = w.requests
        .where((r) => r.startsWith('GET /api/app/v1/torrents?'))
        .length;
    await tester.tap(find.byKey(const ValueKey('purge-close')));
    await _settle(tester, 20);
    expect(find.byKey(const ValueKey('purge-result')), findsNothing);
    expect(find.text('Some.Movie.2026.1080p'), findsOneWidget, reason: '回到种子页');
    expect(
      w.requests.where((r) => r.startsWith('GET /api/app/v1/torrents?')).length,
      greaterThan(before),
      reason: '删过以后种子列表重新读',
    );
  });

  testWidgets('种子：查找结果写着有下载器读不到时，写明这次做不了，「彻底删除」不能点', (tester) async {
    final w = await _pumpApp(tester, purge: true);
    w.purgeBlocked = true;
    await _settle(tester);
    await openDelete(tester);
    await tester.tap(find.byKey(const ValueKey('delete-how-purge')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('delete-confirm')));
    await _settle(tester);
    for (var i = 0; i < 2; i++) {
      await tester.pump(purgePollInterval);
      await _settle(tester);
    }
    expect(find.text('这次彻底删除做不了：读不到下载器「tr」的种子。恢复以后重新查找'), findsOneWidget);
    expect(
      tester
          .widget<FilledButton>(find.byKey(const ValueKey('purge-run')))
          .onPressed,
      isNull,
    );
  });

  Future<_World> openPurgePreview(
    WidgetTester tester, {
    Map<String, Object> main = const {},
    Map<String, Object> related = const {},
    String? usedBy = 'h1',
    bool blocked = false,
  }) async {
    final w = await _pumpApp(tester, purge: true);
    final scan = _purgeScan('done', blocked: blocked);
    (scan['torrent']! as Map<String, Object>)
      ..remove('keep_data')
      ..addAll(main);
    ((scan['related']! as List).single as Map<String, Object>).addAll(related);
    scan['partial'] = [];
    scan['extras'] = [
      if (usedBy != null)
        {
          'name': 'movie.mkv',
          'root': 'downloads',
          'size': 2147483648,
          'used_by': [
            {'downloader_id': 1, 'hash': usedBy},
          ],
        },
    ];
    if (usedBy == null) {
      scan['extra_bytes'] = 0;
      scan['notes'] = ['本次保留 local/movie.mkv（在停用的下载器目录里）'];
    }
    w.purgePreview = scan;
    await _settle(tester);
    await openDelete(tester);
    await tester.tap(find.byKey(const ValueKey('delete-how-purge')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('delete-confirm')));
    await _settle(tester);
    expect(find.byKey(const ValueKey('purge-torrent-1|h1')), findsOneWidget);
    return w;
  }

  FilledButton purgeRun(WidgetTester tester) =>
      tester.widget<FilledButton>(find.byKey(const ValueKey('purge-run')));

  testWidgets('种子：彻底删除预览按共享数据组联动，库文件位置冲突只能由用户确认解除', (tester) async {
    final w = await openPurgePreview(
      tester,
      main: {'data_group': 7, 'uses_library_path': true},
      related: {'data_group': 7},
    );
    final force = find.byKey(const ValueKey('purge-force-1|x9'));
    void checkBlocked() {
      expect(purgeRun(tester).onPressed, isNull);
      expect(tester.widget<Checkbox>(force).value, false);
      expect(find.text('保留种子和下载数据'), findsOneWidget);
      expect(find.textContaining('库文件和要保留的下载数据在同一位置'), findsOneWidget);
      expect(find.text('downloads/movie.mkv（不删：还有种子在用）'), findsOneWidget);
      expect(find.text('找到 1 个（2.0 GiB），都还有种子在用，不删'), findsOneWidget);
      expect(bodiesOf(w, 'POST', '/api/app/v1/torrents/purge'), isEmpty);
    }

    checkBlocked();
    await tester.tap(force);
    await tester.pump();
    expect(purgeRun(tester).onPressed, isNotNull);
    expect(find.textContaining('库文件和要保留的下载数据在同一位置'), findsNothing);
    expect(find.text('找到 1 个（2.0 GiB），一起删'), findsOneWidget);
    expect(find.text('downloads/movie.mkv'), findsOneWidget);
    expect(find.text('删除种子和下载数据'), findsNWidgets(2));
    await tester.tap(force);
    await tester.pump();
    checkBlocked();
    await tester.tap(force);
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('purge-run')));
    await _settle(tester);
    expect(bodiesOf(w, 'POST', '/api/app/v1/torrents/purge').single, {
      'scan_id': 's1',
      'confirm_protected': [
        {'downloader_id': 1, 'hash': 'x9'},
      ],
      'subscription': 'pause',
    });
  });

  testWidgets('种子：彻底删除预览主种未确认时辅种只删任务，确认后恢复', (tester) async {
    await openPurgePreview(
      tester,
      main: {'deletable': false, 'why': '保种', 'data_group': 2},
      related: {'deletable': true, 'data_group': 2},
      usedBy: 'x9',
    );
    expect(find.text('只删种子，保留共用的下载数据'), findsOneWidget);
    expect(find.text('downloads/movie.mkv（不删：还有种子在用）'), findsOneWidget);
    expect(find.text('种子与下载数据'), findsOneWidget);
    expect(purgeRun(tester).onPressed, isNotNull);
    await tester.tap(find.byKey(const ValueKey('purge-force-1|h1')));
    await tester.pump();
    expect(find.text('只删种子，保留共用的下载数据'), findsNothing);
    expect(find.text('找到 1 个（2.0 GiB），一起删'), findsOneWidget);
  });

  testWidgets('种子：彻底删除预览旧主机只删主任务，保留下载数据和对应链接', (tester) async {
    await openPurgePreview(tester, main: {'keep_data': '还有其他种子在用'});
    expect(find.text('删的时候只删种子、数据留着：还有其他种子在用'), findsOneWidget);
    expect(find.text('找到 1 个（2.0 GiB），都还有种子在用，不删'), findsOneWidget);
    expect(purgeRun(tester).onPressed, isNotNull);
  });

  testWidgets('种子：彻底删除预览库内同一路径仍有必须保留数据的辅种，确认也不能删', (tester) async {
    final w = await openPurgePreview(
      tester,
      main: {'data_group': 3},
      related: {
        'keep_data': '还有其他文件',
        'data_group': 3,
        'uses_library_path': true,
      },
    );
    await tester.tap(find.byKey(const ValueKey('purge-force-1|x9')));
    await tester.pump();
    expect(purgeRun(tester).onPressed, isNull);
    expect(find.text('删的时候只删种子、数据留着：还有其他文件'), findsOneWidget);
    expect(find.text('找到 1 个（2.0 GiB），都还有种子在用，不删'), findsOneWidget);
    expect(bodiesOf(w, 'POST', '/api/app/v1/torrents/purge'), isEmpty);
  });

  testWidgets('种子：彻底删除预览消失的任务仍保留链接，零组号不影响独立任务', (tester) async {
    await openPurgePreview(
      tester,
      main: {'present': false, 'data_group': 0},
      related: {'deletable': true, 'data_group': 0, 'uses_library_path': true},
    );
    expect(find.text('已经不在下载器里了'), findsOneWidget);
    expect(find.text('找到 1 个（2.0 GiB），本次全部保留'), findsOneWidget);
    expect(find.text('downloads/movie.mkv（不删：未能核实关联种子）'), findsOneWidget);
    expect(purgeRun(tester).onPressed, isNotNull);
  });

  testWidgets('种子：彻底删除预览无法核实链接关联的任务时保留该链接', (tester) async {
    await openPurgePreview(tester, usedBy: 'other');
    expect(find.text('downloads/movie.mkv（不删：未能核实关联种子）'), findsOneWidget);
    expect(find.text('找到 1 个（2.0 GiB），本次全部保留'), findsOneWidget);
    expect(purgeRun(tester).onPressed, isNotNull);
  });

  testWidgets('种子：彻底删除预览无法核实不宣称一起删', (tester) async {
    await openPurgePreview(tester, blocked: true);
    expect(find.byKey(const ValueKey('purge-blocked')), findsOneWidget);
    expect(purgeRun(tester).onPressed, isNull);
    expect(find.textContaining('一起删'), findsNothing);
    expect(find.text('找到 1 个（2.0 GiB），本次无法删除'), findsOneWidget);
    expect(find.text('删除种子和下载数据'), findsNothing);
  });

  testWidgets('种子：彻底删除预览停用目录的链接已保留，不把没有可删链接说成没找到', (tester) async {
    await openPurgePreview(tester, usedBy: null);
    expect(find.text('没有其他待删的硬链接'), findsOneWidget);
    expect(find.text('本次保留 local/movie.mkv（在停用的下载器目录里）'), findsOneWidget);
  });

  testWidgets('种子：只读设备没有操作菜单', (tester) async {
    await _pumpApp(tester, scopes: const ['app:read']);
    await _settle(tester);
    await tester.tap(find.text('种子'));
    await _settle(tester);
    expect(find.text('Some.Movie.2026.1080p'), findsOneWidget);
    expect(find.byTooltip('操作'), findsNothing);
  });

  /// 最近一次种子列表请求的查询参数
  Map<String, String> lastTorrentsQuery(_World w) => Uri.parse(
    w.requests
        .lastWhere((r) => r.startsWith('GET /api/app/v1/torrents?'))
        .substring('GET '.length),
  ).queryParameters;

  /// 关上底部面板（点面板上方的遮罩）
  Future<void> closeSheet(WidgetTester tester) async {
    await tester.tapAt(const Offset(20, 20));
    await _settle(tester);
  }

  // 2026-11-21 用户：「手机APP下载添加下排序」；排序「两处都加」（种子页与搜索结果）
  testWidgets('种子：选了排序以后主机按它排，换状态筛选、刷新都保持，并且记下来', (tester) async {
    final store = MemorySortStore();
    final w = await _pumpApp(tester, sorts: store);
    await _settle(tester);
    await tester.tap(find.text('种子'));
    await _settle(tester);
    expect(
      lastTorrentsQuery(w),
      allOf(containsPair('sort', 'added_at'), containsPair('order', 'desc')),
      reason: '默认按添加时间从新到旧',
    );
    final chip = find.byKey(const ValueKey('sort-torrents'));
    expect(
      find.descendant(of: chip, matching: find.text('添加时间')),
      findsOneWidget,
    );

    await tester.tap(chip);
    await _settle(tester);
    await tester.tap(find.byKey(const ValueKey('sort-field-size')));
    await _settle(tester);
    expect(find.byKey(const ValueKey('sort-field-size')), findsNothing);
    expect(
      lastTorrentsQuery(w),
      allOf(containsPair('sort', 'size'), containsPair('order', 'desc')),
    );
    expect(
      find.descendant(of: chip, matching: find.text('体积')),
      findsOneWidget,
    );

    // 换方向马上生效，面板不关
    await tester.tap(chip);
    await _settle(tester);
    await tester.tap(find.text('升序'));
    await _settle(tester);
    expect(find.byKey(const Key('sort-direction')), findsOneWidget);
    expect(
      lastTorrentsQuery(w),
      allOf(containsPair('sort', 'size'), containsPair('order', 'asc')),
    );
    await closeSheet(tester);

    await tester.tap(find.text('做种中'));
    await _settle(tester);
    expect(
      lastTorrentsQuery(w),
      allOf(
        containsPair('state', 'seeding'),
        containsPair('sort', 'size'),
        containsPair('order', 'asc'),
      ),
    );

    // 刷新（定时刷新与下拉刷新都是重读这一页）
    final before = w.requests.length;
    ProviderScope.containerOf(tester.element(find.byType(PtToolsApp)))
        .invalidate(torrentsProvider);
    await _settle(tester);
    expect(w.requests.length, greaterThan(before));
    expect(
      lastTorrentsQuery(w),
      allOf(
        containsPair('state', 'seeding'),
        containsPair('sort', 'size'),
        containsPair('order', 'asc'),
      ),
    );
    expect(store.saved, {
      SortList.torrents: const SortChoice('size', descending: false),
    });
  });

  testWidgets('种子：重开 App 时第一次请求就按上次选的排序', (tester) async {
    final w = await _pumpApp(
      tester,
      sorts: MemorySortStore({
        SortList.torrents: const SortChoice('upload_speed'),
      }),
    );
    await _settle(tester);
    await tester.tap(find.text('种子'));
    await _settle(tester);
    final torrents = w.requests.where(
      (r) => r.startsWith('GET /api/app/v1/torrents?'),
    );
    expect(torrents, isNotEmpty);
    for (final r in torrents) {
      expect(r, contains('sort=upload_speed'));
      expect(r, contains('order=desc'));
    }
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('sort-torrents')),
        matching: find.text('上传速度'),
      ),
      findsOneWidget,
    );
  });

  /// 打开搜索页搜「沙丘」
  Future<void> searchDune(WidgetTester tester) async {
    await tester.tap(
      find.descendant(
        of: find.byType(NavigationBar),
        matching: find.text('搜索'),
      ),
    );
    await _settle(tester);
    await tester.enterText(find.byKey(const Key('search-input')), '沙丘');
    await tester.tap(
      find.descendant(
        of: find.byKey(const Key('search-input')),
        matching: find.byType(IconButton),
      ),
    );
    await _settle(tester);
  }

  const resultA = '沙丘 A 2160p', resultB = '沙丘 B 1080p', resultC = '沙丘 C 720p';

  /// 结果从上到下的先后
  List<String> shownOrder(WidgetTester tester) {
    final y = {
      for (final t in [resultA, resultB, resultC])
        t: tester.getTopLeft(find.text(t)).dy,
    };
    return y.keys.toList()..sort((a, b) => y[a]!.compareTo(y[b]!));
  }

  testWidgets('搜索：结果在手机上按做种数、发布时间排，默认顺序是主机给的先后，选过的记下来', (tester) async {
    final store = MemorySortStore();
    final w = await _pumpApp(tester, sorts: store);
    await _settle(tester);
    await searchDune(tester);
    expect(shownOrder(tester), [resultA, resultB, resultC]);
    final chip = find.byKey(const ValueKey('sort-search'));
    expect(
      find.descendant(of: chip, matching: find.text('默认顺序')),
      findsOneWidget,
    );

    await tester.tap(chip);
    await _settle(tester);
    expect(
      find.byKey(const Key('sort-direction')),
      findsNothing,
      reason: '默认顺序没有方向',
    );
    await tester.tap(find.byKey(const ValueKey('sort-field-seeders')));
    await _settle(tester);
    expect(shownOrder(tester), [resultB, resultC, resultA]);
    expect(store.saved, {SortList.search: const SortChoice('seeders')});

    await tester.tap(chip);
    await _settle(tester);
    await tester.tap(find.text('升序'));
    await _settle(tester);
    await closeSheet(tester);
    expect(shownOrder(tester), [resultA, resultC, resultB]);

    // 没有发布时间的（C）两个方向都在最后
    await tester.tap(chip);
    await _settle(tester);
    await tester.tap(find.byKey(const ValueKey('sort-field-uploaded_at')));
    await _settle(tester);
    expect(shownOrder(tester), [resultA, resultB, resultC]);
    await tester.tap(chip);
    await _settle(tester);
    await tester.tap(find.text('降序'));
    await _settle(tester);
    await closeSheet(tester);
    expect(shownOrder(tester), [resultB, resultA, resultC]);

    await tester.tap(chip);
    await _settle(tester);
    await tester.tap(find.byKey(const ValueKey('sort-field-default')));
    await _settle(tester);
    expect(shownOrder(tester), [resultA, resultB, resultC]);
    expect(
      w.requests.where((r) => r == 'POST /api/app/v1/search'),
      hasLength(1),
      reason: '在手机上排，不重新搜',
    );
  });

  testWidgets('搜索：重开 App 以后结果按上次选的排序排', (tester) async {
    await _pumpApp(
      tester,
      sorts: MemorySortStore({SortList.search: const SortChoice('size')}),
    );
    await _settle(tester);
    await searchDune(tester);
    expect(shownOrder(tester), [resultA, resultC, resultB]);
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('sort-search')),
        matching: find.text('体积'),
      ),
      findsOneWidget,
    );
  });

  // 「只看免费」和排序在同一行：320 宽、字号 2 倍时两块一共比这一行宽，要能左右滑，不能溢出
  for (final (width, scale) in const [(320.0, 2.0), (390.0, 1.3)]) {
    testWidgets('搜索：$width 宽、字号 $scale 倍时排序那一行不溢出，排序点得到', (tester) async {
      await _pumpApp(
        tester,
        sorts: MemorySortStore({
          SortList.search: const SortChoice('uploaded_at'),
        }),
      );
      tester.view.physicalSize = Size(width * 3, 2532);
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await _settle(tester);
      // 溢出时 Flutter 报 RenderFlex overflowed，测试就失败
      await searchDune(tester);
      expect(find.text(resultB), findsOneWidget, reason: '按发布时间新的在前');
      final chip = find.byKey(const ValueKey('sort-search'));
      await tester.ensureVisible(chip);
      await tester.pump();
      expect(tester.getRect(chip).right, lessThanOrEqualTo(width));
      await tester.tap(chip);
      await _settle(tester);
      expect(find.byKey(const ValueKey('sort-field-seeders')), findsOneWidget);
    });
  }

  /// 发出的推送的请求体（按先后）
  List<Map<String, Object?>> pushBodies(_World w) => [
    for (final h in w.hosts)
      for (final r in h.requests)
        if (r['method'] == 'POST' && r['path'] == '/api/app/v1/push')
          jsonDecode(utf8.decode(h.bodies[r['id']]!.toBytes()))
              as Map<String, Object?>,
  ];

  String fieldText(WidgetTester tester, String key) =>
      tester.widget<TextField>(find.byKey(Key(key))).controller!.text;

  Future<void> tapInSheet(WidgetTester tester, Finder f) async {
    await tester.ensureVisible(f);
    await tester.pump();
    await tester.tap(f);
    await tester.pump();
  }

  // 2026-11-21 用户：「只能选下载器，选不了目录……下载时选择下载器也应支持比如选择下载器目录、分类、标签之类的」
  testWidgets('搜索：推送时选下载器、预设目录、分类与标签；Transmission 没有分类；关掉面板不推送', (
    tester,
  ) async {
    final w = await _pumpApp(
      tester,
      mobileFeatures: true,
      labels: true,
      downloaders: _pushDownloaders,
    );
    await _settle(tester);
    await searchDune(tester);

    await tester.tap(find.byTooltip('推送到下载器').first);
    await _settle(tester);
    expect(find.byKey(const Key('push-submit')), findsOneWidget);
    await closeSheet(tester);
    expect(find.byKey(const Key('push-submit')), findsNothing);
    expect(pushBodies(w), isEmpty, reason: '关掉面板是不推送');

    await tester.tap(find.byTooltip('推送到下载器').first);
    await _settle(tester);
    expect(w.requests, contains('GET /api/app/v1/mobile/options'));
    expect(w.requests, contains('GET /api/app/v1/downloaders/1/labels'));
    expect(
      tester
          .widget<ListTile>(find.byKey(const ValueKey('push-downloader-1')))
          .selected,
      isTrue,
      reason: '先选默认下载器',
    );
    expect(
      fieldText(tester, 'push-save-path'),
      isEmpty,
      reason: '默认不选预设目录，用下载器自己的默认目录（和网页的推送弹窗一样）',
    );
    expect(
      tester
          .widget<ChoiceChip>(find.byKey(const ValueKey('push-dir-default')))
          .selected,
      isTrue,
    );
    expect(
      tester
          .widgetList<ChoiceChip>(find.byType(ChoiceChip))
          .map((c) => c.key)
          .whereType<ValueKey<String>>()
          .map((k) => k.value)
          .where((v) => v.startsWith('push-dir-'))
          .toList(),
      ['push-dir-default', 'push-dir-/data/movies', 'push-dir-/data/tv'],
      reason: '标了默认的预设目录排在最前',
    );
    expect(find.byKey(const ValueKey('push-category-movie')), findsOneWidget);
    expect(find.byKey(const ValueKey('push-tag-pt')), findsOneWidget);

    await tapInSheet(tester, find.byKey(const ValueKey('push-dir-/data/tv')));
    expect(fieldText(tester, 'push-save-path'), '/data/tv');
    await tapInSheet(tester, find.byKey(const ValueKey('push-category-tv')));
    expect(fieldText(tester, 'push-category'), 'tv');
    await tapInSheet(tester, find.byKey(const ValueKey('push-tag-hd')));
    await tester.enterText(
      find.byKey(const Key('push-tag-input')),
      'mobile，手机',
    );
    await tapInSheet(tester, find.byTooltip('加上这些标签'));
    expect(
      tester
          .widget<FilterChip>(find.byKey(const ValueKey('push-tag-手机')))
          .selected,
      isTrue,
    );
    expect(fieldText(tester, 'push-tag-input'), isEmpty);
    await tapInSheet(tester, find.byKey(const Key('push-submit')));
    await _settle(tester);
    expect(pushBodies(w), [
      {
        'site': 'hdsky',
        'torrent_id': '101',
        'downloader_id': 1,
        'title': resultA,
        'category': 'tv',
        'tags': 'hd,mobile,手机',
        'save_path': '/data/tv',
      },
    ]);
    expect(find.text('已推送到 qb'), findsOneWidget);

    // 换成 Transmission：目录回到下载器默认，分类只写说明，标签只列它的
    await tester.tap(find.byTooltip('推送到下载器').at(1));
    await _settle(tester);
    await tapInSheet(tester, find.byKey(const ValueKey('push-downloader-2')));
    await _settle(tester);
    expect(w.requests, contains('GET /api/app/v1/downloaders/2/labels'));
    expect(fieldText(tester, 'push-save-path'), isEmpty);
    expect(find.byKey(const Key('push-category')), findsNothing);
    expect(find.text('Transmission 没有分类，可以用标签归类'), findsOneWidget);
    expect(find.byKey(const ValueKey('push-tag-hd')), findsNothing);
    await tapInSheet(tester, find.byKey(const ValueKey('push-dir-default')));
    expect(fieldText(tester, 'push-save-path'), isEmpty);
    await tapInSheet(tester, find.byKey(const ValueKey('push-tag-keep')));
    await tapInSheet(tester, find.byKey(const Key('push-submit')));
    await _settle(tester);
    expect(pushBodies(w).last, {
      'site': 'hdsky',
      'torrent_id': '102',
      'downloader_id': 2,
      'title': resultB,
      'category': null,
      'tags': 'keep',
      'save_path': null,
    });
  });

  // 用户文档：换下载器时从上一台的标签里选的不再算，自己输入的标签留着，目录回到下载器默认
  testWidgets('搜索：推送面板里换下载器，自己加的标签留着，从上一台选的不带', (tester) async {
    final w = await _pumpApp(
      tester,
      mobileFeatures: true,
      labels: true,
      downloaders: _pushDownloaders,
    );
    await _settle(tester);
    await searchDune(tester);
    await tester.tap(find.byTooltip('推送到下载器').first);
    await _settle(tester);
    await tapInSheet(tester, find.byKey(const ValueKey('push-tag-hd')));
    await tester.enterText(find.byKey(const Key('push-tag-input')), 'mine');
    await tapInSheet(tester, find.byTooltip('加上这些标签'));

    await tapInSheet(tester, find.byKey(const ValueKey('push-dir-/data/tv')));
    await tapInSheet(tester, find.byKey(const ValueKey('push-downloader-2')));
    await _settle(tester);
    expect(
      fieldText(tester, 'push-save-path'),
      isEmpty,
      reason: '上一台的预设目录不带到这一台',
    );
    expect(find.byKey(const ValueKey('push-tag-hd')), findsNothing);
    expect(
      tester
          .widget<FilterChip>(find.byKey(const ValueKey('push-tag-mine')))
          .selected,
      isTrue,
    );
    await tapInSheet(tester, find.byKey(const ValueKey('push-tag-keep')));

    // 换回第一台：之前选的 hd 不再选着
    await tapInSheet(tester, find.byKey(const ValueKey('push-downloader-1')));
    await _settle(tester);
    expect(fieldText(tester, 'push-save-path'), isEmpty);
    expect(
      tester
          .widget<FilterChip>(find.byKey(const ValueKey('push-tag-hd')))
          .selected,
      isFalse,
    );
    await tapInSheet(tester, find.byKey(const ValueKey('push-downloader-2')));
    await _settle(tester);
    await tapInSheet(tester, find.byKey(const ValueKey('push-tag-keep')));
    await tapInSheet(
      tester,
      find.byKey(const ValueKey('push-dir-/tr/downloads')),
    );
    await tapInSheet(tester, find.byKey(const Key('push-submit')));
    await _settle(tester);
    expect(pushBodies(w), [
      {
        'site': 'hdsky',
        'torrent_id': '101',
        'downloader_id': 2,
        'title': resultA,
        'category': null,
        'tags': 'mine,keep',
        'save_path': '/tr/downloads',
      },
    ]);
  });

  testWidgets('搜索：主机没有预设目录与分类标签的接口时只有输入框，照样推送；Transmission 按类型认出来', (
    tester,
  ) async {
    final w = await _pumpApp(tester, downloaders: _pushDownloaders);
    await _settle(tester);
    await searchDune(tester);
    await tester.tap(find.byTooltip('推送到下载器').first);
    await _settle(tester);
    expect(
      w.requests.where(
        (r) => r.contains('/labels') || r.contains('/mobile/options'),
      ),
      isEmpty,
    );
    expect(fieldText(tester, 'push-save-path'), isEmpty);
    await tester.enterText(find.byKey(const Key('push-save-path')), '/mnt/new');
    await tester.enterText(find.byKey(const Key('push-category')), 'docs');
    await tester.enterText(find.byKey(const Key('push-tag-input')), 'a, b');
    await tapInSheet(tester, find.byKey(const Key('push-submit')));
    await _settle(tester);
    expect(pushBodies(w), [
      {
        'site': 'hdsky',
        'torrent_id': '101',
        'downloader_id': 1,
        'title': resultA,
        'category': 'docs',
        'tags': 'a,b',
        'save_path': '/mnt/new',
      },
    ]);

    await tester.tap(find.byTooltip('推送到下载器').first);
    await _settle(tester);
    await tapInSheet(tester, find.byKey(const ValueKey('push-downloader-2')));
    expect(find.byKey(const Key('push-category')), findsNothing);
    expect(find.text('Transmission 没有分类，可以用标签归类'), findsOneWidget);
  });

  testWidgets('搜索：读不到分类与标签时写明原因，点重试再读；读不到也能推送', (tester) async {
    final w = await _pumpApp(
      tester,
      mobileFeatures: true,
      labels: true,
      downloaders: _pushDownloaders,
    );
    w.failLabels = 1;
    await _settle(tester);
    await searchDune(tester);
    await tester.tap(find.byTooltip('推送到下载器').first);
    await _settle(tester);
    expect(find.text('没读到分类与标签：读取下载器 qb 的分类与标签失败: EOF'), findsOneWidget);
    expect(find.byKey(const ValueKey('push-tag-hd')), findsNothing);
    expect(find.byKey(const Key('push-category')), findsOneWidget);
    await tapInSheet(tester, find.text('重试'));
    await _settle(tester);
    expect(find.byKey(const ValueKey('push-tag-hd')), findsOneWidget);
    expect(find.textContaining('没读到分类与标签'), findsNothing);
  });

  testWidgets('撤销：连接条提示重新配对，点了回到配对页', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.runAsync(() => w.hosts.last.goAway('revoked'));
    await _settle(tester);
    expect(find.text('这台设备被撤销了，请重新配对'), findsOneWidget);
    await tester.tap(find.text('重新配对'));
    await _settle(tester);
    expect(find.text('配对 pt-tools'), findsOneWidget);
  });

  testWidgets('撤销以后种子页刷新：说明要重新配对，不显示原始异常、不给重试', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.tap(find.text('种子'));
    await _settle(tester);
    expect(find.text('Some.Movie.2026.1080p'), findsOneWidget);
    await tester.runAsync(() => w.hosts.last.goAway('revoked'));
    await _settle(tester);
    // 测试里定时刷新是一天一次，这里直接让种子列表重读
    ProviderScope.containerOf(tester.element(find.byType(PtToolsApp)))
        .invalidate(torrentsProvider);
    await _settle(tester);
    expect(find.textContaining('Exception occurred'), findsNothing);
    expect(find.textContaining('出错了'), findsNothing);
    expect(find.text('这台设备被撤销了，请重新配对'), findsNWidgets(2), reason: '连接条与页面里各一处');
    expect(find.text('重试'), findsNothing);
  });

  testWidgets('其他错误照旧：带「出错了」与重试', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.tap(find.text('种子'));
    await _settle(tester);
    w.failTorrents = true;
    ProviderScope.containerOf(tester.element(find.byType(PtToolsApp)))
        .invalidate(torrentsProvider);
    await _settle(tester);
    expect(find.text('出错了：下载器 qb 连不上'), findsOneWidget);
    expect(find.text('重试'), findsOneWidget);
  });

  testWidgets('配对成功但存不进安全存储：提示到网页上撤销这台设备', (tester) async {
    final w = await _pumpApp(
      tester,
      paired: false,
      mode: 'pairing',
      store: _BrokenStore(),
    );
    await _settle(tester);
    final link =
        'pttools://pair?v=1&h=$_hostId&k=${encodeKey(w.hostKey.publicKey)}'
        '&s=${encodeKey(Uint8List(32))}&r=wss://relay.example.com';
    await tester.enterText(find.byKey(const Key('pair-link')), link);
    await tester.enterText(find.byKey(const Key('pair-name')), '测试手机');
    await tester.tap(find.byKey(const Key('pair-submit')));
    await _settle(tester, 12);
    expect(find.byKey(const Key('pair-error')), findsOneWidget);
    expect(find.textContaining('撤销「测试手机」'), findsOneWidget);
    expect(find.textContaining('keystore 坏了'), findsOneWidget);
    expect(find.text('配对 pt-tools'), findsOneWidget, reason: '还在配对页');
  });

  testWidgets('AI 助手：更多里有入口，打开最近的会话，确认卡片点「确认执行」发确认', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    expect(find.byKey(const Key('more-assistant')), findsOneWidget);
    await tester.tap(find.byKey(const Key('more-assistant')));
    await _settle(tester);
    expect(find.text('暂停 abc'), findsOneWidget);
    expect(find.text('好的，暂停这个种子。'), findsOneWidget, reason: '回答按纯文本显示');
    expect(find.text('暂停种子：下载器 1，任务 abc'), findsOneWidget);
    expect(find.text('等你确认'), findsOneWidget);
    expect(find.text('等你确认上面的操作…'), findsOneWidget);
    await tester.tap(find.text('确认执行'));
    await _settle(tester);
    expect(w.requests, contains('POST /api/app/v1/assistant/confirmations/9'));
    expect(find.text('已确认'), findsOneWidget);
    expect(find.text('确认执行'), findsNothing);
    expect(
      w.requests.where((r) => r.contains('/assistant/conversations/7/events')),
      isNotEmpty,
      reason: '长轮询事件',
    );
  });

  testWidgets('AI 助手：只读设备看得到确认卡片，但没有确认按钮', (tester) async {
    await _pumpApp(tester, scopes: const ['app:read']);
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.byKey(const Key('more-assistant')));
    await _settle(tester);
    expect(find.text('暂停种子：下载器 1，任务 abc'), findsOneWidget);
    expect(find.text('确认执行'), findsNothing);
    expect(find.text('这台设备只能查询：改动类操作要在网页上确认。'), findsOneWidget);
  });

  testWidgets('AI 助手：要求重读时会话一时读不到，过一会儿再读并接着长轮询', (tester) async {
    final w = await _pumpApp(tester);
    w.eventsReset = 1;
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.byKey(const Key('more-assistant')));
    await _settle(tester);
    expect(find.text('主机在重启'), findsOneWidget, reason: '重读失败时显示原因');
    await tester.pump(const Duration(seconds: 3));
    await _settle(tester);
    expect(find.text('主机在重启'), findsNothing, reason: '再读成功以后错误消失');
    expect(find.text('暂停 abc'), findsOneWidget);
    const detail = 'GET /api/app/v1/assistant/conversations/7';
    expect(w.requests.where((r) => r == detail), hasLength(3));
    final polls = w.requests
        .where((r) => r.contains('/assistant/conversations/7/events'))
        .toList();
    expect(polls.length, greaterThanOrEqualTo(2), reason: '长轮询接着读');
    expect(polls.last, contains('after=100'), reason: '从重读到的 last_seq 接着读');
  });

  Future<void> openAssistant(WidgetTester tester) async {
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.byKey(const Key('more-assistant')));
    await _settle(tester);
  }

  testWidgets('AI 助手：主机没配语音输入时没有话筒', (tester) async {
    final rec = _FakeRecorder();
    await _pumpApp(tester, recorder: () => rec);
    await openAssistant(tester);
    expect(find.byKey(const Key('assistant-input')), findsOneWidget);
    expect(find.byKey(const Key('assistant-mic')), findsNothing);
  });

  testWidgets('AI 助手：点话筒开始录、再点停下，录音交给主机识别，文字接在输入框里，不自动发', (tester) async {
    final rec = _FakeRecorder();
    final w = await _pumpApp(tester, recorder: () => rec);
    w.voice = true;
    await openAssistant(tester);
    await tester.enterText(find.byKey(const Key('assistant-input')), '帮我');
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(rec.started, 1);
    expect(
      tester
          .widget<IconButton>(find.byKey(const Key('assistant-mic')))
          .isSelected,
      isTrue,
    );

    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(rec.stopped, 1);
    final host = w.hosts.last;
    final req = host.requests.lastWhere(
      (r) => r['path'] == '/api/app/v1/assistant/transcribe',
    );
    expect(req['method'], 'POST');
    expect(
      (req['headers'] as Map)['Content-Type'] ??
          (req['headers'] as Map)['content-type'],
      startsWith('audio/wav'),
    );
    expect(host.bodies[req['id']]!.toBytes(), rec.wav, reason: '发的就是录到的 WAV');
    expect(
      tester
          .widget<TextField>(find.byKey(const Key('assistant-input')))
          .controller!
          .text,
      '帮我 暂停所有下载',
    );
    expect(
      w.requests.where((r) => r.contains('/messages')),
      isEmpty,
      reason: '识别完不自动发',
    );
    expect(
      tester
          .widget<IconButton>(find.byKey(const Key('assistant-mic')))
          .isSelected,
      isFalse,
    );
  });

  testWidgets('AI 助手：没有麦克风权限时不录，写明去系统设置里允许', (tester) async {
    final rec = _FakeRecorder(permitted: false);
    final w = await _pumpApp(tester, recorder: () => rec);
    w.voice = true;
    await openAssistant(tester);
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(rec.started, 0);
    expect(find.textContaining('没有麦克风权限'), findsOneWidget);
  });

  testWidgets('AI 助手：识别出错写明原因，没听到说话也提示，话筒回到可用', (tester) async {
    final rec = _FakeRecorder();
    final w = await _pumpApp(tester, recorder: () => rec);
    w.voice = true;
    w.transcribeReply = const ApiReply(502, {
      'error': 'upstream',
      'message': '连不上 Voltip',
    });
    await openAssistant(tester);
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(find.textContaining('正在录音 0:00'), findsOneWidget);
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(find.textContaining('连不上 Voltip'), findsOneWidget);
    expect(
      tester
          .widget<IconButton>(find.byKey(const Key('assistant-mic')))
          .onPressed,
      isNotNull,
    );

    ScaffoldMessenger.of(tester.element(find.byType(AssistantPage)))
        .clearSnackBars();
    await _settle(tester);
    w.transcribeReply = null;
    w.transcript = '  ';
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(rec.started, 2);
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    expect(rec.stopped, 2);
    expect(find.text('没有听到说话'), findsOneWidget);
    expect(
      tester
          .widget<TextField>(find.byKey(const Key('assistant-input')))
          .controller!
          .text,
      isEmpty,
    );
  });

  testWidgets('AI 助手：录着音离开页面时丢掉录音、关掉录音机', (tester) async {
    final rec = _FakeRecorder();
    final w = await _pumpApp(tester, recorder: () => rec);
    w.voice = true;
    await openAssistant(tester);
    await tester.tap(find.byKey(const Key('assistant-mic')));
    await _settle(tester);
    GoRouter.of(tester.element(find.byType(AssistantPage))).go('/more');
    await _settle(tester);
    expect(rec.cancelled, 1);
    expect(rec.disposed, isTrue);
    expect(w.requests.where((r) => r.contains('/transcribe')), isEmpty);
  });

  testWidgets('AI 助手：离开页面时取消进行中的长轮询（主机收到 CANCEL）', (tester) async {
    final w = await _pumpApp(tester);
    w.holdEvents = Completer<void>();
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.byKey(const Key('more-assistant')));
    await _settle(tester);
    final host = w.hosts.last;
    final poll = host.requests.lastWhere(
      (r) =>
          (r['path'] as String).contains('/assistant/conversations/7/events'),
    );
    expect(host.cancelled, isNot(contains(poll['id'])), reason: '还在等');
    GoRouter.of(tester.element(find.byType(AssistantPage))).go('/more');
    await _settle(tester);
    expect(find.byType(AssistantPage), findsNothing);
    expect(host.cancelled, contains(poll['id']), reason: '关页面时取消长轮询');
    w.holdEvents!.complete();
  });

  testWidgets('AI 助手：发送中不能开新对话，回应回来以后落在原来的会话上', (tester) async {
    final w = await _pumpApp(tester);
    w.approved = true;
    w.holdSend = Completer<void>();
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    await tester.tap(find.byKey(const Key('more-assistant')));
    await _settle(tester);
    IconButton newChat() =>
        tester.widget<IconButton>(find.byKey(const Key('assistant-new')));
    expect(newChat().onPressed, isNotNull);
    await tester.enterText(find.byKey(const Key('assistant-input')), '再问一句');
    await tester.tap(find.byKey(const Key('assistant-send')));
    await _settle(tester);
    expect(
      w.requests,
      contains('POST /api/app/v1/assistant/conversations/7/messages'),
    );
    expect(newChat().onPressed, isNull, reason: '发送请求还没回来');
    w.holdSend!.complete();
    await _settle(tester);
    expect(find.text('再问一句'), findsOneWidget);
    expect(find.text('暂停 abc'), findsOneWidget, reason: '还是原来的会话');
  });

  testWidgets('AI 助手：冷启动直接打开这一页时等主机记录读出来再读会话', (tester) async {
    tester.platformDispatcher.defaultRouteNameTestValue = '/more/assistant';
    addTearDown(tester.platformDispatcher.clearDefaultRouteNameTestValue);
    final loaded = Completer<void>();
    await _pumpApp(tester, hostLoaded: loaded.future);
    await _settle(tester);
    expect(find.byType(AssistantPage), findsOneWidget);
    expect(find.textContaining('Null check'), findsNothing);
    loaded.complete();
    await _settle(tester);
    expect(find.text('暂停 abc'), findsOneWidget, reason: '主机记录读出来以后打开最近的会话');
  });

  testWidgets('AI 助手：主机没启用时更多里没有入口', (tester) async {
    final w = await _pumpApp(tester);
    w.assistantEnabled = false;
    await _settle(tester);
    await tester.tap(find.text('更多'));
    await _settle(tester);
    expect(find.byKey(const Key('more-assistant')), findsNothing);
  });

  /// 媒体 → 探索（默认看电影的热门：罐头不分电影剧集）
  Future<void> openExplore(WidgetTester tester) async {
    await tester.tap(find.text('媒体'));
    await _settle(tester);
    await tester.tap(find.text('探索'));
    await _settle(tester);
  }

  for (final (width, scale) in const [
    (320.0, 1.0),
    (390.0, 1.0),
    (390.0, 1.3),
    (390.0, 2.0),
    (600.0, 1.0),
    (900.0, 1.5),
  ]) {
    testWidgets('探索：$width 宽、字号 $scale 倍时卡片不溢出', (tester) async {
      await _pumpApp(tester);
      tester.view.physicalSize = Size(width * 3, 2532);
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await _settle(tester);
      await openExplore(tester);
      // 溢出时 Flutter 报 RenderFlex overflowed，测试就失败
      expect(find.text('短名'), findsOneWidget);
      expect(find.text('已订阅'), findsOneWidget);
      expect(find.widgetWithText(FilledButton, '订阅'), findsNWidgets(2));
      // 同一行的卡片一样高：「已订阅」与同一行那张的「订阅」都在卡片底部，底边对齐
      final pill = find.ancestor(
        of: find.text('已订阅'),
        matching: find.byType(StatusPill),
      );
      expect(
        tester.getBottomLeft(pill).dy,
        moreOrLessEquals(
          tester
              .getBottomLeft(find.widgetWithText(FilledButton, '订阅').first)
              .dy,
          epsilon: 0.5,
        ),
      );
    });
  }

  testWidgets('探索：网页上删掉订阅以后，下拉刷新或离开再回来就更新', (tester) async {
    final w = await _pumpApp(tester);
    await _settle(tester);
    await openExplore(tester);
    expect(find.text('已订阅'), findsOneWidget);

    w.exploreSubscribed = false;
    final before = w.requests.where((r) => r.contains('/explore')).length;
    await tester.fling(find.text('短名'), const Offset(0, 400), 1200);
    await tester.pump();
    await _settle(tester, 12);
    expect(
      w.requests.where((r) => r.contains('/explore')).length,
      greaterThan(before),
      reason: '下拉刷新重新取了探索',
    );
    expect(find.text('已订阅'), findsNothing);
    expect(find.widgetWithText(FilledButton, '订阅'), findsNWidgets(3));

    // 去了别的页再回来：重新取一次
    w.exploreSubscribed = true;
    await tester.tap(find.text('概览'));
    await _settle(tester);
    await tester.tap(find.text('媒体'));
    await _settle(tester);
    expect(find.text('已订阅'), findsOneWidget);
  });

  /// 媒体 → 媒体库
  Future<void> openLibrary(WidgetTester tester) async {
    await tester.tap(find.text('媒体'));
    await _settle(tester);
    await tester.tap(find.text('媒体库'));
    await _settle(tester);
  }

  /// 这个库的内容请求了第几页（带不带关键字）
  bool askedPage(_World w, int lib, int page, {String? q}) =>
      w.requests.any((r) {
        if (!r.startsWith('GET /api/app/v1/media/libraries/$lib/items')) {
          return false;
        }
        final qp = Uri.parse(r.substring(4)).queryParameters;
        return qp['page'] == '$page' && qp['q'] == q;
      });

  testWidgets('媒体库：主机没有 media_library 时只有三个标签', (tester) async {
    await _pumpApp(tester);
    await _settle(tester);
    await tester.tap(find.text('媒体'));
    await _settle(tester);
    expect(find.text('媒体库'), findsNothing);
    expect(find.text('最近入库'), findsOneWidget);
  });

  testWidgets('媒体库：第二个标签；只列启用的库，默认第一个；剧集写集数与集号', (tester) async {
    final w = await _pumpApp(tester, mediaLibrary: true);
    await _settle(tester);
    await tester.tap(find.text('媒体'));
    await _settle(tester);
    final x = [
      '订阅',
      '媒体库',
      '最近入库',
      '探索',
    ].map((t) => tester.getCenter(find.widgetWithText(Tab, t)).dx).toList();
    expect(x, orderedEquals([...x]..sort()), reason: '订阅、媒体库、最近入库、探索');
    await tester.tap(find.text('媒体库'));
    await _settle(tester);
    expect(find.byKey(const Key('library-chip-2')), findsOneWidget);
    expect(find.byKey(const Key('library-chip-3')), findsOneWidget);
    expect(find.byKey(const Key('library-chip-5')), findsOneWidget);
    expect(
      find.byKey(const Key('library-chip-4')),
      findsNothing,
      reason: '停用的库不列',
    );
    expect(find.text('旧电影'), findsNothing);
    expect(askedPage(w, 2, 1), isTrue, reason: '默认第一个启用的库');
    expect(find.text('最后生还者 S01'), findsOneWidget);
    expect(find.textContaining('4 集 · E01–E03, E05'), findsOneWidget);
  });

  testWidgets('媒体库：滑到底取下一页；搜索带关键字从第 1 页取；空库写明', (tester) async {
    final w = await _pumpApp(tester, mediaLibrary: true);
    await _settle(tester);
    await openLibrary(tester);
    await tester.tap(find.byKey(const Key('library-chip-3')));
    await _settle(tester);
    expect(askedPage(w, 3, 1), isTrue);
    expect(find.text('电影 1'), findsOneWidget);
    expect(
      find.textContaining('2 个文件'),
      findsOneWidget,
      reason: '电影多于一个文件时写文件数',
    );
    expect(askedPage(w, 3, 2), isFalse, reason: '还没滑到底');

    final list = find.byKey(const ValueKey<(int, String?)>((3, null)));
    for (var i = 0; i < 8 && find.text('电影 35').evaluate().isEmpty; i++) {
      await tester.drag(list, const Offset(0, -1500));
      await _settle(tester, 4);
    }
    expect(askedPage(w, 3, 2), isTrue, reason: '滑到底取第 2 页');
    expect(find.text('电影 35'), findsOneWidget, reason: '第 2 页接在后面');
    expect(askedPage(w, 3, 3), isFalse, reason: '取完了不再要');

    await tester.enterText(
      find.descendant(
        of: find.byKey(const Key('library-search')),
        matching: find.byType(TextField),
      ),
      '电影 3',
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await _settle(tester);
    expect(askedPage(w, 3, 1, q: '电影 3'), isTrue, reason: '带关键字，从第 1 页取');
    // 搜索框里也是「电影 3」：只看列表里的
    expect(find.widgetWithText(ListTile, '电影 3'), findsOneWidget);
    expect(find.widgetWithText(ListTile, '电影 30'), findsOneWidget);
    expect(find.text('电影 1'), findsNothing, reason: '列表换成了搜索结果');

    await tester.tap(find.byKey(const Key('library-chip-5')));
    await _settle(tester);
    expect(find.text('没有找到'), findsOneWidget, reason: '换库以后关键字还在');
    await tester.tap(
      find.descendant(
        of: find.byKey(const Key('library-search')),
        matching: find.byType(IconButton),
      ),
    );
    await _settle(tester);
    expect(find.text('这个库里没有整理进来的内容'), findsOneWidget);
  });

  testWidgets('媒体库：翻页期间库里有了新的，下一页不重复列出前面的，总数按最后一页的算', (tester) async {
    final w = await _pumpApp(tester, mediaLibrary: true);
    await _settle(tester);
    await openLibrary(tester);
    await tester.tap(find.byKey(const Key('library-chip-3')));
    await _settle(tester);
    expect(askedPage(w, 3, 1), isTrue);
    // 取完第 1 页（电影 1–30，共 35 部）以后最前面新入库了一部：第 2 页从「电影 30」开始，总数 36
    w.movieShift = 1;
    final list = find.byKey(const ValueKey<(int, String?)>((3, null)));
    for (var i = 0; i < 8 && find.text('电影 35').evaluate().isEmpty; i++) {
      await tester.drag(list, const Offset(0, -1500));
      await _settle(tester, 4);
    }
    expect(askedPage(w, 3, 2), isTrue);
    expect(find.text('电影 35'), findsOneWidget);
    expect(find.text('电影 30'), findsOneWidget, reason: '第 2 页里又有的「电影 30」不再列一遍');
    expect(askedPage(w, 3, 3), isTrue, reason: '第 2 页说一共 36 部、列出了 35 部：接着取');
  });

  testWidgets('媒体库：下拉刷新从第 1 页重新取，换成新的结果', (tester) async {
    final w = await _pumpApp(tester, mediaLibrary: true);
    await _settle(tester);
    await openLibrary(tester);
    expect(find.text('最后生还者 S01'), findsOneWidget);
    final before = w.requests
        .where((r) => r.contains('/libraries/2/items'))
        .length;
    w.tvTitle = '最后生还者（新）';
    await tester.fling(find.text('最后生还者 S01'), const Offset(0, 400), 1200);
    await tester.pump();
    await _settle(tester, 12);
    expect(
      w.requests.where((r) => r.contains('/libraries/2/items')).length,
      greaterThan(before),
    );
    expect(askedPage(w, 2, 1), isTrue);
    expect(find.text('最后生还者（新） S01'), findsOneWidget);
    expect(find.text('最后生还者 S01'), findsNothing, reason: '旧的结果换掉了');
  });

  testWidgets('媒体库：换了库以后，旧库晚回来的结果不盖掉新的', (tester) async {
    final w = await _pumpApp(tester, mediaLibrary: true);
    w.holdLibrary[2] = Completer<void>();
    await _settle(tester);
    await openLibrary(tester);
    expect(find.text('最后生还者 S01'), findsNothing, reason: '剧集库还没回');
    await tester.tap(find.byKey(const Key('library-chip-3')));
    await _settle(tester);
    expect(find.text('电影 1'), findsOneWidget);
    w.holdLibrary.remove(2)!.complete();
    await _settle(tester);
    expect(find.text('电影 1'), findsOneWidget, reason: '还是电影库');
    expect(find.text('最后生还者 S01'), findsNothing);
  });

  for (final (on, group, res, line) in const [
    (true, 'HHWEB', '1080p', '版本锁 HHWEB 1080p'),
    (true, '', '2160p', '版本锁 2160p'),
    (true, '', '', '版本锁（按第一个下载的版本定）'),
    (false, 'HHWEB', '1080p', null),
  ]) {
    testWidgets('订阅详情：版本锁 $on「$group $res」', (tester) async {
      final w = await _pumpApp(tester);
      w
        ..lockOn = on
        ..lockGroup = group
        ..lockRes = res;
      await _settle(tester);
      ProviderScope.containerOf(tester.element(find.byType(PtToolsApp)))
          .read(routerProvider)
          .go('/media/subscriptions/5');
      await _settle(tester);
      expect(find.text('现在就出发'), findsWidgets);
      if (line == null) {
        expect(find.textContaining('版本锁'), findsNothing);
      } else {
        expect(find.text(line), findsOneWidget);
      }
    });
  }

  testWidgets('配对页：链接不对时说明原因', (tester) async {
    await _pumpApp(tester, paired: false);
    await _settle(tester);
    expect(find.text('配对 pt-tools'), findsOneWidget);
    await tester.enterText(
      find.byKey(const Key('pair-link')),
      'https://example.com/not-a-link',
    );
    await tester.tap(find.byKey(const Key('pair-submit')));
    await tester.pump();
    expect(find.byKey(const Key('pair-error')), findsOneWidget);
    expect(find.textContaining('链接不对'), findsOneWidget);
  });
}

/// 假录音机：记下开始、停下、取消几次；停下时回固定的一段 WAV。
class _FakeRecorder implements VoiceRecorder {
  _FakeRecorder({this.permitted = true});
  final bool permitted;
  final wav = wavFromPcm16(
    Uint8List.fromList(List.filled(640, 7)),
    voiceSampleRate,
  );
  int started = 0, stopped = 0, cancelled = 0;
  bool disposed = false;

  @override
  Future<bool> hasPermission() async => permitted;

  @override
  Future<void> start() async => started++;

  @override
  Future<Uint8List> stop() async {
    stopped++;
    return wav;
  }

  @override
  Future<void> cancel() async => cancelled++;

  @override
  Future<void> dispose() async => disposed = true;
}
