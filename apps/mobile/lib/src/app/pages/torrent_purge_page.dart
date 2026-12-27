import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:ptt_api/api.dart';

import '../../../l10n/app_localizations.dart';
import '../format.dart';
import '../icons.dart';
import '../providers.dart';
import '../theme.dart';
import '../widgets/common.dart';

/// 彻底删除一个种子：先在主机上查找它的其他硬链接与用着同一份文件的辅种（每 2 秒看一次进度），列出要删的种子、
/// 只用着一部分（不删）的种子、库里的文件、其他位置的链接与看不到的链接；受保护的种子逐个勾「仍然删除」，下载过它的订阅默认暂停；
/// 找完、而且没有做不了的原因（有下载器读不到等）才能点「彻底删除」，删完写每一步、腾出了多少与没腾出来的文件。
/// 返回 true 表示删过（种子页要刷新）。
class TorrentPurgePage extends ConsumerStatefulWidget {
  const TorrentPurgePage({
    super.key,
    required this.downloaderId,
    required this.taskId,
    required this.title,
  });

  final int downloaderId;
  final String taskId;
  final String title;

  @override
  ConsumerState<TorrentPurgePage> createState() => _TorrentPurgePageState();
}

/// 查找进度多久看一次
const purgePollInterval = Duration(seconds: 2);

String _key(AppPurgeTorrent t) => '${t.downloaderId}|${t.hash.toLowerCase()}';

/// 随勾选重算，种子行、链接清单和确认按钮共用。旧主机不提供组号时只判断单个任务。
class _PurgeSelection {
  _PurgeSelection(this.scan, Set<String> force) {
    final choices = [scan.torrent, ...scan.related];
    for (final t in choices) {
      if (t.present && (t.deletable || force.contains(_key(t)))) {
        tasks.add(_key(t));
        if (!t.deletable) {
          confirmed.add(
            AppPurgeKey(downloaderId: t.downloaderId, hash: t.hash),
          );
        }
      }
    }
    for (final t in [...choices, ...scan.partial]) {
      if (t.present) verified.add(_key(t));
    }
    final all = [...choices, ...scan.partial, ...scan.unknown];
    // 只有同组每个任务都要删数据，才能删共用的下载路径。
    final heldGroups = <int>{};
    for (final t in all) {
      if (!tasks.contains(_key(t)) || (t.keepData?.isNotEmpty ?? false)) {
        if ((t.dataGroup ?? 0) > 0) heldGroups.add(t.dataGroup!);
      } else {
        data.add(_key(t));
      }
    }
    for (final t in all) {
      if (heldGroups.contains(t.dataGroup)) data.remove(_key(t));
      if (t.usesLibraryPath == true && !data.contains(_key(t))) {
        conflicts.add(t.name.isEmpty ? t.hash : t.name);
      }
    }
  }

  final AppPurgeScan scan;
  final verified = <String>{};
  final tasks = <String>{};
  final data = <String>{};
  final confirmed = <AppPurgeKey>[];
  final conflicts = <String>[];

  bool get done => scan.status == AppPurgeScanStatusEnum.done;
  bool get canRun => done && scan.unreachable.isEmpty && conflicts.isEmpty;

  bool _missing(AppPurgeExtra x, Set<String> keys) => x.usedBy.any(
    (by) => !keys.contains('${by.downloaderId}|${by.hash.toLowerCase()}'),
  );

  bool held(AppPurgeExtra x) => _missing(x, data);
  bool unverified(AppPurgeExtra x) => _missing(x, verified);

  String extraLabel(S s, AppPurgeExtra x) {
    final path = '${x.root}/${x.name}';
    if (unverified(x)) return s.purgeExtraUnverified(path);
    return held(x) ? s.purgeExtraHeld(path) : path;
  }
}

class _TorrentPurgePageState extends ConsumerState<TorrentPurgePage> {
  AppPurgeScan? _scan;
  Object? _error;
  AppPurgeResult? _result;
  Timer? _timer;
  bool _polling = false;
  bool _running = false;
  bool _pause = true;
  bool _deleted = false;

  /// 写在最上面的提醒（查找以后变了、重新查找了）
  String? _notice;

  /// 勾了「仍然删除」的受保护种子（下载器编号|hash）
  final _force = <String>{};

