// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Chinese (`zh`).
class SZh extends S {
  SZh([String locale = 'zh']) : super(locale);

  @override
  String get mobileNoBaseline => '此周期暂无可比较的快照';

  @override
  String get mobileEditor => '编辑';

  @override
  String get mobileAdd => '新增';

  @override
  String get mobileUpgrade => '此功能需要升级主机，请先更新 pt-tools';

  @override
  String get mobileDiscard => '放弃修改';

  @override
  String get mobileDiscardBody => '还有未保存的修改，要离开吗？';

  @override
  String get mobileKeep => '继续编辑';

  @override
  String get mobileUnsupported => '此功能仅支持 Android';

  @override
  String get mobileSaved => '图片已保存';

  @override
  String get mobileShare => '分享统计海报';

  @override
  String get mobilePeriod => '统计周期';

  @override
  String get mobileWeek => '本周';

  @override
  String get mobileMonth => '本月';

  @override
  String get mobileRuns => '运行记录';

  @override
  String get brushRunRunning => '进行中';

  @override
  String get brushRunOk => '成功';

  @override
  String get brushRunPartial => '部分失败';

  @override
  String get brushRunFailed => '失败';

  @override
  String get brushRunInterrupted => '没跑完';

  @override
  String get brushStepList => '列表';

  @override
  String get brushStepReject => '不符合';

  @override
  String get brushStepAdd => '加入';

  @override
  String get brushStepRemove => '删除';

  @override
  String get brushStepGone => '已不在';

  @override
  String get brushStepSkip => '跳过';

  @override
  String get brushStepStop => '停下';

  @override
  String get brushStepError => '出错';

  @override
  String get brushStepInfo => '说明';

  @override
  String get brushStepPause => '暂停';

  @override
  String get brushStepResume => '恢复';

  @override
  String get mobileEnable => '启用';

  @override
  String get mobileDisable => '停用';

  @override
  String get mobileDeleteBrush => '删除这个刷流任务？';

  @override
  String get mobileSkipped => '跳过此集';

  @override
  String get mobileUnlock => '解锁版本';

  @override
  String get mobileRestore => '恢复追更';

  @override
  String get mobileRefresh => '刷新数据';

  @override
  String get appTitle => 'pt-tools';

  @override
  String get retry => '重试';

  @override
  String get cancel => '取消';

  @override
  String get paste => '粘贴';

  @override
  String get actions => '操作';

  @override
  String get empty => '没有内容';

  @override
  String errorPrefix(String message) {
    return '出错了：$message';
  }

  @override
  String get navOverview => '概览';

  @override
  String get navTorrents => '种子';

  @override
  String get navSearch => '搜索';

  @override
  String get navMedia => '媒体';

  @override
  String get navMore => '更多';

  @override
  String get connConnecting => '正在连接…';

  @override
  String get connOnline => '已连上';

  @override
  String connFailed(String message) {
    return '连不上：$message';
  }

  @override
  String get connRevoked => '这台设备被撤销了，请重新配对';

  @override
  String get connKeyRotated => '主机的密钥换了，请重新配对';

  @override
  String get connDisabled => '主机关掉了远程访问';

  @override
  String get connOffline => '未连接';

  @override
  String get repair => '重新配对';

  @override
  String get viaDirect => '直连';

  @override
  String get viaRelay => 'relay';

  @override
  String get pairTitle => '配对 pt-tools';

  @override
  String get pairIntro => '在 pt-tools 网页上打开「系统 → 远程访问 → 添加设备」，扫二维码，或者把链接粘贴到下面。';

  @override
  String get pairScan => '扫码';

  @override
  String get pairLinkLabel => '配对链接';

  @override
  String get pairNameLabel => '设备名';

  @override
  String get pairNameDefault => '我的手机';

  @override
  String get pairButton => '配对';

  @override
  String get pairWorking => '正在配对…';

  @override
  String pairInvalidLink(String message) {
    return '链接不对：$message';
  }

  @override
  String get pairUpgrade => '这个配对链接要更新版本的 App';

