import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';
import 'app_localizations_zh.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of S
/// returned by `S.of(context)`.
///
/// Applications need to include `S.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'l10n/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: S.localizationsDelegates,
///   supportedLocales: S.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the S.supportedLocales
/// property.
abstract class S {
  S(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static S of(BuildContext context) {
    return Localizations.of<S>(context, S)!;
  }

  static const LocalizationsDelegate<S> delegate = _SDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('en'),
    Locale('zh'),
  ];

  /// No description provided for @mobileNoBaseline.
  ///
  /// In zh, this message translates to:
  /// **'此周期暂无可比较的快照'**
  String get mobileNoBaseline;

  /// No description provided for @mobileEditor.
  ///
  /// In zh, this message translates to:
  /// **'编辑'**
  String get mobileEditor;

  /// No description provided for @mobileAdd.
  ///
  /// In zh, this message translates to:
  /// **'新增'**
  String get mobileAdd;

  /// No description provided for @mobileUpgrade.
  ///
  /// In zh, this message translates to:
  /// **'此功能需要升级主机，请先更新 pt-tools'**
  String get mobileUpgrade;

  /// No description provided for @mobileDiscard.
  ///
  /// In zh, this message translates to:
  /// **'放弃修改'**
  String get mobileDiscard;

  /// No description provided for @mobileDiscardBody.
  ///
  /// In zh, this message translates to:
  /// **'还有未保存的修改，要离开吗？'**
  String get mobileDiscardBody;

  /// No description provided for @mobileKeep.
  ///
  /// In zh, this message translates to:
  /// **'继续编辑'**
  String get mobileKeep;

  /// No description provided for @mobileUnsupported.
  ///
  /// In zh, this message translates to:
  /// **'此功能仅支持 Android'**
  String get mobileUnsupported;

  /// No description provided for @mobileSaved.
  ///
  /// In zh, this message translates to:
  /// **'图片已保存'**
  String get mobileSaved;

  /// No description provided for @mobileShare.
  ///
  /// In zh, this message translates to:
  /// **'分享统计海报'**
  String get mobileShare;

  /// No description provided for @mobilePeriod.
  ///
  /// In zh, this message translates to:
  /// **'统计周期'**
  String get mobilePeriod;

  /// No description provided for @mobileWeek.
  ///
  /// In zh, this message translates to:
  /// **'本周'**
  String get mobileWeek;

  /// No description provided for @mobileMonth.
  ///
  /// In zh, this message translates to:
  /// **'本月'**
  String get mobileMonth;

  /// No description provided for @mobileRuns.
  ///
  /// In zh, this message translates to:
  /// **'运行记录'**
  String get mobileRuns;

  /// No description provided for @brushRunRunning.
  ///
  /// In zh, this message translates to:
  /// **'进行中'**
  String get brushRunRunning;

  /// No description provided for @brushRunOk.
  ///
  /// In zh, this message translates to:
  /// **'成功'**
  String get brushRunOk;

  /// No description provided for @brushRunPartial.
  ///
  /// In zh, this message translates to:
  /// **'部分失败'**
  String get brushRunPartial;

  /// No description provided for @brushRunFailed.
  ///
  /// In zh, this message translates to:
  /// **'失败'**
  String get brushRunFailed;

  /// No description provided for @brushRunInterrupted.
  ///
  /// In zh, this message translates to:
  /// **'没跑完'**
  String get brushRunInterrupted;

  /// No description provided for @brushStepList.
  ///
  /// In zh, this message translates to:
  /// **'列表'**
  String get brushStepList;

  /// No description provided for @brushStepReject.
  ///
  /// In zh, this message translates to:
  /// **'不符合'**
  String get brushStepReject;

  /// No description provided for @brushStepAdd.
  ///
  /// In zh, this message translates to:
  /// **'加入'**
  String get brushStepAdd;

  /// No description provided for @brushStepRemove.
  ///
  /// In zh, this message translates to:
  /// **'删除'**
  String get brushStepRemove;

  /// No description provided for @brushStepGone.
  ///
  /// In zh, this message translates to:
  /// **'已不在'**
  String get brushStepGone;

  /// No description provided for @brushStepSkip.
  ///
  /// In zh, this message translates to:
  /// **'跳过'**
  String get brushStepSkip;

  /// No description provided for @brushStepStop.
  ///
  /// In zh, this message translates to:
  /// **'停下'**
  String get brushStepStop;

  /// No description provided for @brushStepError.
  ///
  /// In zh, this message translates to:
  /// **'出错'**
  String get brushStepError;

  /// No description provided for @brushStepInfo.
  ///
  /// In zh, this message translates to:
  /// **'说明'**
  String get brushStepInfo;

  /// No description provided for @brushStepPause.
  ///
  /// In zh, this message translates to:
  /// **'暂停'**
  String get brushStepPause;

  /// No description provided for @brushStepResume.
  ///
  /// In zh, this message translates to:
  /// **'恢复'**
  String get brushStepResume;

  /// No description provided for @mobileEnable.
  ///
  /// In zh, this message translates to:
  /// **'启用'**
  String get mobileEnable;

  /// No description provided for @mobileDisable.
  ///
  /// In zh, this message translates to:
  /// **'停用'**
  String get mobileDisable;

  /// No description provided for @mobileDeleteBrush.
  ///
  /// In zh, this message translates to:
  /// **'删除这个刷流任务？'**
  String get mobileDeleteBrush;

  /// No description provided for @mobileSkipped.
  ///
  /// In zh, this message translates to:
  /// **'跳过此集'**
  String get mobileSkipped;

  /// No description provided for @mobileUnlock.
  ///
  /// In zh, this message translates to:
  /// **'解锁版本'**
  String get mobileUnlock;

  /// No description provided for @mobileRestore.
  ///
  /// In zh, this message translates to:
  /// **'恢复追更'**
  String get mobileRestore;

  /// No description provided for @mobileRefresh.
  ///
  /// In zh, this message translates to:
  /// **'刷新数据'**
  String get mobileRefresh;

  /// No description provided for @appTitle.
  ///
  /// In zh, this message translates to:
  /// **'pt-tools'**
  String get appTitle;

  /// No description provided for @retry.
  ///
  /// In zh, this message translates to:
  /// **'重试'**
  String get retry;

  /// No description provided for @cancel.
  ///
  /// In zh, this message translates to:
  /// **'取消'**
  String get cancel;

  /// No description provided for @paste.
  ///
  /// In zh, this message translates to:
  /// **'粘贴'**
  String get paste;

  /// No description provided for @actions.
  ///
  /// In zh, this message translates to:
  /// **'操作'**
  String get actions;

  /// No description provided for @empty.
  ///
  /// In zh, this message translates to:
  /// **'没有内容'**
  String get empty;

  /// No description provided for @errorPrefix.
  ///
  /// In zh, this message translates to:
  /// **'出错了：{message}'**
  String errorPrefix(String message);

  /// No description provided for @navOverview.
  ///
  /// In zh, this message translates to:
  /// **'概览'**
  String get navOverview;

  /// No description provided for @navTorrents.
  ///
  /// In zh, this message translates to:
  /// **'种子'**
  String get navTorrents;

  /// No description provided for @navSearch.
  ///
  /// In zh, this message translates to:
  /// **'搜索'**
  String get navSearch;

  /// No description provided for @navMedia.
  ///
  /// In zh, this message translates to:
  /// **'媒体'**
  String get navMedia;

  /// No description provided for @navMore.
  ///
  /// In zh, this message translates to:
  /// **'更多'**
  String get navMore;

  /// No description provided for @connConnecting.
  ///
  /// In zh, this message translates to:
  /// **'正在连接…'**
  String get connConnecting;

  /// No description provided for @connOnline.
  ///
  /// In zh, this message translates to:
  /// **'已连上'**
  String get connOnline;

  /// No description provided for @connFailed.
  ///
  /// In zh, this message translates to:
  /// **'连不上：{message}'**
  String connFailed(String message);