  @override
  void initState() {
    super.initState();
    _start();
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _start() async {
    _timer?.cancel();
    setState(() {
      _scan = null;
      _error = null;
      _force.clear();
    });
    try {
      final s = await ref
          .read(apiProvider)!
          .torrentPurgeScan(
            AppPurgeScanRequest(
              downloaderId: widget.downloaderId,
              taskId: widget.taskId,
            ),
          );
      if (!mounted) return;
      setState(() => _scan = s);
      if (!_finished(s)) {
        _timer = Timer.periodic(purgePollInterval, (_) => _refresh());
      }
    } on Object catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  bool _finished(AppPurgeScan? s) =>
      s == null ||
      s.status == AppPurgeScanStatusEnum.done ||
      s.status == AppPurgeScanStatusEnum.failed;

  Future<void> _refresh() async {
    final id = _scan?.id;
    if (_polling || id == null) return;
    _polling = true;
    try {
      final s = await ref.read(apiProvider)!.torrentPurgeScanGet(id);
      if (!mounted) return;
      setState(() => _scan = s);
      if (_finished(s)) _timer?.cancel();
    } on Object catch (e) {
      _timer?.cancel();
      if (mounted) setState(() => _error = e);
    } finally {
      _polling = false;
    }
  }

  Future<void> _run() async {
    final scan = _scan;
    if (scan == null || _running || _error != null) return;
    final selection = _PurgeSelection(scan, _force);
    if (!selection.canRun) return;
    final s = S.of(context);
    final messenger = ScaffoldMessenger.of(context);
    setState(() {
      _running = true;
      _notice = null;
    });
    try {
      final res = await ref
          .read(apiProvider)!
          .torrentPurge(
            AppPurgeRequest(
              scanId: scan.id,
              confirmProtected: selection.confirmed,
              subscription: _pause
                  ? AppPurgeRequestSubscriptionEnum.pause
                  : AppPurgeRequestSubscriptionEnum.keep,
            ),
          );
      if (!mounted) return;
      setState(() {
        _result = res;
        _deleted = true;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      if (e.code == 409 || e.code == 404) {
        // 查找以后种子或库里的文件变了、查找结果过期了：重新查找，提醒写在最上面（不用 SnackBar：会挡住底部的按钮）
        setState(
          () => _notice = e.code == 409 ? s.purgeStale : s.purgeGoneScan,
        );
        unawaited(_start());
      } else {
        messenger.showSnackBar(
          SnackBar(content: Text(s.errorPrefix(describeError(e, s)))),
        );
      }
    } on Object catch (e) {
      messenger.showSnackBar(
        SnackBar(content: Text(s.errorPrefix(describeError(e, s)))),
      );
    } finally {
      if (mounted) setState(() => _running = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final result = _result;
    final scan = _scan;
    final selection = scan == null ? null : _PurgeSelection(scan, _force);
    return PopScope(
      canPop: !_running,
      onPopInvokedWithResult: (didPop, _) {},
      child: Scaffold(
        appBar: AppBar(
          title: Text(s.purgeTitle),
          leading: BackButton(
            onPressed: _running ? null : () => Navigator.pop(context, _deleted),
          ),
        ),
        body: SafeArea(
          child: result != null
              ? _ResultView(result: result)
              : _error != null && _scan == null
              ? _ErrorView(error: _error!, onRetry: _start)
              : selection == null
              ? const Center(child: CircularProgressIndicator())
              : _preview(context, selection),
        ),
        bottomNavigationBar: SafeArea(
          minimum: const EdgeInsets.fromLTRB(16, 8, 16, 12),
          child: result != null
              ? FilledButton(
                  key: const ValueKey('purge-close'),
                  onPressed: () => Navigator.pop(context, true),
                  child: Text(s.purgeClose),
                )
              : FilledButton(
                  key: const ValueKey('purge-run'),
                  style: FilledButton.styleFrom(
                    backgroundColor: Theme.of(context).colorScheme.error,
                    foregroundColor: Theme.of(context).colorScheme.onError,
                  ),
                  onPressed:
                      selection?.canRun == true && _error == null && !_running
                      ? _run
                      : null,
                  child: _running
                      ? const SizedBox.square(
                          dimension: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Text(s.purgeRun),
                ),
        ),
      ),
    );
  }

  Widget _preview(BuildContext context, _PurgeSelection selection) {
    final scan = selection.scan;
    final s = S.of(context);
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final warn = theme.textTheme.bodySmall?.copyWith(color: context.pt.warn);
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        if (_notice != null)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Text(
              _notice!,
              key: const ValueKey('purge-notice'),
              style: warn,
            ),
          ),
        Text(
          widget.title,
          style: theme.textTheme.titleSmall,
          maxLines: 3,
          overflow: TextOverflow.ellipsis,
        ),
        const SizedBox(height: 16),
        _Header(s.purgeSectionTorrents),
        if (selection.done && selection.conflicts.isNotEmpty)
          Text(
            s.purgeConflict(selection.conflicts.join('、')),
            key: const ValueKey('purge-library-conflict'),
            style: warn,
          ),
        _torrentRow(context, selection, scan.torrent, related: false),
        for (final t in scan.related)
          _torrentRow(context, selection, t, related: true),
        for (final t in scan.partial) _partialRow(context, t),
        const SizedBox(height: 16),
        _Header(s.purgeSectionFiles),
        if (scan.files.isEmpty)
          Text(s.purgeNoFiles, style: muted)
        else
          for (final f in scan.files)
            Padding(
              key: ValueKey('purge-file-${f.id}'),
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(f.name),
                  Text(
                    [
                      if (f.library_ != null && f.library_!.isNotEmpty)
                        f.library_!,
                      if (f.episode > 0)
                        'S${f.season.toString().padLeft(2, '0')}E${f.episode.toString().padLeft(2, '0')}',
                      formatBytes(f.size),
                    ].join(' · '),
                    style: muted,
                  ),
                  if (!f.deletable)
                    Text(
                      s.purgeFileKept(f.note ?? ''),
                      key: ValueKey('purge-file-kept-${f.id}'),
                      style: warn,
                    ),
                ],
              ),
            ),
        const SizedBox(height: 16),
        _Header(s.purgeSectionExtras),
        ..._extras(context, selection, muted, warn),
        if (scan.subscriptions.isNotEmpty) ...[
          const SizedBox(height: 16),
          _Header(s.purgeSectionSubs),
          SwitchListTile(
            key: const ValueKey('purge-pause'),
            contentPadding: EdgeInsets.zero,
            value: _pause,
            onChanged: (v) => setState(() => _pause = v),
            title: Text(s.purgePauseSubs),
            subtitle: Text(
              '${scan.subscriptions.map((x) => x.title).join('、')}\n${s.purgePauseSubsDesc}',
            ),
          ),
        ],
      ],
    );
  }

  List<Widget> _extras(
    BuildContext context,
    _PurgeSelection selection,
    TextStyle? muted,
    TextStyle? warn,
  ) {
    final scan = selection.scan;
    final s = S.of(context);
    if (scan.status == AppPurgeScanStatusEnum.failed || _error != null) {
      return [
        Text(
          s.purgeScanFailed(
            scan.error ?? (_error == null ? '' : describeError(_error!, s)),
          ),
          key: const ValueKey('purge-scan-failed'),
          style: warn,
        ),
        Align(
          alignment: Alignment.centerLeft,
          child: TextButton(onPressed: _start, child: Text(s.purgeRescan)),
        ),
      ];
    }
    if (!selection.done) {
      return [
        Row(
          key: const ValueKey('purge-progress'),
          children: [
            const SizedBox.square(
              dimension: 14,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                scan.status == AppPurgeScanStatusEnum.queued
                    ? s.purgeQueued
                    : s.purgeScanning(scan.scanned),
                style: muted,
              ),
            ),
          ],
        ),
      ];
    }
    return [
      if (scan.unreachable.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(bottom: 6),
          child: Text(
            s.purgeBlocked(scan.unreachable.join('；')),
            key: const ValueKey('purge-blocked'),
            style: warn,
          ),
        ),
      Text(_extrasLine(s, selection), key: const ValueKey('purge-extras')),
      for (final x in scan.extras)
        Padding(
          padding: const EdgeInsets.only(top: 4),
          child: Text(selection.extraLabel(s, x), style: muted),
        ),
      if (scan.kept.isNotEmpty)
        _Note(
          s.purgeKept(
            scan.kept.length,
            scan.kept.map((k) => k.label).toSet().join('、'),
          ),
          warn,
          key: const ValueKey('purge-kept'),
        ),
      if (scan.unseen > 0)
        _Note(
          s.purgeUnseen(scan.unseenFiles, scan.unseen),
          warn,
          key: const ValueKey('purge-unseen'),
        ),
      if (scan.unsupported) _Note(s.purgeUnsupported, warn),
      if (scan.incomplete) _Note(s.purgeIncomplete, warn),
      if (scan.unknown.isNotEmpty)
        _Note(
          s.purgeUnknown(
            scan.unknown
                .map(
                  (u) =>
                      '${u.name.isEmpty ? u.hash : u.name}'
                      '${u.why == null || u.why!.isEmpty ? '' : '：${u.why}'}',
                )
                .join('、'),
          ),
          warn,
          key: const ValueKey('purge-unknown'),
        ),
      for (final n in scan.notes) _Note(n, muted),
    ];
  }

  /// 找到的其他位置的链接里有多少能随本次选择一起删除。
  String _extrasLine(S s, _PurgeSelection selection) {
    final scan = selection.scan;
    final n = scan.extras.length;
    if (n == 0) return s.purgeNoExtras;
    final size = formatBytes(scan.extraBytes);
    final kept = scan.extras.where(selection.held).length;
    if (kept < n && !selection.canRun) return s.purgeExtrasBlocked(n, size);
    if (kept == 0) return s.purgeExtrasFound(n, size);
    if (scan.extras.any(selection.unverified)) {
      return kept == n
          ? s.purgeExtrasKept(n, size)
          : s.purgeExtrasKeptSome(n, size, n - kept, kept);
    }
    return kept == n
        ? s.purgeExtrasAllHeld(n, size)
        : s.purgeExtrasSome(n, size, n - kept, kept);
  }

  /// 只用着一部分、还有别的文件的种子：不删，写明另外还有几个文件
  Widget _partialRow(BuildContext context, AppPurgeTorrent t) {
    final s = S.of(context);
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    return Padding(
      key: ValueKey('purge-partial-${_key(t)}'),
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            s.purgePartial(t.name.isEmpty ? t.hash : t.name),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
          Text(
            [
              if (t.downloader.isNotEmpty) t.downloader,
              if (t.files.isNotEmpty) s.purgeUses(t.files.join('、')),
            ].join(' · '),
            style: muted,
          ),
          Text(
            s.purgePartialDesc(t.other ?? 0, formatBytes(t.otherBytes ?? 0)),
            style: theme.textTheme.bodySmall?.copyWith(color: context.pt.warn),
          ),
        ],
      ),
    );
  }

  Widget _torrentRow(
    BuildContext context,
    _PurgeSelection selection,
    AppPurgeTorrent t, {
    required bool related,
  }) {
    final s = S.of(context);
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final name = t.name.isEmpty ? t.hash : t.name;
    final sub = <Widget>[
      Text(
        [
          if (t.downloader.isNotEmpty) t.downloader,
          if (related && t.files.isNotEmpty) s.purgeUses(t.files.join('、')),
        ].join(' · '),
        style: muted,
      ),
      if (selection.done && t.present && selection.scan.unreachable.isEmpty)
        if (!selection.tasks.contains(_key(t)))
          Text(s.purgeStay, style: muted)
        else if (!selection.data.contains(_key(t)))
          Text(
            t.keepData?.isNotEmpty == true
                ? s.purgeKeepData(t.keepData!)
                : s.purgeShared,
            key: ValueKey('purge-keep-${_key(t)}'),
            style: theme.textTheme.bodySmall?.copyWith(color: context.pt.warn),
          )
        else if (selection.canRun)
          Text(s.purgeDeleteData, style: muted),
      if (!t.present)
        Text(s.purgeGone, style: muted)
      else if (!t.deletable)
        Row(
          children: [
            PtIcon(PtGlyph.shield, size: 12, color: context.pt.warn),
            const SizedBox(width: 4),
            Expanded(
              child: Text(
                s.purgeProtected(t.why ?? ''),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: context.pt.warn,
                ),
              ),
            ),
          ],
        ),
    ];
    return Padding(
      key: ValueKey('purge-torrent-${_key(t)}'),
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  related ? s.purgeRelated(name) : name,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
                ...sub,
              ],
            ),
          ),
          if (t.present && !t.deletable)
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Checkbox(
                  key: ValueKey('purge-force-${_key(t)}'),
                  value: _force.contains(_key(t)),
                  onChanged: _running
                      ? null
                      : (v) => setState(() {
                          if (v ?? false) {
                            _force.add(_key(t));
                          } else {
                            _force.remove(_key(t));
                          }
                        }),
                ),
                Text(s.purgeForce, style: theme.textTheme.bodySmall),
              ],
            ),
        ],
      ),
    );
  }
}