  @override
  String pairSaveFailed(String error, String name) {
    return '主机已经记下了这台设备，但存进手机的安全存储时出错（$error）：请在网页上撤销「$name」，再重新配对。';
  }

  @override
  String get pairPrivacy =>
      '连接是端到端加密的：经 relay 时 relay 只转发，看不到内容。这台设备的私钥只存在手机上。';

  @override
  String get scanTitle => '扫描配对二维码';

  @override
  String get scanUnavailable => '这台设备不能扫码，请返回粘贴链接';

  @override
  String hostVersion(String version) {
    return 'pt-tools $version';
  }

  @override
  String apiLevelMismatch(int level, int supported) {
    return '主机的 App API 级别是 $level，这个 App 认得 $supported，请升级';
  }

  @override
  String get kpiUploaded => '上传';

  @override
  String get kpiDownloaded => '下载（计费）';

  @override
  String get kpiRatio => '分享率';

  @override
  String get kpiBonus => '魔力';

  @override
  String perHour(String value) {
    return '每小时 $value';
  }

  @override
  String get kpiSeeding => '做种';

  @override
  String get kpiUnread => '站内信未读';

  @override
  String siteCount(int count) {
    return '$count 个站点';
  }

  @override
  String get todayTitle => '今天';

  @override
  String todayError(String message) {
    return '今天的增量算不出来：$message';
  }

  @override
  String get todayBySite => '各站点';

  @override
  String get todayBilledNote => '↓ 是站点计费的下载量（按优惠折算，计入分享率），不是实际传输量；每日快照只存这个口径';

  @override
  String billedDownloaded(String size) {
    return '↓$size（计费）';
  }

  @override
  String get downloadersTitle => '下载器';

  @override
  String get downloaderUnreachable => '连不上';

  @override
  String freeSpace(String size) {
    return '剩余 $size';
  }

  @override
  String get seedingTitle => '下载器做种';

  @override
  String seedingCountSize(int count, String size) {
    return '$count 个 · $size';
  }

  @override
  String seedingIdle(int count, String size) {
    return '另有 $count 个下载完了没在做种（$size）';
  }

  @override
  String get seedingFailed => '没取到下载器的做种情况';

  @override
  String get seedingNote =>
      '只算状态是做种的种子。辅种和原种子共用一份数据，这里各算一次（站点上报的做种体积也是这样算的），所以合计比硬盘上实际占用的多。';

  @override
  String get guardTitle => '分享率保护已触发';

  @override
  String get guardIntro => '下面的站点已停止新增下载，在下载的种子已暂停。确认计费下载增加的原因后再恢复。';

  @override
  String get guardSignalBillable => '计费下载异常';

  @override
  String get guardSignalRatioDrop => '分享率异常下降';

  @override
  String guardTrippedAt(String signal, String time) {
    return '$signal · $time 触发';
  }

  @override
  String guardPaused(int count) {
    return '保护暂停的种子：$count 个';
  }

  @override
  String get guardResume => '恢复';

  @override
  String guardResumeTitle(String site) {
    return '恢复 $site 的分享率保护？';
  }

  @override
  String guardResumeBody(String site) {
    return '恢复以后，$site 的刷流、RSS、等免费、订阅和手动推送可以重新新增下载，检测从恢复时重新计算。请先确认计费下载增加的原因。';
  }

  @override
  String guardResumeTorrents(int count) {
    return '同时开始保护暂停的 $count 个种子';
  }

  @override
  String get guardResumeKeepNote => '不勾选时这些种子保持暂停，保护不再管它们。';

  @override
  String get guardReadOnly => '这台设备只读，不能恢复。请在网页的「全局设置 → 分享率保护」里恢复。';

  @override
  String get guardFailed => '读取分享率保护的状态失败';

  @override
  String get guardResumed => '已恢复';

  @override
  String updatedAt(String time) {
    return '站点数据更新于 $time';
  }

  @override
  String get torrentsAll => '全部';

  @override
  String get stateDownloading => '下载中';

  @override
  String get stateSeeding => '做种中';

