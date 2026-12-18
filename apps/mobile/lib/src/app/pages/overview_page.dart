import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:ptt_api/api.dart';

import '../../../l10n/app_localizations.dart';
import '../format.dart';
import '../icons.dart';
import '../providers.dart';
import '../theme.dart';
import '../widgets/common.dart';

/// 概览：分享率保护已触发的站点（有的时候放在最上面，可以恢复）、已启用站点的合计（上传、计费下载、分享率、魔力、做种、站内信）、
/// 今天的增量、下载器的速度，以及每台下载器正在做种的个数与体积（主机有这个接口时）。
///
/// 站点报的下载量是计费口径（按免费、折扣折算以后计入分享率），不是实际传输量；App API 没有实际传输量。
class OverviewPage extends ConsumerWidget {
  const OverviewPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = S.of(context);
    final ov = ref.watch(overviewProvider);
    final meta = ref.watch(metaProvider).value;
    return Scaffold(
      appBar: AppBar(
        title: Text(s.navOverview),
        actions: [
          if (meta != null)
            Padding(
              padding: const EdgeInsets.only(right: 16),
              child: Center(
                // 大字号时版本号最多占四成宽，放不下就省略，不把顶栏挤出界
                child: ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: MediaQuery.sizeOf(context).width * 0.4,
                  ),
                  child: Text(
                    s.hostVersion(meta.version),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.labelMedium,
                  ),
                ),
              ),
            ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(downloadersProvider);
          ref.invalidate(downloaderSeedingProvider);
          ref.invalidate(ratioGuardProvider);
          try {
            ref.invalidate(overviewProvider);
            await ref.read(overviewProvider.future);
          } on Object {
            // 页面显示错误
          }
        },
        child: AsyncBody<AppOverview>(
          value: ov,
          onRetry: () => ref.invalidate(overviewProvider),
          data: (o) => ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
            children: [
              if (meta != null && meta.remoteApiLevel != supportedApiLevel)
                Card(
                  color: Theme.of(context).colorScheme.errorContainer,
                  child: Padding(
                    padding: const EdgeInsets.all(12),
                    child: Text(
                      s.apiLevelMismatch(
                        meta.remoteApiLevel,
                        supportedApiLevel,
                      ),
                    ),
                  ),
                ),
              const _RatioGuard(),
              _Totals(o.totals),
              const SizedBox(height: 16),
              _Today(o.today),
              const _Downloaders(),
              const _DownloaderSeeding(),
              if (o.updatedAt > 0) ...[
                const SizedBox(height: 12),
                Text(
                  s.updatedAt(formatTime(o.updatedAt)),
                  style: Theme.of(context).textTheme.bodySmall,
                  textAlign: TextAlign.center,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Totals extends StatelessWidget {
  const _Totals(this.t);
  final AppTotals t;

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final pt = context.pt;
    final tiles = [
      MetricTile(
        label: s.kpiUploaded,
        value: formatBytes(t.uploaded),
        color: pt.ok,
        icon: PtGlyph.arrowUp,
      ),
      MetricTile(
        label: s.kpiDownloaded,
        value: formatBytes(t.downloaded),
        color: pt.info,
        icon: PtGlyph.arrowDown,
      ),
      MetricTile(
        label: s.kpiRatio,
        value: formatRatio(t.ratio),
        color: pt.violet,
        icon: PtGlyph.scale,
      ),
      MetricTile(
        label: s.kpiBonus,
        value: formatNumber(t.bonus),
        color: pt.warn,
        icon: PtGlyph.star,
        note: t.bonusPerHour > 0
            ? s.perHour(formatNumber(t.bonusPerHour))
            : null,
      ),
      MetricTile(
        label: s.kpiSeeding,
        value: '${t.seeding}',
        color: pt.pink,
        icon: PtGlyph.cloudUp,
        note: formatBytes(t.seedingSize),
      ),
      MetricTile(
        label: s.kpiUnread,
        value: '${t.unreadMessages}',
        color: t.unreadMessages > 0 ? pt.danger : pt.subtle,
        icon: PtGlyph.mail,
        note: s.siteCount(t.siteCount),
      ),
    ];
    return LayoutBuilder(
      builder: (context, c) {
        final cols = c.maxWidth >= 600 ? 3 : 2;
        const gap = 10.0;
        final w = (c.maxWidth - gap * (cols - 1)) / cols;
        return Wrap(
          spacing: gap,
          runSpacing: gap,
          children: [for (final tile in tiles) SizedBox(width: w, child: tile)],
        );
      },
    );
  }
}

class _Today extends StatelessWidget {
  const _Today(this.d);
  final AppDelta d;

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final t = Theme.of(context);
    final sites = [...d.sites]
      ..sort((a, b) => b.uploaded.compareTo(a.uploaded));
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(s.todayTitle, style: t.textTheme.titleMedium),
            const SizedBox(height: 8),
            if (d.error != null && d.error!.isNotEmpty)
              Text(
                s.todayError(d.error!),
                style: TextStyle(color: t.colorScheme.error),
              )
            else
              Row(
                children: [
                  Expanded(
                    child: _Delta(
                      icon: PtGlyph.arrowUp,
                      color: context.pt.ok,
                      text: formatBytes(d.uploaded),
                    ),
                  ),
                  Expanded(
                    child: _Delta(
                      icon: PtGlyph.arrowDown,
                      color: context.pt.info,
                      text: formatBytes(d.downloaded),
                    ),
                  ),
                  Expanded(
                    child: _Delta(
                      icon: PtGlyph.star,
                      color: context.pt.warn,
                      text: '+${formatNumber(d.bonus)}',
                    ),
                  ),
                ],
              ),
            if (sites.isNotEmpty) ...[
              const Divider(height: 20),
              Text(s.todayBySite, style: t.textTheme.labelLarge),
              for (final x in sites.take(8))
                ListTile(
                  dense: true,
                  contentPadding: EdgeInsets.zero,
                  leading: SiteIcon(x.site, size: 24),
                  title: Text(x.site),
                  trailing: Text(
                    '↑${formatBytes(x.uploaded)}  ↓${formatBytes(x.downloaded)}',
                    style: t.textTheme.bodySmall,
                  ),
                ),
            ],
            // 上面的 ↓ 都是计费下载量，增量来自每日快照，快照只存这个口径
            if (d.error == null || d.error!.isEmpty) ...[
              const SizedBox(height: 8),
              Text(s.todayBilledNote, style: t.textTheme.bodySmall),
            ],
          ],
        ),
      ),
    );
  }
}