class _Header extends StatelessWidget {
  const _Header(this.text);
  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Text(
        text,
        style: theme.textTheme.labelMedium?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}

class _Note extends StatelessWidget {
  const _Note(this.text, this.style, {super.key});
  final String text;
  final TextStyle? style;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 6),
    child: Text(text, style: style),
  );
}

class _ErrorView extends StatelessWidget {
  const _ErrorView({required this.error, required this.onRetry});
  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              s.errorPrefix(describeError(error, s)),
              key: const ValueKey('purge-error'),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 12),
            OutlinedButton(onPressed: onRetry, child: Text(s.retry)),
          ],
        ),
      ),
    );
  }
}

class _ResultView extends StatelessWidget {
  const _ResultView({required this.result});
  final AppPurgeResult result;

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final warn = theme.textTheme.bodySmall?.copyWith(color: context.pt.warn);
    // 有意不删的链接（还有种子在用等）不算没做成，也不算做了的步数
    final skipped = result.extraSteps
        .where((x) => !x.ok && (x.skipped ?? false))
        .length;
    final failed =
        result.failed +
        result.extraSteps.where((x) => !x.ok && !(x.skipped ?? false)).length;
    final total = result.steps.length + result.extraSteps.length - skipped;
    String kind(AppPurgeStepKindEnum k) => switch (k) {
      AppPurgeStepKindEnum.subscription => s.purgeStepSubscription,
      AppPurgeStepKindEnum.torrent => s.purgeStepTorrent,
      AppPurgeStepKindEnum.file => s.purgeStepFile,
      _ => s.purgeStepLinks,
    };
    Widget step(
      bool ok,
      String label,
      String target,
      String message, {
      bool skipped = false,
    }) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          PtIcon(
            ok
                ? PtGlyph.checkCircle
                : skipped
                ? PtGlyph.shield
                : PtGlyph.errorCircle,
            size: 16,
            color: ok
                ? context.pt.ok
                : skipped
                ? theme.colorScheme.onSurfaceVariant
                : context.pt.danger,
          ),
          const SizedBox(width: 8),
          SizedBox(width: 52, child: Text(label, style: muted)),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(target),
                Text(
                  message,
                  style: ok || skipped
                      ? muted
                      : muted?.copyWith(color: context.pt.danger),
                ),
              ],
            ),
          ),
        ],
      ),
    );
    return ListView(
      key: const ValueKey('purge-result'),
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        Text(
          failed > 0
              ? s.purgeDoneSome(failed)
              : skipped > 0
              ? s.purgeDoneSkipped(total, skipped)
              : s.purgeDoneAll(total),
          key: const ValueKey('purge-result-title'),
          style: theme.textTheme.titleSmall,
        ),
        const SizedBox(height: 4),
        Text(
          result.freedBytes > 0
              ? s.purgeFreed(formatBytes(result.freedBytes))
              : s.purgeNotFreed,
          key: const ValueKey('purge-freed'),
        ),
        for (final l in result.left)
          if (l.remaining > 0)
            _Note(s.purgeLeftRemaining(l.name, l.remaining), warn)
          else if ((l.missing ?? 0) > 0)
            _Note(s.purgeLeftUnseen(l.name, l.missing!), warn),
        if (result.unsupported) _Note(s.purgeUnsupported, warn),
        if (result.incomplete) _Note(s.purgeIncomplete, warn),
        const SizedBox(height: 12),
        for (final st in result.steps)
          step(st.ok, kind(st.kind), st.target, st.message),
        for (final x in result.extraSteps)
          step(
            x.ok,
            s.purgeStepLinks,
            '${x.root}/${x.name}',
            x.message,
            skipped: x.skipped ?? false,
          ),
      ],
    );
  }
}
