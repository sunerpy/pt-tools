// 全局状态：配对过的主机、连接、App API 客户端与各页面的数据。
import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:ptt_api/api.dart';
import 'package:url_launcher/url_launcher.dart';

import '../remote/connection.dart';
import '../remote/host_record.dart';
import 'brush_periods.dart';
import 'sorting.dart';
import 'storage.dart';

/// App 的名字与版本（握手时告诉主机）。
const appClientName = 'pt-tools-app/1.0.0';

/// App 认得的 App API 兼容级别（主机的 remote_api_level 不是它时提示升级）。
const supportedApiLevel = 1;

final hostStoreProvider = Provider<HostStore>((ref) => SecureHostStore());

/// 在系统浏览器里打开一个链接，打开了返回 true（测试里换成记录参数的假实现）。
typedef UrlOpener = Future<bool> Function(Uri uri);

final urlOpenerProvider = Provider<UrlOpener>(
  (ref) =>
      (uri) => launchUrl(uri, mode: LaunchMode.externalApplication),
);

/// 连接用的通道（测试里换成内存的；null 时用 WebSocket）。
final channelFactoryProvider = Provider<ChannelFactory?>((ref) => null);

/// 配对过的主机，没有时为 null。
final hostProvider = AsyncNotifierProvider<HostNotifier, HostRecord?>(
  HostNotifier.new,
);

class HostNotifier extends AsyncNotifier<HostRecord?> {
  @override
  Future<HostRecord?> build() => ref.read(hostStoreProvider).load();

  /// 配对成功：存下来。
  Future<void> paired(HostRecord host) async {
    await ref.read(hostStoreProvider).save(host);
    state = AsyncData(host);
  }

  /// 忘掉这台主机（之后要重新配对）。
  Future<void> forget() async {
    await ref.read(hostStoreProvider).clear();
    state = const AsyncData(null);
  }
}

/// App 在前台（PtToolsApp 的 AppLifecycleListener 更新）。v1 只在前台保持连接。
final foregroundProvider = NotifierProvider<Foreground, bool>(Foreground.new);

class Foreground extends Notifier<bool> {
  @override
  bool build() => true;

  void set(bool foreground) => state = foreground;
}

/// 到这台主机的连接（没有配对时为 null）。前台时连着；到了后台断开，包括后台才读完主机记录或配对完成时新建的连接。
final connectionProvider = Provider<HostConnection?>((ref) {
  final host = ref.watch(hostProvider.select((v) => v.value));
  if (host == null) return null;
  final c = HostConnection(
    host,
    clientName: appClientName,
    channel: ref.read(channelFactoryProvider),
  );
  ref.onDispose(c.dispose);
  ref.listen(foregroundProvider, (_, fg) => fg ? c.start() : c.stop());
  if (ref.read(foregroundProvider)) {
    c.start();
  } else {
    c.stop();
  }
  return c;
});

/// 连接状态。
final connectionStatusProvider = StreamProvider<ConnectionStatus>((ref) {
  final c = ref.watch(connectionProvider);
  if (c == null) return Stream.value(const ConnectionStatus(LinkState.offline));
  return Stream.multi((ctl) {
    ctl.add(c.status);
    final sub = c.statuses.listen(ctl.add);
    ctl.onCancel = sub.cancel;
  });
});

/// 每连上一次加一：依赖它的数据在重连（例如权限改了）以后重新读。
final onlineEpochProvider = NotifierProvider<OnlineEpoch, int>(OnlineEpoch.new);

class OnlineEpoch extends Notifier<int> {
  @override
  int build() {
    ref.listen(connectionStatusProvider, (prev, next) {
      final was = prev?.value?.state == LinkState.online;
      if (!was && next.value?.state == LinkState.online) state++;
    });
    return 0;
  }
}

/// App API 客户端（经隧道；没有配对时为 null）。
final apiProvider = Provider<AppApi?>((ref) {
  final c = ref.watch(connectionProvider);
  if (c == null) return null;
  final client = ApiClient(basePath: 'https://pt-tools/api/app/v1')
    ..client = c.client;
  return AppApi(client);
});