  @override
  String get statePaused => '已暂停';

  @override
  String get stateStopped => '已停止';

  @override
  String get stateQueued => '排队中';

  @override
  String get stateChecking => '校验中';

  @override
  String get stateError => '出错';

  @override
  String get searchTorrentsHint => '按标题筛选';

  @override
  String get noTorrents => '下载器里没有种子';

  @override
  String get actionPause => '暂停';

  @override
  String get actionResume => '继续';

  @override
  String get actionDelete => '删除';

  @override
  String get deleteTitle => '删除这个种子？';

  @override
  String get deleteWithFiles => '连同已下载的数据一起删除';

  @override
  String actionDone(int ok, int failed) {
    return '成功 $ok 个，失败 $failed 个';
  }

  @override
  String torrentFailures(int count) {
    return '有 $count 个下载器没有读到，列表不完整';
  }

  @override
  String etaLabel(String eta) {
    return '剩余 $eta';
  }

  @override
  String get searchHint => '搜索站点上的种子';

  @override
  String get searchIntro => '输入关键字，在所有启用的站点上一起搜';

  @override
  String get searchFreeOnly => '只看免费';

  @override
  String get searchNoResults => '没有找到';

  @override
  String searchSites(int count, int ms) {
    return '$count 个站点 · $ms ms';
  }

  @override
  String searchErrors(int count) {
    return '$count 个站点出错';
  }

  @override
  String get pushTitle => '推送到下载器';

  @override
  String get pushDefault => '默认下载器';

  @override
  String pushOk(String downloader) {
    return '已推送到 $downloader';
  }

  @override
  String get pushSkipped => '下载器里已经有这个种子';

  @override
  String pushBlocked(String message) {
    return '没有推送：$message';
  }

  @override
  String get pushDownloader => '下载器';

  @override
  String get pushSavePath => '保存目录';

  @override
  String get pushSavePathHint => '留空用下载器的默认目录';

  @override
  String get pushPathDefault => '下载器默认';

  @override
  String pushDirsFailed(String message) {
    return '没读到预设目录：$message';
  }

  @override
  String get pushCategory => '分类';

  @override
  String get pushCategoryHint => '不填就不设分类';

  @override
  String get pushNoCategory => 'Transmission 没有分类，可以用标签归类';

  @override
  String get pushTags => '标签';

  @override
  String get pushTagsHint => '新标签，多个用逗号隔开';

  @override
  String get pushTagAdd => '加上这些标签';

  @override
  String get pushLabelsLoading => '正在读取下载器里的分类与标签…';

  @override
  String pushLabelsFailed(String message) {
    return '没读到分类与标签：$message';
  }

  @override
  String get pushSubmit => '推送';

  @override
  String get sortTitle => '排序';

  @override
  String get sortDescending => '降序';

  @override
  String get sortAscending => '升序';

  @override
  String get sortDefaultOrder => '默认顺序';

  @override
  String get sortAddedAt => '添加时间';

  @override
  String get sortCompletedAt => '完成时间';

  @override
  String get sortName => '标题';

  @override
  String get sortSize => '体积';

  @override
  String get sortProgress => '进度';

  @override
  String get sortRatio => '分享率';

  @override
  String get sortUploadSpeed => '上传速度';

  @override
  String get sortDownloadSpeed => '下载速度';

  @override
  String get sortEta => '剩余时间';

  @override
  String get sortSeeds => '做种数';

  @override
  String get sortState => '状态';

  @override
  String get sortUploadedAt => '发布时间';

  @override
  String get sortLeechers => '下载数';

  @override
  String get sortSnatched => '完成数';

  @override
  String get defaultBadge => '默认';

  @override
  String get free => '免费';

  @override
  String get hr => 'H&R';

  @override
  String get tabSubscriptions => '订阅';

  @override
  String get tabHistory => '最近入库';

  @override
  String get tabExplore => '探索';

  @override
  String get noSubscriptions => '没有订阅；可以在「探索」里订阅';

  @override
  String get noHistory => '没有整理记录';