class _Delta extends StatelessWidget {
  const _Delta({required this.icon, required this.color, required this.text});
  final PtGlyph icon;
  final Color color;
  final String text;

  @override
  Widget build(BuildContext context) => Row(
    children: [
      PtIcon(icon, size: 16, weight: 2, color: color),
      const SizedBox(width: 4),
      Flexible(
        child: Text(
          text,
          style: Theme.of(context).textTheme.titleSmall,
          overflow: TextOverflow.ellipsis,
        ),
      ),
    ],
  );
}

class _Downloaders extends ConsumerWidget {
  const _Downloaders();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = S.of(context);
    final t = Theme.of(context);
    final list =
        ref.watch(downloadersProvider).value?.items ?? const <AppDownloader>[];
    if (list.isEmpty) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(top: 16),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(s.downloadersTitle, style: t.textTheme.titleMedium),
              for (final d in list)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  dense: true,
                  leading: PtIcon(
                    d.reachable ? PtGlyph.server : PtGlyph.serverOff,
                    size: 20,
                    color: d.reachable
                        ? t.colorScheme.onSurfaceVariant
                        : t.colorScheme.error,
                  ),
                  title: Text(d.name),
                  subtitle: Text(
                    d.reachable
                        ? s.freeSpace(formatBytes(d.freeSpace))
                        : s.downloaderUnreachable,
                  ),
                  trailing: Text(
                    '↑${formatSpeed(d.uploadSpeed)}\n↓${formatSpeed(d.downloadSpeed)}',
                    textAlign: TextAlign.right,
                    style: t.textTheme.bodySmall,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// 下载器做种：每台下载器现在正在做种的个数与体积，和上面「做种」里各站上报的对着看。
/// 主机的版本没有这个接口、还在读或者没有启用的下载器时不占位置；读取失败时写一句，能重试。
class _DownloaderSeeding extends ConsumerWidget {
  const _DownloaderSeeding();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = S.of(context);
    final t = Theme.of(context);
    final value = ref.watch(downloaderSeedingProvider);
    if (value.hasError && !value.hasValue) {
      return Padding(
        padding: const EdgeInsets.only(top: 16),
        child: Card(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 8, 8),
            child: Row(
              children: [
                Expanded(child: Text(s.seedingFailed)),
                TextButton(
                  onPressed: () => ref.invalidate(downloaderSeedingProvider),
                  child: Text(s.retry),
                ),
              ],
            ),
          ),
        ),
      );
    }
    final data = value.value;
    if (data == null || data.items.isEmpty) return const SizedBox.shrink();
    final strong = t.textTheme.bodyMedium?.copyWith(
      fontWeight: FontWeight.w600,
    );
    return Padding(
      padding: const EdgeInsets.only(top: 16),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // 字号大、屏幕窄时合计换到下一行，不挤出界
              Wrap(
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                spacing: 12,
                children: [
                  Text(s.seedingTitle, style: t.textTheme.titleMedium),
                  Text(
                    s.seedingCountSize(
                      data.totalSeedingCount,
                      formatBytes(data.totalSeedingSize),
                    ),
                    style: t.textTheme.labelLarge,
                  ),
                ],
              ),
              for (final d in data.items)
                Padding(
                  padding: const EdgeInsets.only(top: 12),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      PtIcon(
                        d.reachable ? PtGlyph.server : PtGlyph.serverOff,
                        size: 20,
                        color: d.reachable
                            ? t.colorScheme.onSurfaceVariant
                            : t.colorScheme.error,
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Wrap(
                              alignment: WrapAlignment.spaceBetween,
                              spacing: 12,
                              children: [
                                Text(d.name, style: t.textTheme.bodyMedium),
                                Text(
                                  d.reachable
                                      ? s.seedingCountSize(
                                          d.seedingCount,
                                          formatBytes(d.seedingSize),
                                        )
                                      : s.downloaderUnreachable,
                                  style: d.reachable
                                      ? strong
                                      : strong?.copyWith(
                                          color: t.colorScheme.error,
                                        ),
                                ),
                              ],
                            ),
                            // 下载完了没在做种的；连不上时是原因（可能很长，只留两行，完整的在「下载器」页）
                            if (!d.reachable &&
                                d.error != null &&
                                d.error!.isNotEmpty)
                              Text(
                                d.error!,
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                                style: t.textTheme.bodySmall,
                              )
                            else if (d.reachable && d.idleCount > 0)
                              Text(
                                s.seedingIdle(
                                  d.idleCount,
                                  formatBytes(d.idleSize),
                                ),
                                style: t.textTheme.bodySmall,
                              ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              const SizedBox(height: 12),
              Text(s.seedingNote, style: t.textTheme.bodySmall),
            ],
          ),
        ),
      ),
    );
  }
}