  /// No description provided for @connRevoked.
  ///
  /// In zh, this message translates to:
  /// **'这台设备被撤销了，请重新配对'**
  String get connRevoked;

  /// No description provided for @connKeyRotated.
  ///
  /// In zh, this message translates to:
  /// **'主机的密钥换了，请重新配对'**
  String get connKeyRotated;

  /// No description provided for @connDisabled.
  ///
  /// In zh, this message translates to:
  /// **'主机关掉了远程访问'**
  String get connDisabled;

  /// No description provided for @connOffline.
  ///
  /// In zh, this message translates to:
  /// **'未连接'**
  String get connOffline;

  /// No description provided for @repair.
  ///
  /// In zh, this message translates to:
  /// **'重新配对'**
  String get repair;

  /// No description provided for @viaDirect.
  ///
  /// In zh, this message translates to:
  /// **'直连'**
  String get viaDirect;

  /// No description provided for @viaRelay.
  ///
  /// In zh, this message translates to:
  /// **'relay'**
  String get viaRelay;

  /// No description provided for @pairTitle.
  ///
  /// In zh, this message translates to:
  /// **'配对 pt-tools'**
  String get pairTitle;

  /// No description provided for @pairIntro.
  ///
  /// In zh, this message translates to:
  /// **'在 pt-tools 网页上打开「系统 → 远程访问 → 添加设备」，扫二维码，或者把链接粘贴到下面。'**
  String get pairIntro;

  /// No description provided for @pairScan.
  ///
  /// In zh, this message translates to:
  /// **'扫码'**
  String get pairScan;

  /// No description provided for @pairLinkLabel.
  ///
  /// In zh, this message translates to:
  /// **'配对链接'**
  String get pairLinkLabel;

  /// No description provided for @pairNameLabel.
  ///
  /// In zh, this message translates to:
  /// **'设备名'**
  String get pairNameLabel;

  /// No description provided for @pairNameDefault.
  ///
  /// In zh, this message translates to:
  /// **'我的手机'**
  String get pairNameDefault;

  /// No description provided for @pairButton.
  ///
  /// In zh, this message translates to:
  /// **'配对'**
  String get pairButton;

  /// No description provided for @pairWorking.
  ///
  /// In zh, this message translates to:
  /// **'正在配对…'**
  String get pairWorking;

  /// No description provided for @pairInvalidLink.
  ///
  /// In zh, this message translates to:
  /// **'链接不对：{message}'**
  String pairInvalidLink(String message);

  /// No description provided for @pairUpgrade.
  ///
  /// In zh, this message translates to:
  /// **'这个配对链接要更新版本的 App'**
  String get pairUpgrade;

  /// No description provided for @pairSaveFailed.
  ///
  /// In zh, this message translates to:
  /// **'主机已经记下了这台设备，但存进手机的安全存储时出错（{error}）：请在网页上撤销「{name}」，再重新配对。'**
  String pairSaveFailed(String error, String name);

  /// No description provided for @pairPrivacy.
  ///
  /// In zh, this message translates to:
  /// **'连接是端到端加密的：经 relay 时 relay 只转发，看不到内容。这台设备的私钥只存在手机上。'**
  String get pairPrivacy;

  /// No description provided for @scanTitle.
  ///
  /// In zh, this message translates to:
  /// **'扫描配对二维码'**
  String get scanTitle;

  /// No description provided for @scanUnavailable.
  ///
  /// In zh, this message translates to:
  /// **'这台设备不能扫码，请返回粘贴链接'**
  String get scanUnavailable;

  /// No description provided for @hostVersion.
  ///
  /// In zh, this message translates to:
  /// **'pt-tools {version}'**
  String hostVersion(String version);

  /// No description provided for @apiLevelMismatch.
  ///
  /// In zh, this message translates to:
  /// **'主机的 App API 级别是 {level}，这个 App 认得 {supported}，请升级'**
  String apiLevelMismatch(int level, int supported);

  /// No description provided for @kpiUploaded.
  ///
  /// In zh, this message translates to:
  /// **'上传'**
  String get kpiUploaded;

  /// No description provided for @kpiDownloaded.
  ///
  /// In zh, this message translates to:
  /// **'下载（计费）'**
  String get kpiDownloaded;

  /// No description provided for @kpiRatio.
  ///
  /// In zh, this message translates to:
  /// **'分享率'**
  String get kpiRatio;

  /// No description provided for @kpiBonus.
  ///
  /// In zh, this message translates to:
  /// **'魔力'**
  String get kpiBonus;

  /// No description provided for @perHour.
  ///
  /// In zh, this message translates to:
  /// **'每小时 {value}'**
  String perHour(String value);

  /// No description provided for @kpiSeeding.
  ///
  /// In zh, this message translates to:
  /// **'做种'**
  String get kpiSeeding;

  /// No description provided for @kpiUnread.
  ///
  /// In zh, this message translates to:
  /// **'站内信未读'**
  String get kpiUnread;

  /// No description provided for @siteCount.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个站点'**
  String siteCount(int count);

  /// No description provided for @todayTitle.
  ///
  /// In zh, this message translates to:
  /// **'今天'**
  String get todayTitle;

  /// No description provided for @todayError.
  ///
  /// In zh, this message translates to:
  /// **'今天的增量算不出来：{message}'**
  String todayError(String message);

  /// No description provided for @todayBySite.
  ///
  /// In zh, this message translates to:
  /// **'各站点'**
  String get todayBySite;

  /// No description provided for @todayBilledNote.
  ///
  /// In zh, this message translates to:
  /// **'↓ 是站点计费的下载量（按优惠折算，计入分享率），不是实际传输量；每日快照只存这个口径'**
  String get todayBilledNote;

  /// No description provided for @billedDownloaded.
  ///
  /// In zh, this message translates to:
  /// **'↓{size}（计费）'**
  String billedDownloaded(String size);

  /// No description provided for @downloadersTitle.
  ///
  /// In zh, this message translates to:
  /// **'下载器'**
  String get downloadersTitle;

  /// No description provided for @downloaderUnreachable.
  ///
  /// In zh, this message translates to:
  /// **'连不上'**
  String get downloaderUnreachable;

  /// No description provided for @freeSpace.
  ///
  /// In zh, this message translates to:
  /// **'剩余 {size}'**
  String freeSpace(String size);

  /// No description provided for @seedingTitle.
  ///
  /// In zh, this message translates to:
  /// **'下载器做种'**
  String get seedingTitle;

  /// No description provided for @seedingCountSize.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个 · {size}'**
  String seedingCountSize(int count, String size);

  /// No description provided for @seedingIdle.
  ///
  /// In zh, this message translates to:
  /// **'另有 {count} 个下载完了没在做种（{size}）'**
  String seedingIdle(int count, String size);

  /// No description provided for @seedingFailed.
  ///
  /// In zh, this message translates to:
  /// **'没取到下载器的做种情况'**
  String get seedingFailed;

  /// No description provided for @seedingNote.
  ///
  /// In zh, this message translates to:
  /// **'只算状态是做种的种子。辅种和原种子共用一份数据，这里各算一次（站点上报的做种体积也是这样算的），所以合计比硬盘上实际占用的多。'**
  String get seedingNote;

  /// No description provided for @guardTitle.
  ///
  /// In zh, this message translates to:
  /// **'分享率保护已触发'**
  String get guardTitle;

  /// No description provided for @guardIntro.
  ///
  /// In zh, this message translates to:
  /// **'下面的站点已停止新增下载，在下载的种子已暂停。确认计费下载增加的原因后再恢复。'**
  String get guardIntro;

  /// No description provided for @guardSignalBillable.
  ///
  /// In zh, this message translates to:
  /// **'计费下载异常'**
  String get guardSignalBillable;

  /// No description provided for @guardSignalRatioDrop.
  ///
  /// In zh, this message translates to:
  /// **'分享率异常下降'**
  String get guardSignalRatioDrop;