  @override
  String get tabLibrary => '媒体库';

  @override
  String get noLibraries => '没有启用的媒体库';

  @override
  String get libraryEmpty => '这个库里没有整理进来的内容';

  @override
  String get librarySearchHint => '搜索片名';

  @override
  String libraryEpisodes(int count) {
    return '$count 集';
  }

  @override
  String libraryFiles(int count) {
    return '$count 个文件';
  }

  @override
  String get subActive => '订阅中';

  @override
  String get subPaused => '已暂停';

  @override
  String get subPending => '等待中';

  @override
  String get subDone => '已完成';

  @override
  String get subUpgrade => '洗版';

  @override
  String subProgress(int inLibrary, int aired) {
    return '已入库 $inLibrary/$aired 集';
  }

  @override
  String subMissing(String list) {
    return '缺 $list';
  }

  @override
  String get subPause => '暂停订阅';

  @override
  String get subResume => '恢复订阅';

  @override
  String get subSearchNow => '立即搜索';

  @override
  String get subDelete => '删除订阅';

  @override
  String get subDeleteConfirm => '删除这个订阅？下载器里的种子与媒体库里的文件不动。';

  @override
  String subNextSearch(String time) {
    return '下次搜索 $time';
  }

  @override
  String subLock(String version) {
    return '版本锁 $version';
  }

  @override
  String get subLockPending => '版本锁（按第一个下载的版本定）';

  @override
  String get episodesTitle => '剧集';

  @override
  String get epLibrary => '已入库';

  @override
  String get epDownloading => '下载中';

  @override
  String get epMissing => '缺';

  @override
  String get epUpcoming => '未播出';

  @override
  String get subTorrentsTitle => '下载过的种子';

  @override
  String get exploreMovie => '电影';

  @override
  String get exploreTv => '剧集';

  @override
  String get exploreTrending => '热门';

  @override
  String get explorePopular => '流行';

  @override
  String get exploreSearchHint => '搜索电影或剧集';

  @override
  String get subscribe => '订阅';

  @override
  String get subscribed => '已订阅';

  @override
  String get inLibrary => '已入库';

  @override
  String subscribeOk(String title) {
    return '已订阅 $title';
  }

  @override
  String get moreSites => '站点';

  @override
  String get moreTasks => '任务';

  @override
  String get moreBrush => '刷流';

  @override
  String get moreDownloaders => '下载器';

  @override
  String get moreSettings => '连接与设备';

  @override
  String get moreAppearance => '外观';

  @override
  String get moreGroupTools => '功能';

  @override
  String get moreGroupApp => '本机';

  @override
  String get moreStar => '如果 pt-tools 对你有帮助，\n还请动动小手到 GitHub 点个 Star';

  @override
  String get moreStarCopied => '打不开浏览器，仓库地址已复制';

  @override
  String get appearanceTheme => '主题';

  @override
  String get appearanceFollowSystem => '跟随系统';

  @override
  String get appearanceFollowSystemHelp => '系统是浅色时用「明亮」，深色时用「暗黑」';

  @override
  String get appearanceFollowing => '正在跟随系统';

  @override
  String get themeLight => '明亮';

  @override
  String get themeLightSub => '白瓷';

  @override
  String get themeDark => '暗黑';

  @override
  String get themeDarkSub => '夜灯';

  @override
  String get themeWarm => '暖纸';

  @override
  String get themeWarmSub => '手稿';

  @override
  String get themeGraphite => '石墨';

  @override
  String get themeGraphiteSub => '仪表';

  @override
  String get siteDisabled => '未启用';

  @override
  String disabledSites(int count) {
    return '未启用的站点（$count）';
  }

  @override
  String get noEnabledSites => '没有启用的站点';

  @override
  String get movieNotInLibrary => '未入库';

  @override
  String loginDays(int days) {
    return '离封号还有 $days 天';
  }

  @override
  String get loginUnknown => '没有访问记录';

  @override
  String get attend => '签到';

  @override
  String get attendOk => '签到完成';