AppApi requireApi(Ref ref) =>
    ref.watch(apiProvider) ?? (throw StateError('还没有配对'));

T _need<T>(T? v) => v ?? (throw const FormatException('回应是空的'));

/// 版本、兼容级别与这台设备的权限。
final metaProvider = FutureProvider<AppMeta>((ref) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).getMeta());
});

/// 这台设备能不能做写操作（权限以主机现在说的为准）。
final canWriteProvider = Provider<bool>((ref) {
  final meta = ref.watch(metaProvider).value;
  if (meta != null) return meta.principal.scopes.contains('app:write');
  return ref.watch(hostProvider).value?.canWrite ?? false;
});

/// AI 助手的状态；主机的版本没有这个功能时为 null（App API 的 features 里没有 assistant）。
final assistantStatusProvider = FutureProvider.autoDispose<AppAssistantStatus?>(
  (ref) async {
    ref.watch(onlineEpochProvider);
    final meta = await ref.watch(metaProvider.future);
    if (!meta.features.contains('assistant')) return null;
    return requireApi(ref).getAssistantStatus();
  },
);

final overviewProvider = FutureProvider.autoDispose<AppOverview>((ref) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).getOverview());
});

final downloadersProvider = FutureProvider.autoDispose<AppDownloaderList>((
  ref,
) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).listDownloaders());
});

/// 各台下载器正在做种的个数与体积（概览的「下载器做种」）；主机的版本没有这个接口时为 null
/// （App API 的 features 里没有 downloader_seeding）。要读每台下载器的整个种子列表，所以不跟着定时刷新。
final downloaderSeedingProvider =
    FutureProvider.autoDispose<AppDownloaderSeedingList?>((ref) async {
      ref.watch(onlineEpochProvider);
      final meta = await ref.watch(metaProvider.future);
      if (!meta.features.contains('downloader_seeding')) return null;
      return _need(await requireApi(ref).listDownloaderSeeding());
    });

/// 分享率保护的状态（概览的提示卡）；主机的版本没有这个功能时为 null（App API 的 features 里没有 ratio_guard）。
final ratioGuardProvider = FutureProvider.autoDispose<AppGuardStatus?>((
  ref,
) async {
  ref.watch(onlineEpochProvider);
  final meta = await ref.watch(metaProvider.future);
  if (!meta.features.contains('ratio_guard')) return null;
  return _need(await requireApi(ref).getRatioGuard());
});

final sitesProvider = FutureProvider.autoDispose<AppSiteList>((ref) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).listSites());
});

/// 种子列表的筛选与排序（主机按 [sort] 排好再分页）。
class TorrentQuery {
  const TorrentQuery({this.state, this.q, this.sort = defaultTorrentSort});
  final String? state;
  final String? q;
  final SortChoice sort;
  @override
  bool operator ==(Object other) =>
      other is TorrentQuery &&
      other.state == state &&
      other.q == q &&
      other.sort == sort;
  @override
  int get hashCode => Object.hash(state, q, sort);
}

final torrentsProvider = FutureProvider.autoDispose
    .family<AppTorrentPage, TorrentQuery>((ref, query) async {
      ref.watch(onlineEpochProvider);
      return _need(
        await requireApi(ref).listTorrents(
          state: query.state,
          q: query.q,
          sort: query.sort.field,
          order: query.sort.order,
          pageSize: 200,
        ),
      );
    });

final tasksProvider = FutureProvider.autoDispose<AppTaskPage>((ref) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).listTasks(pageSize: 100));
});

final brushTasksProvider = FutureProvider.autoDispose<List<AppBrushTask>>((
  ref,
) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).listBrushTasks());
});

/// 刷流页的统计周期：这次运行里一直记着（换页回来还是同一个），默认按日。
final brushPeriodProvider = NotifierProvider<BrushPeriodChoice, BrushPeriod>(
  BrushPeriodChoice.new,
);