/// 分享率保护已触发的站点：站点、信号、触发时间、原因与保护暂停的种子数，能写的设备可以恢复（先确认，可选同时开始暂停的种子）。
/// 没有站点触发、主机的版本没有这个功能时不占位置；读取失败时写一句，能重试。
class _RatioGuard extends ConsumerWidget {
  const _RatioGuard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final s = S.of(context);
    final t = Theme.of(context);
    final value = ref.watch(ratioGuardProvider);
    if (value.hasError && !value.hasValue) {
      return Padding(
        padding: const EdgeInsets.only(bottom: 16),
        child: Card(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 8, 8),
            child: Row(
              children: [
                Expanded(child: Text(s.guardFailed)),
                TextButton(
                  onPressed: () => ref.invalidate(ratioGuardProvider),
                  child: Text(s.retry),
                ),
              ],
            ),
          ),
        ),
      );
    }
    final tripped = [
      for (final x in value.value?.sites ?? const <AppGuardSite>[])
        if (x.state == AppGuardSiteStateEnum.tripped) x,
    ];
    if (tripped.isEmpty) return const SizedBox.shrink();
    final canWrite = ref.watch(canWriteProvider);
    final danger = context.pt.danger;
    final dark = t.brightness == Brightness.dark;
    final surface = t.colorScheme.surface;
    final muted = t.textTheme.bodySmall?.copyWith(
      color: t.colorScheme.onSurfaceVariant,
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: DecoratedBox(
        key: const ValueKey('ratio-guard-card'),
        decoration: BoxDecoration(
          color: tint(danger, surface, dark ? 0.08 : 0.05),
          border: Border.all(color: tint(danger, surface, dark ? 0.28 : 0.22)),
          borderRadius: BorderRadius.circular(cardRadius),
        ),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    width: 26,
                    height: 26,
                    decoration: BoxDecoration(
                      color: tint(danger, surface, dark ? 0.2 : 0.12),
                      borderRadius: BorderRadius.circular(8),
                    ),
                    alignment: Alignment.center,
                    child: PtIcon(
                      PtGlyph.shield,
                      size: 15,
                      weight: 2,
                      color: danger,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(s.guardTitle, style: t.textTheme.titleMedium),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              Text(s.guardIntro, style: muted),
              for (final site in tripped)
                Padding(
                  padding: const EdgeInsets.only(top: 12),
                  child: _GuardSiteTile(site: site, canWrite: canWrite),
                ),
              if (!canWrite) ...[
                const SizedBox(height: 10),
                Text(s.guardReadOnly, style: muted),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// 信号的名字：认得的用本地化的，别的用主机给的中文名。
String _guardSignal(S s, AppGuardSite site) => switch (site.signal) {
  AppGuardSiteSignalEnum.billable => s.guardSignalBillable,
  AppGuardSiteSignalEnum.ratioDrop => s.guardSignalRatioDrop,
  _ => site.signalLabel ?? '',
};

class _GuardSiteTile extends ConsumerStatefulWidget {
  const _GuardSiteTile({required this.site, required this.canWrite});
  final AppGuardSite site;
  final bool canWrite;

  @override
  ConsumerState<_GuardSiteTile> createState() => _GuardSiteTileState();
}

class _GuardSiteTileState extends ConsumerState<_GuardSiteTile> {
  bool _busy = false;

  /// 保护暂停着的与还在暂停中的种子：恢复时一起处理。
  int get _held => widget.site.paused + widget.site.pausePending;

  Future<void> _resume() async {
    final s = S.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final site = widget.site;
    final resumeTorrents = await showDialog<bool>(
      context: context,
      builder: (_) => _GuardResumeDialog(name: site.name, held: _held),
    );
    if (resumeTorrents == null || !mounted) return;
    setState(() => _busy = true);
    try {
      final r = await ref
          .read(apiProvider)!
          .resumeRatioGuard(
            site.site,
            appGuardResume: AppGuardResume(resumeTorrents: resumeTorrents),
          );
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            r != null && r.message.isNotEmpty ? r.message : s.guardResumed,
          ),
        ),
      );
    } on Object catch (e) {
      messenger.showSnackBar(
        SnackBar(content: Text(s.errorPrefix(describeError(e, s)))),
      );
    }
    if (!mounted) return;
    setState(() => _busy = false);
    // 恢复了的站点从卡片上去掉；没触发（409，可能已在别处恢复）时同样重新读
    ref.invalidate(ratioGuardProvider);
  }

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final t = Theme.of(context);
    final site = widget.site;
    final muted = t.textTheme.bodySmall?.copyWith(
      color: t.colorScheme.onSurfaceVariant,
    );
    final at = site.trippedAt;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SiteIcon(site.site, size: 24),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                site.name,
                style: t.textTheme.bodyMedium?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              Text(
                at != null && at > 0
                    ? s.guardTrippedAt(_guardSignal(s, site), formatTime(at))
                    : _guardSignal(s, site),
                style: t.textTheme.bodySmall?.copyWith(
                  color: context.pt.danger,
                ),
              ),
              if (site.reason != null && site.reason!.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 2),
                  child: Text(
                    site.reason!,
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: muted,
                  ),
                ),
              if (_held > 0)
                Padding(
                  padding: const EdgeInsets.only(top: 2),
                  child: Text(s.guardPaused(_held), style: muted),
                ),
              if (widget.canWrite)
                Align(
                  alignment: AlignmentDirectional.centerEnd,
                  child: Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: FilledButton.tonal(
                      key: ValueKey('guard-resume-${site.site}'),
                      onPressed: _busy ? null : _resume,
                      child: _busy
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Text(s.guardResume),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

/// 恢复前的确认：返回是否同时开始保护暂停的种子，取消时返回 null。没有暂停的种子时不显示这个选项（按 true 发）。
class _GuardResumeDialog extends StatefulWidget {
  const _GuardResumeDialog({required this.name, required this.held});
  final String name;
  final int held;

  @override
  State<_GuardResumeDialog> createState() => _GuardResumeDialogState();
}

class _GuardResumeDialogState extends State<_GuardResumeDialog> {
  bool _resumeTorrents = true;

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final muted = Theme.of(context).textTheme.bodySmall
        ?.copyWith(color: Theme.of(context).colorScheme.onSurfaceVariant);
    return AlertDialog(
      title: Text(s.guardResumeTitle(widget.name)),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(s.guardResumeBody(widget.name)),
            if (widget.held > 0) ...[
              const SizedBox(height: 8),
              CheckboxListTile(
                key: const ValueKey('guard-resume-torrents'),
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
                value: _resumeTorrents,
                onChanged: (v) => setState(() => _resumeTorrents = v ?? true),
                title: Text(s.guardResumeTorrents(widget.held)),
                subtitle: Text(s.guardResumeKeepNote, style: muted),
              ),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context),
          child: Text(s.cancel),
        ),
        FilledButton(
          key: const ValueKey('guard-resume-confirm'),
          onPressed: () => Navigator.pop(context, _resumeTorrents),
          child: Text(s.guardResume),
        ),
      ],
    );
  }
}