  @override
  String get attendSigned => '今天已签到';

  @override
  String get attendFailed => '签到失败';

  @override
  String get attendPending => '今天未签到';

  @override
  String get attendUnsupported => '不支持签到';

  @override
  String unreadMessages(int count) {
    return '$count 条未读';
  }

  @override
  String siteUserError(String message) {
    return '站点上的用户数据没读到：$message';
  }

  @override
  String get noTasks => '没有推送记录';

  @override
  String get taskPushed => '已推送';

  @override
  String get taskNotPushed => '未推送';

  @override
  String get taskCompleted => '已完成';

  @override
  String get noBrush => '没有刷流任务';

  @override
  String get brushDisabled => '已停用';

  @override
  String brushActive(int count) {
    return '在刷 $count 个';
  }

  @override
  String brushToday(String up, String down) {
    return '今天 ↑$up ↓$down';
  }

  @override
  String brushTotal(String up, String down) {
    return '累计 ↑$up ↓$down';
  }

  @override
  String get brushPeriodDay => '日';

  @override
  String get brushPeriodWeek => '周';

  @override
  String get brushPeriodMonth => '月';

  @override
  String get brushPeriodQuarter => '季';

  @override
  String get brushPeriodYear => '年';

  @override
  String get brushCurDay => '今日';

  @override
  String get brushPrevDay => '昨日';

  @override
  String get brushCurWeek => '本周';

  @override
  String get brushPrevWeek => '上周';

  @override
  String get brushCurMonth => '本月';

  @override
  String get brushPrevMonth => '上月';

  @override
  String get brushCurQuarter => '本季度';

  @override
  String get brushPrevQuarter => '上季度';

  @override
  String get brushCurYear => '今年';

  @override
  String get brushPrevYear => '去年';

  @override
  String brushWindowDay(int count) {
    return '最近 $count 天';
  }

  @override
  String brushWindowWeek(int count) {
    return '最近 $count 周';
  }

  @override
  String brushWindowMonth(int count) {
    return '最近 $count 个月';
  }

  @override
  String brushWindowQuarter(int count) {
    return '最近 $count 个季度';
  }

  @override
  String brushWindowYear(int count) {
    return '最近 $count 年';
  }

  @override
  String brushUpIn(String period) {
    return '$period上传';
  }

  @override
  String brushDownIn(String period) {
    return '$period下载';
  }

  @override
  String brushPrevValue(String period, String value) {
    return '$period $value';
  }

  @override
  String brushPeriodRow(String period, String up, String down) {
    return '$period ↑$up ↓$down';
  }

  @override
  String brushTrendTitle(String window) {
    return '$window收益';
  }

  @override
  String brushTrendTotal(String up, String down) {
    return '合计上传 $up、下载 $down';
  }

  @override
  String brushTrendUp(String value) {
    return '上传 $value';
  }

  @override
  String brushTrendDetail(String down, int added, int removed) {
    return '下载 $down · 加入 $added 个 · 删除 $removed 个';
  }

  @override
  String brushTrendCurrent(String when, String period) {
    return '$when（$period）';
  }

  @override
  String brushTrendEmpty(String window) {
    return '$window没有刷流收益';
  }

  @override
  String get brushTrendHint => '点柱子或左右拖动，看每一段';

  @override
  String get brushStatsFailed => '收益统计读取失败';

  @override
  String get noDownloaders => '没有启用的下载器';

  @override
  String get settingsConnection => '连接';

  @override
  String get settingsVia => '方式';

  @override
  String get settingsEndpoint => '地址';

  @override
  String get settingsHost => '主机';

  @override
  String get settingsReconnect => '重新连接';

  @override
  String get settingsDevice => '这台设备';

  @override
  String settingsPairedAt(String time) {
    return '配对于 $time';
  }

  @override
  String get settingsScopes => '权限';

  @override
  String get scopeFull => '完全控制';

  @override
  String get scopeRead => '只读';

  @override
  String get settingsForget => '忘掉这台主机';