  /// No description provided for @guardTrippedAt.
  ///
  /// In zh, this message translates to:
  /// **'{signal} · {time} 触发'**
  String guardTrippedAt(String signal, String time);

  /// No description provided for @guardPaused.
  ///
  /// In zh, this message translates to:
  /// **'保护暂停的种子：{count} 个'**
  String guardPaused(int count);

  /// No description provided for @guardResume.
  ///
  /// In zh, this message translates to:
  /// **'恢复'**
  String get guardResume;

  /// No description provided for @guardResumeTitle.
  ///
  /// In zh, this message translates to:
  /// **'恢复 {site} 的分享率保护？'**
  String guardResumeTitle(String site);

  /// No description provided for @guardResumeBody.
  ///
  /// In zh, this message translates to:
  /// **'恢复以后，{site} 的刷流、RSS、等免费、订阅和手动推送可以重新新增下载，检测从恢复时重新计算。请先确认计费下载增加的原因。'**
  String guardResumeBody(String site);

  /// No description provided for @guardResumeTorrents.
  ///
  /// In zh, this message translates to:
  /// **'同时开始保护暂停的 {count} 个种子'**
  String guardResumeTorrents(int count);

  /// No description provided for @guardResumeKeepNote.
  ///
  /// In zh, this message translates to:
  /// **'不勾选时这些种子保持暂停，保护不再管它们。'**
  String get guardResumeKeepNote;

  /// No description provided for @guardReadOnly.
  ///
  /// In zh, this message translates to:
  /// **'这台设备只读，不能恢复。请在网页的「全局设置 → 分享率保护」里恢复。'**
  String get guardReadOnly;

  /// No description provided for @guardFailed.
  ///
  /// In zh, this message translates to:
  /// **'读取分享率保护的状态失败'**
  String get guardFailed;

  /// No description provided for @guardResumed.
  ///
  /// In zh, this message translates to:
  /// **'已恢复'**
  String get guardResumed;

  /// No description provided for @updatedAt.
  ///
  /// In zh, this message translates to:
  /// **'站点数据更新于 {time}'**
  String updatedAt(String time);

  /// No description provided for @torrentsAll.
  ///
  /// In zh, this message translates to:
  /// **'全部'**
  String get torrentsAll;

  /// No description provided for @stateDownloading.
  ///
  /// In zh, this message translates to:
  /// **'下载中'**
  String get stateDownloading;

  /// No description provided for @stateSeeding.
  ///
  /// In zh, this message translates to:
  /// **'做种中'**
  String get stateSeeding;

  /// No description provided for @statePaused.
  ///
  /// In zh, this message translates to:
  /// **'已暂停'**
  String get statePaused;

  /// No description provided for @stateStopped.
  ///
  /// In zh, this message translates to:
  /// **'已停止'**
  String get stateStopped;

  /// No description provided for @stateQueued.
  ///
  /// In zh, this message translates to:
  /// **'排队中'**
  String get stateQueued;

  /// No description provided for @stateChecking.
  ///
  /// In zh, this message translates to:
  /// **'校验中'**
  String get stateChecking;

  /// No description provided for @stateError.
  ///
  /// In zh, this message translates to:
  /// **'出错'**
  String get stateError;

  /// No description provided for @searchTorrentsHint.
  ///
  /// In zh, this message translates to:
  /// **'按标题筛选'**
  String get searchTorrentsHint;

  /// No description provided for @noTorrents.
  ///
  /// In zh, this message translates to:
  /// **'下载器里没有种子'**
  String get noTorrents;

  /// No description provided for @actionPause.
  ///
  /// In zh, this message translates to:
  /// **'暂停'**
  String get actionPause;

  /// No description provided for @actionResume.
  ///
  /// In zh, this message translates to:
  /// **'继续'**
  String get actionResume;

  /// No description provided for @actionDelete.
  ///
  /// In zh, this message translates to:
  /// **'删除'**
  String get actionDelete;

  /// No description provided for @deleteTitle.
  ///
  /// In zh, this message translates to:
  /// **'删除这个种子？'**
  String get deleteTitle;

  /// No description provided for @deleteWithFiles.
  ///
  /// In zh, this message translates to:
  /// **'连同已下载的数据一起删除'**
  String get deleteWithFiles;

  /// No description provided for @actionDone.
  ///
  /// In zh, this message translates to:
  /// **'成功 {ok} 个，失败 {failed} 个'**
  String actionDone(int ok, int failed);

  /// No description provided for @torrentFailures.
  ///
  /// In zh, this message translates to:
  /// **'有 {count} 个下载器没有读到，列表不完整'**
  String torrentFailures(int count);

  /// No description provided for @etaLabel.
  ///
  /// In zh, this message translates to:
  /// **'剩余 {eta}'**
  String etaLabel(String eta);

  /// No description provided for @searchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索站点上的种子'**
  String get searchHint;

  /// No description provided for @searchIntro.
  ///
  /// In zh, this message translates to:
  /// **'输入关键字，在所有启用的站点上一起搜'**
  String get searchIntro;

  /// No description provided for @searchFreeOnly.
  ///
  /// In zh, this message translates to:
  /// **'只看免费'**
  String get searchFreeOnly;

  /// No description provided for @searchNoResults.
  ///
  /// In zh, this message translates to:
  /// **'没有找到'**
  String get searchNoResults;

  /// No description provided for @searchSites.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个站点 · {ms} ms'**
  String searchSites(int count, int ms);

  /// No description provided for @searchErrors.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个站点出错'**
  String searchErrors(int count);

  /// No description provided for @pushTitle.
  ///
  /// In zh, this message translates to:
  /// **'推送到下载器'**
  String get pushTitle;

  /// No description provided for @pushDefault.
  ///
  /// In zh, this message translates to:
  /// **'默认下载器'**
  String get pushDefault;

  /// No description provided for @pushOk.
  ///
  /// In zh, this message translates to:
  /// **'已推送到 {downloader}'**
  String pushOk(String downloader);

  /// No description provided for @pushSkipped.
  ///
  /// In zh, this message translates to:
  /// **'下载器里已经有这个种子'**
  String get pushSkipped;

  /// No description provided for @pushBlocked.
  ///
  /// In zh, this message translates to:
  /// **'没有推送：{message}'**
  String pushBlocked(String message);

  /// No description provided for @pushDownloader.
  ///
  /// In zh, this message translates to:
  /// **'下载器'**
  String get pushDownloader;

  /// No description provided for @pushSavePath.
  ///
  /// In zh, this message translates to:
  /// **'保存目录'**
  String get pushSavePath;

  /// No description provided for @pushSavePathHint.
  ///
  /// In zh, this message translates to:
  /// **'留空用下载器的默认目录'**
  String get pushSavePathHint;

  /// No description provided for @pushPathDefault.
  ///
  /// In zh, this message translates to:
  /// **'下载器默认'**
  String get pushPathDefault;

  /// No description provided for @pushDirsFailed.
  ///
  /// In zh, this message translates to:
  /// **'没读到预设目录：{message}'**
  String pushDirsFailed(String message);

  /// No description provided for @pushCategory.
  ///
  /// In zh, this message translates to:
  /// **'分类'**
  String get pushCategory;

  /// No description provided for @pushCategoryHint.
  ///
  /// In zh, this message translates to:
  /// **'不填就不设分类'**
  String get pushCategoryHint;

  /// No description provided for @pushNoCategory.
  ///
  /// In zh, this message translates to:
  /// **'Transmission 没有分类，可以用标签归类'**
  String get pushNoCategory;

  /// No description provided for @pushTags.
  ///
  /// In zh, this message translates to:
  /// **'标签'**
  String get pushTags;

  /// No description provided for @pushTagsHint.
  ///
  /// In zh, this message translates to:
  /// **'新标签，多个用逗号隔开'**
  String get pushTagsHint;