class BrushPeriodChoice extends Notifier<BrushPeriod> {
  @override
  BrushPeriod build() => BrushPeriod.day;

  void set(BrushPeriod p) => state = p;
}

/// 按周期分段的刷流收益（主机 features 里有 brush_stats 时才有这个接口）。
final brushStatsProvider = FutureProvider.autoDispose
    .family<AppBrushStats, BrushPeriod>((ref, p) async {
      ref.watch(onlineEpochProvider);
      return _need(
        await requireApi(ref)
            .getBrushStats(granularity: p.api, periods: p.periods),
      );
    });

final subscriptionsProvider = FutureProvider.autoDispose<List<AppSubscription>>(
  (ref) async {
    ref.watch(onlineEpochProvider);
    return _need(await requireApi(ref).listSubscriptions());
  },
);

final subscriptionProvider = FutureProvider.autoDispose
    .family<AppSubscriptionDetail, int>((ref, id) async {
      ref.watch(onlineEpochProvider);
      return _need(await requireApi(ref).getSubscription(id));
    });

final mediaHistoryProvider = FutureProvider.autoDispose<AppMediaHistoryPage>((
  ref,
) async {
  ref.watch(onlineEpochProvider);
  return _need(await requireApi(ref).listMediaHistory(pageSize: 50));
});

/// 启用着的媒体库（媒体库页选库用）。
final mediaLibrariesProvider =
    FutureProvider.autoDispose<List<AppMediaLibrary>>((ref) async {
      ref.watch(onlineEpochProvider);
      final list = _need(await requireApi(ref).listMediaLibraries());
      return list.where((l) => l.enabled).toList();
    });

/// 媒体库页每次取几项。
const libraryPageSize = 30;

/// 媒体库内容的一页：哪个库、按什么片名搜、第几页。
class LibraryItemsQuery {
  const LibraryItemsQuery(this.libraryId, {this.q, this.page = 1});
  final int libraryId;
  final String? q;
  final int page;

  @override
  bool operator ==(Object other) =>
      other is LibraryItemsQuery &&
      other.libraryId == libraryId &&
      other.q == q &&
      other.page == page;

  @override
  int get hashCode => Object.hash(libraryId, q, page);
}

/// 媒体库内容的一页。按库、关键字与页分开缓存：换了库或关键字，旧的请求回来也只落在旧的那一份上，不会盖掉新的结果。
final libraryItemsProvider = FutureProvider.autoDispose
    .family<AppMediaLibraryItemPage, LibraryItemsQuery>((ref, query) async {
      ref.watch(onlineEpochProvider);
      return _need(
        await requireApi(ref).listMediaLibraryItems(
          query.libraryId,
          q: query.q,
          page: query.page,
          pageSize: libraryPageSize,
        ),
      );
    });

/// 探索的条件。
class ExploreQuery {
  const ExploreQuery(this.kind, {this.list = 'trending', this.q});
  final String kind;
  final String list;
  final String? q;
  @override
  bool operator ==(Object other) =>
      other is ExploreQuery &&
      other.kind == kind &&
      other.list == list &&
      other.q == q;
  @override
  int get hashCode => Object.hash(kind, list, q);
}

final exploreProvider = FutureProvider.autoDispose
    .family<AppExplorePage, ExploreQuery>((ref, query) async {
      ref.watch(onlineEpochProvider);
      return _need(
        await requireApi(ref).explore(query.kind, list: query.list, q: query.q),
      );
    });

/// 便于测试替换的定时刷新间隔。
final refreshIntervalProvider = Provider<Duration>(
  (ref) => const Duration(seconds: 5),
);

/// 每隔一段时间触发一次（种子列表、下载器速度用）；App 在后台（连接停了）时不触发。
final tickerProvider = StreamProvider.autoDispose<int>((ref) {
  final every = ref.watch(refreshIntervalProvider);
  final conn = ref.watch(connectionProvider);
  var n = 0;
  return Stream<void>.periodic(every)
      .where((_) => !(conn?.paused ?? false))
      .map((_) => ++n);
});