  @override
  String get forgetConfirm => '忘掉以后要重新扫码配对。主机上的设备记录不会删除，需要的话在网页上撤销。';

  @override
  String get moreAssistant => 'AI 助手';

  @override
  String get assistantTitle => 'AI 助手';

  @override
  String get assistantNew => '新对话';

  @override
  String get assistantHint => '问点什么';

  @override
  String get assistantSend => '发送';

  @override
  String get assistantStop => '停止';

  @override
  String get assistantVoiceStart => '说话输入';

  @override
  String get assistantVoiceStop => '停止录音';

  @override
  String assistantVoiceRecording(String time) {
    return '正在录音 $time，再点一下话筒停下';
  }

  @override
  String get assistantVoiceTranscribing => '正在识别…';

  @override
  String get assistantVoiceNoPermission => '没有麦克风权限：在系统设置里允许 pt-tools 使用麦克风';

  @override
  String get assistantVoiceEmpty => '没有听到说话';

  @override
  String get assistantEmpty => '可以问：「我的站点数据怎么样」「下载器现在有多少在下载」「搜一下 沙丘 2160p」';

  @override
  String get assistantDisabled => 'AI 助手没有启用：在 pt-tools 网页的「系统 → AI 助手设置」里打开。';

  @override
  String get assistantThinking => '正在思考…';

  @override
  String get assistantWaitConfirm => '等你确认上面的操作…';

  @override
  String assistantTool(String name) {
    return '正在执行 $name…';
  }

  @override
  String get assistantApprove => '确认执行';

  @override
  String get assistantDeny => '拒绝';

  @override
  String get assistantPending => '等你确认';

  @override
  String get assistantApproved => '已确认';

  @override
  String get assistantDenied => '已拒绝';

  @override
  String get assistantExpired => '已过期';

  @override
  String get assistantReadOnly => '这台设备只能查询：改动类操作要在网页上确认。';

  @override
  String get assistantDecided => '这个操作已经处理过了';

  @override
  String get assistantPrivacy => '对话与工具结果会发给所选的模型服务商';

  @override
  String get deleteHowTorrent => '只删种子（保留数据）';

  @override
  String get deleteHowData => '下载器删除（连数据）';

  @override
  String get deleteHowDataDesc => '库里是硬链接时，空间腾不出来';

  @override
  String get deleteHowPurge => '彻底删除';

  @override
  String get deleteHowPurgeDesc => '连它整理进库的文件与其他位置的硬链接一起删，把空间腾出来；先看一遍要删的再确认';

  @override
  String get deleteNext => '下一步';

  @override
  String get purgeTitle => '彻底删除';

  @override
  String get purgeQueued => '正在排队查找其他位置的硬链接…';

  @override
  String purgeScanning(int count) {
    return '正在查找其他位置的硬链接：已看 $count 个文件…';
  }

  @override
  String purgeScanFailed(String message) {
    return '查找失败：$message';
  }

  @override
  String get purgeRescan => '重新查找';

  @override
  String get purgeSectionTorrents => '种子与下载数据';

  @override
  String get purgeDeleteData => '删除种子和下载数据';

  @override
  String get purgeStay => '保留种子和下载数据';

  @override
  String get purgeShared => '只删种子，保留共用的下载数据';

  @override
  String purgeConflict(String names) {
    return '库文件和要保留的下载数据在同一位置，无法彻底删除。请核对「$names」和共用这份数据的种子';
  }

  @override
  String purgeRelated(String name) {
    return '辅种 · $name';
  }

  @override
  String purgeUses(String names) {
    return '用着同一份文件：$names';
  }

  @override
  String purgeProtected(String reason) {
    return '受保护：$reason';
  }

  @override
  String get purgeForce => '仍然删除';

  @override
  String get purgeGone => '已经不在下载器里了';

  @override
  String get purgeSectionFiles => '库里的文件';

  @override
  String get purgeNoFiles => '这个种子没有整理进库的文件';

  @override
  String get purgeSectionExtras => '其他位置的硬链接';

  @override
  String purgeExtrasFound(int count, String size) {
    return '找到 $count 个（$size），一起删';
  }