  /// No description provided for @pushTagAdd.
  ///
  /// In zh, this message translates to:
  /// **'加上这些标签'**
  String get pushTagAdd;

  /// No description provided for @pushLabelsLoading.
  ///
  /// In zh, this message translates to:
  /// **'正在读取下载器里的分类与标签…'**
  String get pushLabelsLoading;

  /// No description provided for @pushLabelsFailed.
  ///
  /// In zh, this message translates to:
  /// **'没读到分类与标签：{message}'**
  String pushLabelsFailed(String message);

  /// No description provided for @pushSubmit.
  ///
  /// In zh, this message translates to:
  /// **'推送'**
  String get pushSubmit;

  /// No description provided for @sortTitle.
  ///
  /// In zh, this message translates to:
  /// **'排序'**
  String get sortTitle;

  /// No description provided for @sortDescending.
  ///
  /// In zh, this message translates to:
  /// **'降序'**
  String get sortDescending;

  /// No description provided for @sortAscending.
  ///
  /// In zh, this message translates to:
  /// **'升序'**
  String get sortAscending;

  /// No description provided for @sortDefaultOrder.
  ///
  /// In zh, this message translates to:
  /// **'默认顺序'**
  String get sortDefaultOrder;

  /// No description provided for @sortAddedAt.
  ///
  /// In zh, this message translates to:
  /// **'添加时间'**
  String get sortAddedAt;

  /// No description provided for @sortCompletedAt.
  ///
  /// In zh, this message translates to:
  /// **'完成时间'**
  String get sortCompletedAt;

  /// No description provided for @sortName.
  ///
  /// In zh, this message translates to:
  /// **'标题'**
  String get sortName;

  /// No description provided for @sortSize.
  ///
  /// In zh, this message translates to:
  /// **'体积'**
  String get sortSize;

  /// No description provided for @sortProgress.
  ///
  /// In zh, this message translates to:
  /// **'进度'**
  String get sortProgress;

  /// No description provided for @sortRatio.
  ///
  /// In zh, this message translates to:
  /// **'分享率'**
  String get sortRatio;

  /// No description provided for @sortUploadSpeed.
  ///
  /// In zh, this message translates to:
  /// **'上传速度'**
  String get sortUploadSpeed;

  /// No description provided for @sortDownloadSpeed.
  ///
  /// In zh, this message translates to:
  /// **'下载速度'**
  String get sortDownloadSpeed;

  /// No description provided for @sortEta.
  ///
  /// In zh, this message translates to:
  /// **'剩余时间'**
  String get sortEta;

  /// No description provided for @sortSeeds.
  ///
  /// In zh, this message translates to:
  /// **'做种数'**
  String get sortSeeds;

  /// No description provided for @sortState.
  ///
  /// In zh, this message translates to:
  /// **'状态'**
  String get sortState;

  /// No description provided for @sortUploadedAt.
  ///
  /// In zh, this message translates to:
  /// **'发布时间'**
  String get sortUploadedAt;

  /// No description provided for @sortLeechers.
  ///
  /// In zh, this message translates to:
  /// **'下载数'**
  String get sortLeechers;

  /// No description provided for @sortSnatched.
  ///
  /// In zh, this message translates to:
  /// **'完成数'**
  String get sortSnatched;

  /// No description provided for @defaultBadge.
  ///
  /// In zh, this message translates to:
  /// **'默认'**
  String get defaultBadge;

  /// No description provided for @free.
  ///
  /// In zh, this message translates to:
  /// **'免费'**
  String get free;

  /// No description provided for @hr.
  ///
  /// In zh, this message translates to:
  /// **'H&R'**
  String get hr;

  /// No description provided for @tabSubscriptions.
  ///
  /// In zh, this message translates to:
  /// **'订阅'**
  String get tabSubscriptions;

  /// No description provided for @tabHistory.
  ///
  /// In zh, this message translates to:
  /// **'最近入库'**
  String get tabHistory;

  /// No description provided for @tabExplore.
  ///
  /// In zh, this message translates to:
  /// **'探索'**
  String get tabExplore;

  /// No description provided for @noSubscriptions.
  ///
  /// In zh, this message translates to:
  /// **'没有订阅；可以在「探索」里订阅'**
  String get noSubscriptions;

  /// No description provided for @noHistory.
  ///
  /// In zh, this message translates to:
  /// **'没有整理记录'**
  String get noHistory;

  /// No description provided for @tabLibrary.
  ///
  /// In zh, this message translates to:
  /// **'媒体库'**
  String get tabLibrary;

  /// No description provided for @noLibraries.
  ///
  /// In zh, this message translates to:
  /// **'没有启用的媒体库'**
  String get noLibraries;

  /// No description provided for @libraryEmpty.
  ///
  /// In zh, this message translates to:
  /// **'这个库里没有整理进来的内容'**
  String get libraryEmpty;

  /// No description provided for @librarySearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索片名'**
  String get librarySearchHint;

  /// No description provided for @libraryEpisodes.
  ///
  /// In zh, this message translates to:
  /// **'{count} 集'**
  String libraryEpisodes(int count);

  /// No description provided for @libraryFiles.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个文件'**
  String libraryFiles(int count);

  /// No description provided for @subActive.
  ///
  /// In zh, this message translates to:
  /// **'订阅中'**
  String get subActive;

  /// No description provided for @subPaused.
  ///
  /// In zh, this message translates to:
  /// **'已暂停'**
  String get subPaused;

  /// No description provided for @subPending.
  ///
  /// In zh, this message translates to:
  /// **'等待中'**
  String get subPending;

  /// No description provided for @subDone.
  ///
  /// In zh, this message translates to:
  /// **'已完成'**
  String get subDone;

  /// No description provided for @subUpgrade.
  ///
  /// In zh, this message translates to:
  /// **'洗版'**
  String get subUpgrade;

  /// No description provided for @subProgress.
  ///
  /// In zh, this message translates to:
  /// **'已入库 {inLibrary}/{aired} 集'**
  String subProgress(int inLibrary, int aired);

  /// No description provided for @subMissing.
  ///
  /// In zh, this message translates to:
  /// **'缺 {list}'**
  String subMissing(String list);

  /// No description provided for @subPause.
  ///
  /// In zh, this message translates to:
  /// **'暂停订阅'**
  String get subPause;

  /// No description provided for @subResume.
  ///
  /// In zh, this message translates to:
  /// **'恢复订阅'**
  String get subResume;

  /// No description provided for @subSearchNow.
  ///
  /// In zh, this message translates to:
  /// **'立即搜索'**
  String get subSearchNow;

  /// No description provided for @subDelete.
  ///
  /// In zh, this message translates to:
  /// **'删除订阅'**
  String get subDelete;

  /// No description provided for @subDeleteConfirm.
  ///
  /// In zh, this message translates to:
  /// **'删除这个订阅？下载器里的种子与媒体库里的文件不动。'**
  String get subDeleteConfirm;

  /// No description provided for @subNextSearch.
  ///
  /// In zh, this message translates to:
  /// **'下次搜索 {time}'**
  String subNextSearch(String time);

  /// No description provided for @subLock.
  ///
  /// In zh, this message translates to:
  /// **'版本锁 {version}'**
  String subLock(String version);

  /// No description provided for @subLockPending.
  ///
  /// In zh, this message translates to:
  /// **'版本锁（按第一个下载的版本定）'**
  String get subLockPending;

  /// No description provided for @episodesTitle.
  ///
  /// In zh, this message translates to:
  /// **'剧集'**
  String get episodesTitle;

  /// No description provided for @epLibrary.
  ///
  /// In zh, this message translates to:
  /// **'已入库'**
  String get epLibrary;

  /// No description provided for @epDownloading.
  ///
  /// In zh, this message translates to:
  /// **'下载中'**
  String get epDownloading;

  /// No description provided for @epMissing.
  ///
  /// In zh, this message translates to:
  /// **'缺'**
  String get epMissing;