  @override
  String get purgeNoExtras => '没有其他待删的硬链接';

  @override
  String purgeExtrasKept(int count, String size) {
    return '找到 $count 个（$size），本次全部保留';
  }

  @override
  String purgeExtrasKeptSome(int count, String size, int deleted, int kept) {
    return '找到 $count 个（$size），删其中 $deleted 个，保留 $kept 个';
  }

  @override
  String purgeExtraUnverified(String path) {
    return '$path（不删：未能核实关联种子）';
  }

  @override
  String purgeExtrasBlocked(int count, String size) {
    return '找到 $count 个（$size），本次无法删除';
  }

  @override
  String purgeExtrasSome(int count, String size, int deleted, int kept) {
    return '找到 $count 个（$size），删其中 $deleted 个，$kept 个还有种子在用、不删';
  }

  @override
  String purgeExtrasAllHeld(int count, String size) {
    return '找到 $count 个（$size），都还有种子在用，不删';
  }

  @override
  String purgeExtraHeld(String path) {
    return '$path（不删：还有种子在用）';
  }

  @override
  String purgeUnseen(int count, int links) {
    return '$count 个文件还有 $links 个链接在 pt-tools 看不到的地方，删完也腾不出这些文件的空间';
  }

  @override
  String purgeKept(int count, String labels) {
    return '$count 个文件是别的整理记录在用的（$labels），不删、空间也腾不出来：要删到它的条目详情里删';
  }

  @override
  String purgePartial(String name) {
    return '也用着这些文件 · $name';
  }

  @override
  String purgePartialDesc(int count, String size) {
    return '另外还有 $count 个别的文件（$size），不删，它用着的链接也不删';
  }

  @override
  String purgeBlocked(String reasons) {
    return '这次彻底删除做不了：$reasons。恢复以后重新查找';
  }

  @override
  String purgeFileKept(String note) {
    return '不删：$note';
  }

  @override
  String purgeKeepData(String reason) {
    return '删的时候只删种子、数据留着：$reason';
  }

  @override
  String get purgeUnsupported => '这个系统上找不了其他硬链接：只删库里的文件与种子';

  @override
  String get purgeIncomplete => '没找完（文件太多或用时太长）：没找到的链接不会删';

  @override
  String purgeUnknown(String names) {
    return '可能在用这些文件的种子（$names）不删，它们涉及的链接也不删';
  }

  @override
  String get purgeSectionSubs => '订阅';

  @override
  String get purgePauseSubs => '暂停下载过它的订阅';

  @override
  String get purgePauseSubsDesc => '不暂停的话，删掉的集会被当成缺的再去下';

  @override
  String get purgeRun => '彻底删除';

  @override
  String get purgeStale => '查找以后种子或库里的文件变了，已经重新查找';

  @override
  String get purgeGoneScan => '查找结果不在了（只留 30 分钟），已经重新查找';

  @override
  String purgeDoneAll(int count) {
    return '删完了，$count 步都做成了';
  }

  @override
  String purgeDoneSome(int count) {
    return '$count 步没做成，原因写在下面；做成了的不受影响';
  }

  @override
  String purgeDoneSkipped(int count, int skipped) {
    return '删完了，$count 步都做成了；另外 $skipped 个链接没删，原因写在下面';
  }

  @override
  String purgeFreed(String size) {
    return '腾出了 $size';
  }

  @override
  String get purgeNotFreed => '没有腾出空间';

  @override
  String purgeLeftRemaining(String name, int count) {
    return '$name：还有 $count 个路径没删，空间没腾出来';
  }

  @override
  String purgeLeftUnseen(String name, int count) {
    return '$name：还有 $count 个链接在看不到的地方，空间没腾出来';
  }

  @override
  String get purgeStepSubscription => '订阅';

  @override
  String get purgeStepTorrent => '种子';

  @override
  String get purgeStepFile => '库文件';

  @override
  String get purgeStepLinks => '硬链接';

  @override
  String get purgeClose => '完成';
}