  /// No description provided for @epUpcoming.
  ///
  /// In zh, this message translates to:
  /// **'未播出'**
  String get epUpcoming;

  /// No description provided for @subTorrentsTitle.
  ///
  /// In zh, this message translates to:
  /// **'下载过的种子'**
  String get subTorrentsTitle;

  /// No description provided for @exploreMovie.
  ///
  /// In zh, this message translates to:
  /// **'电影'**
  String get exploreMovie;

  /// No description provided for @exploreTv.
  ///
  /// In zh, this message translates to:
  /// **'剧集'**
  String get exploreTv;

  /// No description provided for @exploreTrending.
  ///
  /// In zh, this message translates to:
  /// **'热门'**
  String get exploreTrending;

  /// No description provided for @explorePopular.
  ///
  /// In zh, this message translates to:
  /// **'流行'**
  String get explorePopular;

  /// No description provided for @exploreSearchHint.
  ///
  /// In zh, this message translates to:
  /// **'搜索电影或剧集'**
  String get exploreSearchHint;

  /// No description provided for @subscribe.
  ///
  /// In zh, this message translates to:
  /// **'订阅'**
  String get subscribe;

  /// No description provided for @subscribed.
  ///
  /// In zh, this message translates to:
  /// **'已订阅'**
  String get subscribed;

  /// No description provided for @inLibrary.
  ///
  /// In zh, this message translates to:
  /// **'已入库'**
  String get inLibrary;

  /// No description provided for @subscribeOk.
  ///
  /// In zh, this message translates to:
  /// **'已订阅 {title}'**
  String subscribeOk(String title);

  /// No description provided for @moreSites.
  ///
  /// In zh, this message translates to:
  /// **'站点'**
  String get moreSites;

  /// No description provided for @moreTasks.
  ///
  /// In zh, this message translates to:
  /// **'任务'**
  String get moreTasks;

  /// No description provided for @moreBrush.
  ///
  /// In zh, this message translates to:
  /// **'刷流'**
  String get moreBrush;

  /// No description provided for @moreDownloaders.
  ///
  /// In zh, this message translates to:
  /// **'下载器'**
  String get moreDownloaders;

  /// No description provided for @moreSettings.
  ///
  /// In zh, this message translates to:
  /// **'连接与设备'**
  String get moreSettings;

  /// No description provided for @moreAppearance.
  ///
  /// In zh, this message translates to:
  /// **'外观'**
  String get moreAppearance;

  /// No description provided for @moreGroupTools.
  ///
  /// In zh, this message translates to:
  /// **'功能'**
  String get moreGroupTools;

  /// No description provided for @moreGroupApp.
  ///
  /// In zh, this message translates to:
  /// **'本机'**
  String get moreGroupApp;

  /// No description provided for @moreStar.
  ///
  /// In zh, this message translates to:
  /// **'如果 pt-tools 对你有帮助，\n还请动动小手到 GitHub 点个 Star'**
  String get moreStar;

  /// No description provided for @moreStarCopied.
  ///
  /// In zh, this message translates to:
  /// **'打不开浏览器，仓库地址已复制'**
  String get moreStarCopied;

  /// No description provided for @appearanceTheme.
  ///
  /// In zh, this message translates to:
  /// **'主题'**
  String get appearanceTheme;

  /// No description provided for @appearanceFollowSystem.
  ///
  /// In zh, this message translates to:
  /// **'跟随系统'**
  String get appearanceFollowSystem;

  /// No description provided for @appearanceFollowSystemHelp.
  ///
  /// In zh, this message translates to:
  /// **'系统是浅色时用「明亮」，深色时用「暗黑」'**
  String get appearanceFollowSystemHelp;

  /// No description provided for @appearanceFollowing.
  ///
  /// In zh, this message translates to:
  /// **'正在跟随系统'**
  String get appearanceFollowing;

  /// No description provided for @themeLight.
  ///
  /// In zh, this message translates to:
  /// **'明亮'**
  String get themeLight;

  /// No description provided for @themeLightSub.
  ///
  /// In zh, this message translates to:
  /// **'白瓷'**
  String get themeLightSub;

  /// No description provided for @themeDark.
  ///
  /// In zh, this message translates to:
  /// **'暗黑'**
  String get themeDark;

  /// No description provided for @themeDarkSub.
  ///
  /// In zh, this message translates to:
  /// **'夜灯'**
  String get themeDarkSub;

  /// No description provided for @themeWarm.
  ///
  /// In zh, this message translates to:
  /// **'暖纸'**
  String get themeWarm;

  /// No description provided for @themeWarmSub.
  ///
  /// In zh, this message translates to:
  /// **'手稿'**
  String get themeWarmSub;

  /// No description provided for @themeGraphite.
  ///
  /// In zh, this message translates to:
  /// **'石墨'**
  String get themeGraphite;

  /// No description provided for @themeGraphiteSub.
  ///
  /// In zh, this message translates to:
  /// **'仪表'**
  String get themeGraphiteSub;

  /// No description provided for @siteDisabled.
  ///
  /// In zh, this message translates to:
  /// **'未启用'**
  String get siteDisabled;

  /// No description provided for @disabledSites.
  ///
  /// In zh, this message translates to:
  /// **'未启用的站点（{count}）'**
  String disabledSites(int count);

  /// No description provided for @noEnabledSites.
  ///
  /// In zh, this message translates to:
  /// **'没有启用的站点'**
  String get noEnabledSites;

  /// No description provided for @movieNotInLibrary.
  ///
  /// In zh, this message translates to:
  /// **'未入库'**
  String get movieNotInLibrary;

  /// No description provided for @loginDays.
  ///
  /// In zh, this message translates to:
  /// **'离封号还有 {days} 天'**
  String loginDays(int days);

  /// No description provided for @loginUnknown.
  ///
  /// In zh, this message translates to:
  /// **'没有访问记录'**
  String get loginUnknown;

  /// No description provided for @attend.
  ///
  /// In zh, this message translates to:
  /// **'签到'**
  String get attend;

  /// No description provided for @attendOk.
  ///
  /// In zh, this message translates to:
  /// **'签到完成'**
  String get attendOk;

  /// No description provided for @attendSigned.
  ///
  /// In zh, this message translates to:
  /// **'今天已签到'**
  String get attendSigned;

  /// No description provided for @attendFailed.
  ///
  /// In zh, this message translates to:
  /// **'签到失败'**
  String get attendFailed;

  /// No description provided for @attendPending.
  ///
  /// In zh, this message translates to:
  /// **'今天未签到'**
  String get attendPending;

  /// No description provided for @attendUnsupported.
  ///
  /// In zh, this message translates to:
  /// **'不支持签到'**
  String get attendUnsupported;

  /// No description provided for @unreadMessages.
  ///
  /// In zh, this message translates to:
  /// **'{count} 条未读'**
  String unreadMessages(int count);

  /// No description provided for @siteUserError.
  ///
  /// In zh, this message translates to:
  /// **'站点上的用户数据没读到：{message}'**
  String siteUserError(String message);

  /// No description provided for @noTasks.
  ///
  /// In zh, this message translates to:
  /// **'没有推送记录'**
  String get noTasks;

  /// No description provided for @taskPushed.
  ///
  /// In zh, this message translates to:
  /// **'已推送'**
  String get taskPushed;

  /// No description provided for @taskNotPushed.
  ///
  /// In zh, this message translates to:
  /// **'未推送'**
  String get taskNotPushed;

  /// No description provided for @taskCompleted.
  ///
  /// In zh, this message translates to:
  /// **'已完成'**
  String get taskCompleted;

  /// No description provided for @noBrush.
  ///
  /// In zh, this message translates to:
  /// **'没有刷流任务'**
  String get noBrush;

  /// No description provided for @brushDisabled.
  ///
  /// In zh, this message translates to:
  /// **'已停用'**
  String get brushDisabled;

  /// No description provided for @brushActive.
  ///
  /// In zh, this message translates to:
  /// **'在刷 {count} 个'**
  String brushActive(int count);

  /// No description provided for @brushToday.
  ///
  /// In zh, this message translates to:
  /// **'今天 ↑{up} ↓{down}'**
  String brushToday(String up, String down);

  /// No description provided for @brushTotal.
  ///
  /// In zh, this message translates to:
  /// **'累计 ↑{up} ↓{down}'**
  String brushTotal(String up, String down);

  /// No description provided for @brushPeriodDay.
  ///
  /// In zh, this message translates to:
  /// **'日'**
  String get brushPeriodDay;

  /// No description provided for @brushPeriodWeek.
  ///
  /// In zh, this message translates to:
  /// **'周'**
  String get brushPeriodWeek;

  /// No description provided for @brushPeriodMonth.
  ///
  /// In zh, this message translates to:
  /// **'月'**
  String get brushPeriodMonth;

  /// No description provided for @brushPeriodQuarter.
  ///
  /// In zh, this message translates to:
  /// **'季'**
  String get brushPeriodQuarter;

  /// No description provided for @brushPeriodYear.
  ///
  /// In zh, this message translates to:
  /// **'年'**
  String get brushPeriodYear;

  /// No description provided for @brushCurDay.
  ///
  /// In zh, this message translates to:
  /// **'今日'**
  String get brushCurDay;

  /// No description provided for @brushPrevDay.
  ///
  /// In zh, this message translates to:
  /// **'昨日'**
  String get brushPrevDay;

  /// No description provided for @brushCurWeek.
  ///
  /// In zh, this message translates to:
  /// **'本周'**
  String get brushCurWeek;

  /// No description provided for @brushPrevWeek.
  ///
  /// In zh, this message translates to:
  /// **'上周'**
  String get brushPrevWeek;

  /// No description provided for @brushCurMonth.
  ///
  /// In zh, this message translates to:
  /// **'本月'**
  String get brushCurMonth;

  /// No description provided for @brushPrevMonth.
  ///
  /// In zh, this message translates to:
  /// **'上月'**
  String get brushPrevMonth;

  /// No description provided for @brushCurQuarter.
  ///
  /// In zh, this message translates to:
  /// **'本季度'**
  String get brushCurQuarter;

  /// No description provided for @brushPrevQuarter.
  ///
  /// In zh, this message translates to:
  /// **'上季度'**
  String get brushPrevQuarter;

  /// No description provided for @brushCurYear.
  ///
  /// In zh, this message translates to:
  /// **'今年'**
  String get brushCurYear;

  /// No description provided for @brushPrevYear.
  ///
  /// In zh, this message translates to:
  /// **'去年'**
  String get brushPrevYear;

  /// No description provided for @brushWindowDay.
  ///
  /// In zh, this message translates to:
  /// **'最近 {count} 天'**
  String brushWindowDay(int count);

  /// No description provided for @brushWindowWeek.
  ///
  /// In zh, this message translates to:
  /// **'最近 {count} 周'**
  String brushWindowWeek(int count);

  /// No description provided for @brushWindowMonth.
  ///
  /// In zh, this message translates to:
  /// **'最近 {count} 个月'**
  String brushWindowMonth(int count);

  /// No description provided for @brushWindowQuarter.
  ///
  /// In zh, this message translates to:
  /// **'最近 {count} 个季度'**
  String brushWindowQuarter(int count);

  /// No description provided for @brushWindowYear.
  ///
  /// In zh, this message translates to:
  /// **'最近 {count} 年'**
  String brushWindowYear(int count);

  /// No description provided for @brushUpIn.
  ///
  /// In zh, this message translates to:
  /// **'{period}上传'**
  String brushUpIn(String period);

  /// No description provided for @brushDownIn.
  ///
  /// In zh, this message translates to:
  /// **'{period}下载'**
  String brushDownIn(String period);

  /// No description provided for @brushPrevValue.
  ///
  /// In zh, this message translates to:
  /// **'{period} {value}'**
  String brushPrevValue(String period, String value);

  /// No description provided for @brushPeriodRow.
  ///
  /// In zh, this message translates to:
  /// **'{period} ↑{up} ↓{down}'**
  String brushPeriodRow(String period, String up, String down);

  /// No description provided for @brushTrendTitle.
  ///
  /// In zh, this message translates to:
  /// **'{window}收益'**
  String brushTrendTitle(String window);

  /// No description provided for @brushTrendTotal.
  ///
  /// In zh, this message translates to:
  /// **'合计上传 {up}、下载 {down}'**
  String brushTrendTotal(String up, String down);

  /// No description provided for @brushTrendUp.
  ///
  /// In zh, this message translates to:
  /// **'上传 {value}'**
  String brushTrendUp(String value);

  /// No description provided for @brushTrendDetail.
  ///
  /// In zh, this message translates to:
  /// **'下载 {down} · 加入 {added} 个 · 删除 {removed} 个'**
  String brushTrendDetail(String down, int added, int removed);

  /// No description provided for @brushTrendCurrent.
  ///
  /// In zh, this message translates to:
  /// **'{when}（{period}）'**
  String brushTrendCurrent(String when, String period);

  /// No description provided for @brushTrendEmpty.
  ///
  /// In zh, this message translates to:
  /// **'{window}没有刷流收益'**
  String brushTrendEmpty(String window);

  /// No description provided for @brushTrendHint.
  ///
  /// In zh, this message translates to:
  /// **'点柱子或左右拖动，看每一段'**
  String get brushTrendHint;

  /// No description provided for @brushStatsFailed.
  ///
  /// In zh, this message translates to:
  /// **'收益统计读取失败'**
  String get brushStatsFailed;

  /// No description provided for @noDownloaders.
  ///
  /// In zh, this message translates to:
  /// **'没有启用的下载器'**
  String get noDownloaders;

  /// No description provided for @settingsConnection.
  ///
  /// In zh, this message translates to:
  /// **'连接'**
  String get settingsConnection;

  /// No description provided for @settingsVia.
  ///
  /// In zh, this message translates to:
  /// **'方式'**
  String get settingsVia;

  /// No description provided for @settingsEndpoint.
  ///
  /// In zh, this message translates to:
  /// **'地址'**
  String get settingsEndpoint;

  /// No description provided for @settingsHost.
  ///
  /// In zh, this message translates to:
  /// **'主机'**
  String get settingsHost;

  /// No description provided for @settingsReconnect.
  ///
  /// In zh, this message translates to:
  /// **'重新连接'**
  String get settingsReconnect;

  /// No description provided for @settingsDevice.
  ///
  /// In zh, this message translates to:
  /// **'这台设备'**
  String get settingsDevice;

  /// No description provided for @settingsPairedAt.
  ///
  /// In zh, this message translates to:
  /// **'配对于 {time}'**
  String settingsPairedAt(String time);

  /// No description provided for @settingsScopes.
  ///
  /// In zh, this message translates to:
  /// **'权限'**
  String get settingsScopes;

  /// No description provided for @scopeFull.
  ///
  /// In zh, this message translates to:
  /// **'完全控制'**
  String get scopeFull;

  /// No description provided for @scopeRead.
  ///
  /// In zh, this message translates to:
  /// **'只读'**
  String get scopeRead;

  /// No description provided for @settingsForget.
  ///
  /// In zh, this message translates to:
  /// **'忘掉这台主机'**
  String get settingsForget;

  /// No description provided for @forgetConfirm.
  ///
  /// In zh, this message translates to:
  /// **'忘掉以后要重新扫码配对。主机上的设备记录不会删除，需要的话在网页上撤销。'**
  String get forgetConfirm;

  /// No description provided for @moreAssistant.
  ///
  /// In zh, this message translates to:
  /// **'AI 助手'**
  String get moreAssistant;

  /// No description provided for @assistantTitle.
  ///
  /// In zh, this message translates to:
  /// **'AI 助手'**
  String get assistantTitle;

  /// No description provided for @assistantNew.
  ///
  /// In zh, this message translates to:
  /// **'新对话'**
  String get assistantNew;

  /// No description provided for @assistantHint.
  ///
  /// In zh, this message translates to:
  /// **'问点什么'**
  String get assistantHint;

  /// No description provided for @assistantSend.
  ///
  /// In zh, this message translates to:
  /// **'发送'**
  String get assistantSend;

  /// No description provided for @assistantStop.
  ///
  /// In zh, this message translates to:
  /// **'停止'**
  String get assistantStop;

  /// No description provided for @assistantVoiceStart.
  ///
  /// In zh, this message translates to:
  /// **'说话输入'**
  String get assistantVoiceStart;

  /// No description provided for @assistantVoiceStop.
  ///
  /// In zh, this message translates to:
  /// **'停止录音'**
  String get assistantVoiceStop;

  /// No description provided for @assistantVoiceRecording.
  ///
  /// In zh, this message translates to:
  /// **'正在录音 {time}，再点一下话筒停下'**
  String assistantVoiceRecording(String time);

  /// No description provided for @assistantVoiceTranscribing.
  ///
  /// In zh, this message translates to:
  /// **'正在识别…'**
  String get assistantVoiceTranscribing;

  /// No description provided for @assistantVoiceNoPermission.
  ///
  /// In zh, this message translates to:
  /// **'没有麦克风权限：在系统设置里允许 pt-tools 使用麦克风'**
  String get assistantVoiceNoPermission;

  /// No description provided for @assistantVoiceEmpty.
  ///
  /// In zh, this message translates to:
  /// **'没有听到说话'**
  String get assistantVoiceEmpty;

  /// No description provided for @assistantEmpty.
  ///
  /// In zh, this message translates to:
  /// **'可以问：「我的站点数据怎么样」「下载器现在有多少在下载」「搜一下 沙丘 2160p」'**
  String get assistantEmpty;

  /// No description provided for @assistantDisabled.
  ///
  /// In zh, this message translates to:
  /// **'AI 助手没有启用：在 pt-tools 网页的「系统 → AI 助手设置」里打开。'**
  String get assistantDisabled;

  /// No description provided for @assistantThinking.
  ///
  /// In zh, this message translates to:
  /// **'正在思考…'**
  String get assistantThinking;

  /// No description provided for @assistantWaitConfirm.
  ///
  /// In zh, this message translates to:
  /// **'等你确认上面的操作…'**
  String get assistantWaitConfirm;

  /// No description provided for @assistantTool.
  ///
  /// In zh, this message translates to:
  /// **'正在执行 {name}…'**
  String assistantTool(String name);

  /// No description provided for @assistantApprove.
  ///
  /// In zh, this message translates to:
  /// **'确认执行'**
  String get assistantApprove;

  /// No description provided for @assistantDeny.
  ///
  /// In zh, this message translates to:
  /// **'拒绝'**
  String get assistantDeny;

  /// No description provided for @assistantPending.
  ///
  /// In zh, this message translates to:
  /// **'等你确认'**
  String get assistantPending;

  /// No description provided for @assistantApproved.
  ///
  /// In zh, this message translates to:
  /// **'已确认'**
  String get assistantApproved;

  /// No description provided for @assistantDenied.
  ///
  /// In zh, this message translates to:
  /// **'已拒绝'**
  String get assistantDenied;

  /// No description provided for @assistantExpired.
  ///
  /// In zh, this message translates to:
  /// **'已过期'**
  String get assistantExpired;

  /// No description provided for @assistantReadOnly.
  ///
  /// In zh, this message translates to:
  /// **'这台设备只能查询：改动类操作要在网页上确认。'**
  String get assistantReadOnly;

  /// No description provided for @assistantDecided.
  ///
  /// In zh, this message translates to:
  /// **'这个操作已经处理过了'**
  String get assistantDecided;

  /// No description provided for @assistantPrivacy.
  ///
  /// In zh, this message translates to:
  /// **'对话与工具结果会发给所选的模型服务商'**
  String get assistantPrivacy;

  /// No description provided for @deleteHowTorrent.
  ///
  /// In zh, this message translates to:
  /// **'只删种子（保留数据）'**
  String get deleteHowTorrent;

  /// No description provided for @deleteHowData.
  ///
  /// In zh, this message translates to:
  /// **'下载器删除（连数据）'**
  String get deleteHowData;

  /// No description provided for @deleteHowDataDesc.
  ///
  /// In zh, this message translates to:
  /// **'库里是硬链接时，空间腾不出来'**
  String get deleteHowDataDesc;

  /// No description provided for @deleteHowPurge.
  ///
  /// In zh, this message translates to:
  /// **'彻底删除'**
  String get deleteHowPurge;

  /// No description provided for @deleteHowPurgeDesc.
  ///
  /// In zh, this message translates to:
  /// **'连它整理进库的文件与其他位置的硬链接一起删，把空间腾出来；先看一遍要删的再确认'**
  String get deleteHowPurgeDesc;

  /// No description provided for @deleteNext.
  ///
  /// In zh, this message translates to:
  /// **'下一步'**
  String get deleteNext;

  /// No description provided for @purgeTitle.
  ///
  /// In zh, this message translates to:
  /// **'彻底删除'**
  String get purgeTitle;

  /// No description provided for @purgeQueued.
  ///
  /// In zh, this message translates to:
  /// **'正在排队查找其他位置的硬链接…'**
  String get purgeQueued;

  /// No description provided for @purgeScanning.
  ///
  /// In zh, this message translates to:
  /// **'正在查找其他位置的硬链接：已看 {count} 个文件…'**
  String purgeScanning(int count);

  /// No description provided for @purgeScanFailed.
  ///
  /// In zh, this message translates to:
  /// **'查找失败：{message}'**
  String purgeScanFailed(String message);

  /// No description provided for @purgeRescan.
  ///
  /// In zh, this message translates to:
  /// **'重新查找'**
  String get purgeRescan;

  /// No description provided for @purgeSectionTorrents.
  ///
  /// In zh, this message translates to:
  /// **'种子与下载数据'**
  String get purgeSectionTorrents;

  /// No description provided for @purgeDeleteData.
  ///
  /// In zh, this message translates to:
  /// **'删除种子和下载数据'**
  String get purgeDeleteData;

  /// No description provided for @purgeStay.
  ///
  /// In zh, this message translates to:
  /// **'保留种子和下载数据'**
  String get purgeStay;

  /// No description provided for @purgeShared.
  ///
  /// In zh, this message translates to:
  /// **'只删种子，保留共用的下载数据'**
  String get purgeShared;

  /// No description provided for @purgeConflict.
  ///
  /// In zh, this message translates to:
  /// **'库文件和要保留的下载数据在同一位置，无法彻底删除。请核对「{names}」和共用这份数据的种子'**
  String purgeConflict(String names);

  /// No description provided for @purgeRelated.
  ///
  /// In zh, this message translates to:
  /// **'辅种 · {name}'**
  String purgeRelated(String name);

  /// No description provided for @purgeUses.
  ///
  /// In zh, this message translates to:
  /// **'用着同一份文件：{names}'**
  String purgeUses(String names);

  /// No description provided for @purgeProtected.
  ///
  /// In zh, this message translates to:
  /// **'受保护：{reason}'**
  String purgeProtected(String reason);

  /// No description provided for @purgeForce.
  ///
  /// In zh, this message translates to:
  /// **'仍然删除'**
  String get purgeForce;

  /// No description provided for @purgeGone.
  ///
  /// In zh, this message translates to:
  /// **'已经不在下载器里了'**
  String get purgeGone;

  /// No description provided for @purgeSectionFiles.
  ///
  /// In zh, this message translates to:
  /// **'库里的文件'**
  String get purgeSectionFiles;

  /// No description provided for @purgeNoFiles.
  ///
  /// In zh, this message translates to:
  /// **'这个种子没有整理进库的文件'**
  String get purgeNoFiles;

  /// No description provided for @purgeSectionExtras.
  ///
  /// In zh, this message translates to:
  /// **'其他位置的硬链接'**
  String get purgeSectionExtras;

  /// No description provided for @purgeExtrasFound.
  ///
  /// In zh, this message translates to:
  /// **'找到 {count} 个（{size}），一起删'**
  String purgeExtrasFound(int count, String size);

  /// No description provided for @purgeNoExtras.
  ///
  /// In zh, this message translates to:
  /// **'没有其他待删的硬链接'**
  String get purgeNoExtras;

  /// No description provided for @purgeExtrasKept.
  ///
  /// In zh, this message translates to:
  /// **'找到 {count} 个（{size}），本次全部保留'**
  String purgeExtrasKept(int count, String size);

  /// No description provided for @purgeExtrasKeptSome.
  ///
  /// In zh, this message translates to:
  /// **'找到 {count} 个（{size}），删其中 {deleted} 个，保留 {kept} 个'**
  String purgeExtrasKeptSome(int count, String size, int deleted, int kept);

  /// No description provided for @purgeExtraUnverified.
  ///
  /// In zh, this message translates to:
  /// **'{path}（不删：未能核实关联种子）'**
  String purgeExtraUnverified(String path);

  /// No description provided for @purgeExtrasBlocked.
  ///
  /// In zh, this message translates to:
  /// **'找到 {count} 个（{size}），本次无法删除'**
  String purgeExtrasBlocked(int count, String size);

  /// No description provided for @purgeExtrasSome.
  ///
  /// In zh, this message translates to:
  /// **'找到 {count} 个（{size}），删其中 {deleted} 个，{kept} 个还有种子在用、不删'**
  String purgeExtrasSome(int count, String size, int deleted, int kept);

  /// No description provided for @purgeExtrasAllHeld.
  ///
  /// In zh, this message translates to:
  /// **'找到 {count} 个（{size}），都还有种子在用，不删'**
  String purgeExtrasAllHeld(int count, String size);

  /// No description provided for @purgeExtraHeld.
  ///
  /// In zh, this message translates to:
  /// **'{path}（不删：还有种子在用）'**
  String purgeExtraHeld(String path);

  /// No description provided for @purgeUnseen.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个文件还有 {links} 个链接在 pt-tools 看不到的地方，删完也腾不出这些文件的空间'**
  String purgeUnseen(int count, int links);

  /// No description provided for @purgeKept.
  ///
  /// In zh, this message translates to:
  /// **'{count} 个文件是别的整理记录在用的（{labels}），不删、空间也腾不出来：要删到它的条目详情里删'**
  String purgeKept(int count, String labels);

  /// No description provided for @purgePartial.
  ///
  /// In zh, this message translates to:
  /// **'也用着这些文件 · {name}'**
  String purgePartial(String name);

  /// No description provided for @purgePartialDesc.
  ///
  /// In zh, this message translates to:
  /// **'另外还有 {count} 个别的文件（{size}），不删，它用着的链接也不删'**
  String purgePartialDesc(int count, String size);

  /// No description provided for @purgeBlocked.
  ///
  /// In zh, this message translates to:
  /// **'这次彻底删除做不了：{reasons}。恢复以后重新查找'**
  String purgeBlocked(String reasons);

  /// No description provided for @purgeFileKept.
  ///
  /// In zh, this message translates to:
  /// **'不删：{note}'**
  String purgeFileKept(String note);

  /// No description provided for @purgeKeepData.
  ///
  /// In zh, this message translates to:
  /// **'删的时候只删种子、数据留着：{reason}'**
  String purgeKeepData(String reason);

  /// No description provided for @purgeUnsupported.
  ///
  /// In zh, this message translates to:
  /// **'这个系统上找不了其他硬链接：只删库里的文件与种子'**
  String get purgeUnsupported;

  /// No description provided for @purgeIncomplete.
  ///
  /// In zh, this message translates to:
  /// **'没找完（文件太多或用时太长）：没找到的链接不会删'**
  String get purgeIncomplete;

  /// No description provided for @purgeUnknown.
  ///
  /// In zh, this message translates to:
  /// **'可能在用这些文件的种子（{names}）不删，它们涉及的链接也不删'**
  String purgeUnknown(String names);

  /// No description provided for @purgeSectionSubs.
  ///
  /// In zh, this message translates to:
  /// **'订阅'**
  String get purgeSectionSubs;

  /// No description provided for @purgePauseSubs.
  ///
  /// In zh, this message translates to:
  /// **'暂停下载过它的订阅'**
  String get purgePauseSubs;

  /// No description provided for @purgePauseSubsDesc.
  ///
  /// In zh, this message translates to:
  /// **'不暂停的话，删掉的集会被当成缺的再去下'**
  String get purgePauseSubsDesc;

  /// No description provided for @purgeRun.
  ///
  /// In zh, this message translates to:
  /// **'彻底删除'**
  String get purgeRun;

  /// No description provided for @purgeStale.
  ///
  /// In zh, this message translates to:
  /// **'查找以后种子或库里的文件变了，已经重新查找'**
  String get purgeStale;

  /// No description provided for @purgeGoneScan.
  ///
  /// In zh, this message translates to:
  /// **'查找结果不在了（只留 30 分钟），已经重新查找'**
  String get purgeGoneScan;

  /// No description provided for @purgeDoneAll.
  ///
  /// In zh, this message translates to:
  /// **'删完了，{count} 步都做成了'**
  String purgeDoneAll(int count);

  /// No description provided for @purgeDoneSome.
  ///
  /// In zh, this message translates to:
  /// **'{count} 步没做成，原因写在下面；做成了的不受影响'**
  String purgeDoneSome(int count);

  /// No description provided for @purgeDoneSkipped.
  ///
  /// In zh, this message translates to:
  /// **'删完了，{count} 步都做成了；另外 {skipped} 个链接没删，原因写在下面'**
  String purgeDoneSkipped(int count, int skipped);

  /// No description provided for @purgeFreed.
  ///
  /// In zh, this message translates to:
  /// **'腾出了 {size}'**
  String purgeFreed(String size);

  /// No description provided for @purgeNotFreed.
  ///
  /// In zh, this message translates to:
  /// **'没有腾出空间'**
  String get purgeNotFreed;

  /// No description provided for @purgeLeftRemaining.
  ///
  /// In zh, this message translates to:
  /// **'{name}：还有 {count} 个路径没删，空间没腾出来'**
  String purgeLeftRemaining(String name, int count);

  /// No description provided for @purgeLeftUnseen.
  ///
  /// In zh, this message translates to:
  /// **'{name}：还有 {count} 个链接在看不到的地方，空间没腾出来'**
  String purgeLeftUnseen(String name, int count);

  /// No description provided for @purgeStepSubscription.
  ///
  /// In zh, this message translates to:
  /// **'订阅'**
  String get purgeStepSubscription;

  /// No description provided for @purgeStepTorrent.
  ///
  /// In zh, this message translates to:
  /// **'种子'**
  String get purgeStepTorrent;

  /// No description provided for @purgeStepFile.
  ///
  /// In zh, this message translates to:
  /// **'库文件'**
  String get purgeStepFile;

  /// No description provided for @purgeStepLinks.
  ///
  /// In zh, this message translates to:
  /// **'硬链接'**
  String get purgeStepLinks;

  /// No description provided for @purgeClose.
  ///
  /// In zh, this message translates to:
  /// **'完成'**
  String get purgeClose;
}

class _SDelegate extends LocalizationsDelegate<S> {
  const _SDelegate();

  @override
  Future<S> load(Locale locale) {
    return SynchronousFuture<S>(lookupS(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en', 'zh'].contains(locale.languageCode);

  @override
  bool shouldReload(_SDelegate old) => false;
}

S lookupS(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return SEn();
    case 'zh':
      return SZh();
  }

  throw FlutterError(
    'S.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
