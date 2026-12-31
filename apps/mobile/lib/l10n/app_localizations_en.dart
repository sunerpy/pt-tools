// ignore: unused_import
import 'package:intl/intl.dart' as intl;

import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class SEn extends S {
  SEn([String locale = 'en']) : super(locale);

  @override
  String get mobileNoBaseline => 'No comparable snapshots for this period yet';

  @override
  String get mobileEditor => 'Edit';

  @override
  String get mobileAdd => 'Add';

  @override
  String get mobileUpgrade => 'Update pt-tools on the host to use this feature';

  @override
  String get mobileDiscard => 'Discard changes';

  @override
  String get mobileDiscardBody => 'You have unsaved changes. Leave this page?';

  @override
  String get mobileKeep => 'Keep editing';

  @override
  String get mobileUnsupported => 'This feature is available on Android';

  @override
  String get mobileSaved => 'Image saved';

  @override
  String get mobileShare => 'Share stats poster';

  @override
  String get mobilePeriod => 'Period';

  @override
  String get mobileWeek => 'This week';

  @override
  String get mobileMonth => 'This month';

  @override
  String get mobileRuns => 'Run history';

  @override
  String get brushRunRunning => 'Running';

  @override
  String get brushRunOk => 'Succeeded';

  @override
  String get brushRunPartial => 'Partly failed';

  @override
  String get brushRunFailed => 'Failed';

  @override
  String get brushRunInterrupted => 'Interrupted';

  @override
  String get brushStepList => 'List';

  @override
  String get brushStepReject => 'Rejected';

  @override
  String get brushStepAdd => 'Added';

  @override
  String get brushStepRemove => 'Removed';

  @override
  String get brushStepGone => 'Gone';

  @override
  String get brushStepSkip => 'Skipped';

  @override
  String get brushStepStop => 'Stopped';

  @override
  String get brushStepError => 'Error';

  @override
  String get brushStepInfo => 'Info';

  @override
  String get brushStepPause => 'Paused';

  @override
  String get brushStepResume => 'Resumed';

  @override
  String get mobileEnable => 'Enable';

  @override
  String get mobileDisable => 'Disable';

  @override
  String get mobileDeleteBrush => 'Delete this brush task?';

  @override
  String get mobileSkipped => 'Skip episode';

  @override
  String get mobileUnlock => 'Unlock version';

  @override
  String get mobileRestore => 'Resume tracking';

  @override
  String get mobileRefresh => 'Refresh data';

  @override
  String get appTitle => 'pt-tools';

  @override
  String get retry => 'Retry';

  @override
  String get cancel => 'Cancel';

  @override
  String get paste => 'Paste';

  @override
  String get actions => 'Actions';

  @override
  String get empty => 'Nothing here';

  @override
  String errorPrefix(String message) {
    return 'Something went wrong: $message';
  }

  @override
  String get navOverview => 'Overview';

  @override
  String get navTorrents => 'Torrents';

  @override
  String get navSearch => 'Search';

  @override
  String get navMedia => 'Media';

  @override
  String get navMore => 'More';

  @override
  String get connConnecting => 'Connecting…';

  @override
  String get connOnline => 'Connected';

  @override
  String connFailed(String message) {
    return 'Can\'t connect: $message';
  }

  @override
  String get connRevoked => 'This device was revoked. Pair it again.';

  @override
  String get connKeyRotated =>
      'The host\'s keys changed. Pair this device again.';

  @override
  String get connDisabled => 'Remote access is turned off on the host';

  @override
  String get connOffline => 'Not connected';

  @override
  String get repair => 'Pair again';

  @override
  String get viaDirect => 'Direct';

  @override
  String get viaRelay => 'Relay';

  @override
  String get pairTitle => 'Pair with pt-tools';

  @override
  String get pairIntro =>
      'In pt-tools, open System → Remote access → Add device, then scan the QR code or paste the link below.';

  @override
  String get pairScan => 'Scan QR code';

  @override
  String get pairLinkLabel => 'Pairing link';

  @override
  String get pairNameLabel => 'Device name';

  @override
  String get pairNameDefault => 'My phone';

  @override
  String get pairButton => 'Pair';

  @override
  String get pairWorking => 'Pairing…';

  @override
  String pairInvalidLink(String message) {
    return 'That link isn\'t valid: $message';
  }

  @override
  String get pairUpgrade =>
      'This pairing link needs a newer version of the app';

  @override
  String pairSaveFailed(String error, String name) {
    return 'The host has added this device, but saving it to the phone\'s secure storage failed ($error). Revoke \"$name\" in the web UI, then pair again.';
  }

  @override
  String get pairPrivacy =>
      'Connections are end-to-end encrypted: a relay only forwards traffic and cannot read it. This device\'s private key never leaves the phone.';

  @override
  String get scanTitle => 'Scan the pairing QR code';

  @override
  String get scanUnavailable =>
      'Scanning isn\'t available on this device. Go back and paste the link.';

  @override
  String hostVersion(String version) {
    return 'pt-tools $version';
  }

  @override
  String apiLevelMismatch(int level, int supported) {
    return 'The host uses App API level $level; this app supports $supported. Please update.';
  }

  @override
  String get kpiUploaded => 'Uploaded';

  @override
  String get kpiDownloaded => 'Billed download';

  @override
  String get kpiRatio => 'Ratio';

  @override
  String get kpiBonus => 'Bonus';

  @override
  String perHour(String value) {
    return '$value per hour';
  }

  @override
  String get kpiSeeding => 'Seeding';

  @override
  String get kpiUnread => 'Unread messages';

  @override
  String siteCount(int count) {
    return '$count sites';
  }

  @override
  String get todayTitle => 'Today';

  @override
  String todayError(String message) {
    return 'Today\'s numbers aren\'t available: $message';
  }

  @override
  String get todayBySite => 'By site';

  @override
  String get todayBilledNote =>
      '↓ is the download the sites bill (after promotions, counted toward ratio), not the amount actually transferred. Daily snapshots keep only this figure.';

  @override
  String billedDownloaded(String size) {
    return '↓$size (billed)';
  }

  @override
  String get downloadersTitle => 'Downloaders';

  @override
  String get downloaderUnreachable => 'Unreachable';

  @override
  String freeSpace(String size) {
    return '$size free';
  }

  @override
  String get seedingTitle => 'Downloader seeding';

  @override
  String seedingCountSize(int count, String size) {
    return '$count · $size';
  }

  @override
  String seedingIdle(int count, String size) {
    return '$count more completed but not seeding ($size)';
  }

  @override
  String get seedingFailed => 'Could not read what the downloaders are seeding';

  @override
  String get seedingNote =>
      'Only torrents whose state is seeding count. A reseed and its original torrent share one copy of the data but count once each here, the same way sites report seeding size, so the total is larger than the disk space actually used.';

  @override
  String get guardTitle => 'Ratio guard tripped';

  @override
  String get guardIntro =>
      'These sites have stopped adding downloads, and their downloading torrents are paused. Find out why the billed download grew before resuming.';

  @override
  String get guardSignalBillable => 'Unusual billed download';

  @override
  String get guardSignalRatioDrop => 'Ratio dropping fast';

  @override
  String guardTrippedAt(String signal, String time) {
    return '$signal · tripped $time';
  }

  @override
  String guardPaused(int count) {
    return 'Torrents paused by the guard: $count';
  }

  @override
  String get guardResume => 'Resume';

  @override
  String guardResumeTitle(String site) {
    return 'Resume the ratio guard for $site?';
  }

  @override
  String guardResumeBody(String site) {
    return 'After resuming, brush tasks, RSS, waiting for free, subscriptions and manual pushes can add downloads from $site again, and the guard measures again from the time of the resume. Find out why the billed download grew first.';
  }

  @override
  String guardResumeTorrents(int count) {
    return 'Also start the torrents the guard paused ($count)';
  }

  @override
  String get guardResumeKeepNote =>
      'If unchecked, they stay paused and the guard no longer manages them.';

  @override
  String get guardReadOnly =>
      'This device is read-only. Resume it in the web UI under Global settings → Ratio guard.';

  @override
  String get guardFailed => 'Could not read the ratio guard state';

  @override
  String get guardResumed => 'Resumed';

  @override
  String updatedAt(String time) {
    return 'Site data updated $time';
  }

  @override
  String get torrentsAll => 'All';

  @override
  String get stateDownloading => 'Downloading';

  @override
  String get stateSeeding => 'Seeding';

  @override
  String get statePaused => 'Paused';

  @override
  String get stateStopped => 'Stopped';

  @override
  String get stateQueued => 'Queued';

  @override
  String get stateChecking => 'Checking';

  @override
  String get stateError => 'Error';

  @override
  String get searchTorrentsHint => 'Filter by title';

  @override
  String get noTorrents => 'No torrents in your downloaders';

  @override
  String get actionPause => 'Pause';

  @override
  String get actionResume => 'Resume';

  @override
  String get actionDelete => 'Delete';

  @override
  String get deleteTitle => 'Delete this torrent?';

  @override
  String get deleteWithFiles => 'Also delete downloaded data';

  @override
  String actionDone(int ok, int failed) {
    return '$ok succeeded, $failed failed';
  }

  @override
  String torrentFailures(int count) {
    return '$count downloader(s) couldn\'t be read; the list is incomplete';
  }

  @override
  String etaLabel(String eta) {
    return 'ETA $eta';
  }

  @override
  String get searchHint => 'Search torrents on your sites';

  @override
  String get searchIntro =>
      'Type a keyword to search all enabled sites at once';

  @override
  String get searchFreeOnly => 'Free only';

  @override
  String get searchNoResults => 'No results';

  @override
  String searchSites(int count, int ms) {
    return '$count sites · $ms ms';
  }

  @override
  String searchErrors(int count) {
    return '$count site(s) failed';
  }

  @override
  String get pushTitle => 'Send to downloader';

  @override
  String get pushDefault => 'Default downloader';

  @override
  String pushOk(String downloader) {
    return 'Sent to $downloader';
  }

  @override
  String get pushSkipped => 'The downloader already has this torrent';

  @override
  String pushBlocked(String message) {
    return 'Not sent: $message';
  }

  @override
  String get pushDownloader => 'Downloader';

  @override
  String get pushSavePath => 'Save directory';

  @override
  String get pushSavePathHint =>
      'Leave empty to use the downloader\'s default directory';

  @override
  String get pushPathDefault => 'Downloader default';

  @override
  String pushDirsFailed(String message) {
    return 'Couldn\'t read the preset directories: $message';
  }

  @override
  String get pushCategory => 'Category';

  @override
  String get pushCategoryHint => 'Leave empty for no category';

  @override
  String get pushNoCategory =>
      'Transmission has no categories; use tags to group torrents';

  @override
  String get pushTags => 'Tags';

  @override
  String get pushTagsHint => 'New tags, separated by commas';

  @override
  String get pushTagAdd => 'Add these tags';

  @override
  String get pushLabelsLoading =>
      'Reading categories and tags from the downloader…';

  @override
  String pushLabelsFailed(String message) {
    return 'Couldn\'t read categories and tags: $message';
  }

  @override
  String get pushSubmit => 'Send';

  @override
  String get sortTitle => 'Sort';

  @override
  String get sortDescending => 'Descending';

  @override
  String get sortAscending => 'Ascending';

  @override
  String get sortDefaultOrder => 'Default order';

  @override
  String get sortAddedAt => 'Date added';

  @override
  String get sortCompletedAt => 'Date completed';

  @override
  String get sortName => 'Title';

  @override
  String get sortSize => 'Size';

  @override
  String get sortProgress => 'Progress';

  @override
  String get sortRatio => 'Ratio';

  @override
  String get sortUploadSpeed => 'Upload speed';

  @override
  String get sortDownloadSpeed => 'Download speed';

  @override
  String get sortEta => 'Time left';

  @override
  String get sortSeeds => 'Seeders';

  @override
  String get sortState => 'State';

  @override
  String get sortUploadedAt => 'Published';

  @override
  String get sortLeechers => 'Leechers';

  @override
  String get sortSnatched => 'Snatched';

  @override
  String get defaultBadge => 'Default';

  @override
  String get free => 'Free';

  @override
  String get hr => 'H&R';

  @override
  String get tabSubscriptions => 'Subscriptions';

  @override
  String get tabHistory => 'Recently added';

  @override
  String get tabExplore => 'Explore';

  @override
  String get noSubscriptions => 'No subscriptions yet; subscribe from Explore';

  @override
  String get noHistory => 'Nothing organized yet';

  @override
  String get tabLibrary => 'Library';

  @override
  String get noLibraries => 'No enabled libraries';

  @override
  String get libraryEmpty => 'Nothing has been organized into this library';

  @override
  String get librarySearchHint => 'Search titles';

  @override
  String libraryEpisodes(int count) {
    return '$count episode(s)';
  }

  @override
  String libraryFiles(int count) {
    return '$count file(s)';
  }

  @override
  String get subActive => 'Active';

  @override
  String get subPaused => 'Paused';

  @override
  String get subPending => 'Pending';

  @override
  String get subDone => 'Done';

  @override
  String get subUpgrade => 'Upgrade';

  @override
  String subProgress(int inLibrary, int aired) {
    return '$inLibrary/$aired episodes in library';
  }

  @override
  String subMissing(String list) {
    return 'Missing $list';
  }

  @override
  String get subPause => 'Pause';

  @override
  String get subResume => 'Resume';

  @override
  String get subSearchNow => 'Search now';

  @override
  String get subDelete => 'Delete subscription';

  @override
  String get subDeleteConfirm =>
      'Delete this subscription? Torrents in your downloaders and files in your library are kept.';

  @override
  String subNextSearch(String time) {
    return 'Next search $time';
  }

  @override
  String subLock(String version) {
    return 'Version lock $version';
  }

  @override
  String get subLockPending => 'Version lock (set by the first download)';

  @override
  String get episodesTitle => 'Episodes';

  @override
  String get epLibrary => 'In library';

  @override
  String get epDownloading => 'Downloading';

  @override
  String get epMissing => 'Missing';

  @override
  String get epUpcoming => 'Not aired';

  @override
  String get subTorrentsTitle => 'Downloaded torrents';

  @override
  String get exploreMovie => 'Movies';

  @override
  String get exploreTv => 'TV';

  @override
  String get exploreTrending => 'Trending';

  @override
  String get explorePopular => 'Popular';

  @override
  String get exploreSearchHint => 'Search movies or TV';

  @override
  String get subscribe => 'Subscribe';

  @override
  String get subscribed => 'Subscribed';

  @override
  String get inLibrary => 'In library';

  @override
  String subscribeOk(String title) {
    return 'Subscribed to $title';
  }

  @override
  String get moreSites => 'Sites';

  @override
  String get moreTasks => 'Tasks';

  @override
  String get moreBrush => 'Brush';

  @override
  String get moreDownloaders => 'Downloaders';

  @override
  String get moreSettings => 'Connection & device';

  @override
  String get moreAppearance => 'Appearance';

  @override
  String get moreGroupTools => 'Features';

  @override
  String get moreGroupApp => 'This phone';

  @override
  String get moreStar =>
      'If pt-tools helps you,\nplease give it a star on GitHub';

  @override
  String get moreStarCopied =>
      'Could not open a browser. The repository link is copied.';

  @override
  String get appearanceTheme => 'Theme';

  @override
  String get appearanceFollowSystem => 'Follow system';

  @override
  String get appearanceFollowSystemHelp =>
      'Light when the system is light, Dark when it is dark';

  @override
  String get appearanceFollowing => 'Following the system';

  @override
  String get themeLight => 'Light';

  @override
  String get themeLightSub => 'Porcelain';

  @override
  String get themeDark => 'Dark';

  @override
  String get themeDarkSub => 'Night';

  @override
  String get themeWarm => 'Warm';

  @override
  String get themeWarmSub => 'Manuscript';

  @override
  String get themeGraphite => 'Graphite';

  @override
  String get themeGraphiteSub => 'Instrument';

  @override
  String get siteDisabled => 'Disabled';

  @override
  String disabledSites(int count) {
    return 'Disabled sites ($count)';
  }

  @override
  String get noEnabledSites => 'No sites enabled';

  @override
  String get movieNotInLibrary => 'Not in library';

  @override
  String loginDays(int days) {
    return '$days days before the inactivity limit';
  }

  @override
  String get loginUnknown => 'No visit recorded';

  @override
  String get attend => 'Check in';

  @override
  String get attendOk => 'Checked in';

  @override
  String get attendSigned => 'Checked in today';

  @override
  String get attendFailed => 'Check-in failed';

  @override
  String get attendPending => 'Not checked in today';

  @override
  String get attendUnsupported => 'Check-in not supported';

  @override
  String unreadMessages(int count) {
    return '$count unread';
  }

  @override
  String siteUserError(String message) {
    return 'Couldn\'t read user data from the sites: $message';
  }

  @override
  String get noTasks => 'No tasks yet';

  @override
  String get taskPushed => 'Sent';

  @override
  String get taskNotPushed => 'Not sent';

  @override
  String get taskCompleted => 'Completed';

  @override
  String get noBrush => 'No brush tasks';

  @override
  String get brushDisabled => 'Disabled';

  @override
  String brushActive(int count) {
    return '$count active';
  }

  @override
  String brushToday(String up, String down) {
    return 'Today ↑$up ↓$down';
  }

  @override
  String brushTotal(String up, String down) {
    return 'Total ↑$up ↓$down';
  }

  @override
  String get brushPeriodDay => 'Day';

  @override
  String get brushPeriodWeek => 'Week';

  @override
  String get brushPeriodMonth => 'Month';

  @override
  String get brushPeriodQuarter => 'Quarter';

  @override
  String get brushPeriodYear => 'Year';

  @override
  String get brushCurDay => 'Today';

  @override
  String get brushPrevDay => 'Yesterday';

  @override
  String get brushCurWeek => 'This week';

  @override
  String get brushPrevWeek => 'Last week';

  @override
  String get brushCurMonth => 'This month';

  @override
  String get brushPrevMonth => 'Last month';

  @override
  String get brushCurQuarter => 'This quarter';

  @override
  String get brushPrevQuarter => 'Last quarter';

  @override
  String get brushCurYear => 'This year';

  @override
  String get brushPrevYear => 'Last year';

  @override
  String brushWindowDay(int count) {
    return 'the last $count days';
  }

  @override
  String brushWindowWeek(int count) {
    return 'the last $count weeks';
  }

  @override
  String brushWindowMonth(int count) {
    return 'the last $count months';
  }

  @override
  String brushWindowQuarter(int count) {
    return 'the last $count quarters';
  }

  @override
  String brushWindowYear(int count) {
    return 'the last $count years';
  }

  @override
  String brushUpIn(String period) {
    return 'Upload · $period';
  }

  @override
  String brushDownIn(String period) {
    return 'Download · $period';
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
    return 'Upload in $window';
  }

  @override
  String brushTrendTotal(String up, String down) {
    return 'Total $up up, $down down';
  }

  @override
  String brushTrendUp(String value) {
    return 'Upload $value';
  }

  @override
  String brushTrendDetail(String down, int added, int removed) {
    return 'Download $down · $added added · $removed removed';
  }

  @override
  String brushTrendCurrent(String when, String period) {
    return '$when ($period)';
  }

  @override
  String brushTrendEmpty(String window) {
    return 'No brush upload in $window';
  }

  @override
  String get brushTrendHint => 'Tap or drag across the bars to see each period';

  @override
  String get brushStatsFailed => 'Could not load the statistics';

  @override
  String get noDownloaders => 'No downloaders enabled';

  @override
  String get settingsConnection => 'Connection';

  @override
  String get settingsVia => 'Via';

  @override
  String get settingsEndpoint => 'Address';

  @override
  String get settingsHost => 'Host';

  @override
  String get settingsReconnect => 'Reconnect';

  @override
  String get settingsDevice => 'This device';

  @override
  String settingsPairedAt(String time) {
    return 'Paired $time';
  }

  @override
  String get settingsScopes => 'Permissions';

  @override
  String get scopeFull => 'Full control';

  @override
  String get scopeRead => 'Read-only';

  @override
  String get settingsForget => 'Forget this host';

  @override
  String get forgetConfirm =>
      'You\'ll need to scan again to pair. The device record stays on the host; revoke it in the web UI if needed.';

  @override
  String get moreAssistant => 'AI assistant';

  @override
  String get assistantTitle => 'AI assistant';

  @override
  String get assistantNew => 'New conversation';

  @override
  String get assistantHint => 'Ask something';

  @override
  String get assistantSend => 'Send';

  @override
  String get assistantStop => 'Stop';

  @override
  String get assistantVoiceStart => 'Voice input';

  @override
  String get assistantVoiceStop => 'Stop recording';

  @override
  String assistantVoiceRecording(String time) {
    return 'Recording $time, tap the mic again to stop';
  }

  @override
  String get assistantVoiceTranscribing => 'Transcribing…';

  @override
  String get assistantVoiceNoPermission =>
      'No microphone access: allow pt-tools to use the microphone in system settings';

  @override
  String get assistantVoiceEmpty => 'No speech heard';

  @override
  String get assistantEmpty =>
      'Try: \"How are my sites doing?\", \"How many torrents are downloading?\", \"Search for Dune 2160p\"';

  @override
  String get assistantDisabled =>
      'The AI assistant is off. Turn it on in pt-tools under System → AI assistant settings.';

  @override
  String get assistantThinking => 'Thinking…';

  @override
  String get assistantWaitConfirm => 'Waiting for you to confirm…';

  @override
  String assistantTool(String name) {
    return 'Running $name…';
  }

  @override
  String get assistantApprove => 'Confirm';

  @override
  String get assistantDeny => 'Deny';

  @override
  String get assistantPending => 'Needs confirmation';

  @override
  String get assistantApproved => 'Confirmed';

  @override
  String get assistantDenied => 'Denied';

  @override
  String get assistantExpired => 'Expired';

  @override
  String get assistantReadOnly =>
      'This device is read-only: confirm changes in the web UI.';

  @override
  String get assistantDecided => 'That action was already handled';

  @override
  String get assistantPrivacy =>
      'The conversation and tool results are sent to the chosen model provider';

  @override
  String get deleteHowTorrent => 'Torrent only (keep the data)';

  @override
  String get deleteHowData => 'Downloader delete (with the data)';

  @override
  String get deleteHowDataDesc =>
      'If the library files are hard links, no space comes back';

  @override
  String get deleteHowPurge => 'Delete completely';

  @override
  String get deleteHowPurgeDesc =>
      'Also deletes the files it organised into the library and its other hard links so the space comes back; you review the list before confirming';

  @override
  String get deleteNext => 'Next';

  @override
  String get purgeTitle => 'Delete completely';

  @override
  String get purgeQueued => 'Waiting to look for other hard links…';

  @override
  String purgeScanning(int count) {
    return 'Looking for other hard links: $count files checked…';
  }

  @override
  String purgeScanFailed(String message) {
    return 'Search failed: $message';
  }

  @override
  String get purgeRescan => 'Search again';

  @override
  String get purgeSectionTorrents => 'Torrents and downloaded data';

  @override
  String get purgeDeleteData => 'Delete the torrent and its data';

  @override
  String get purgeStay => 'Keep the torrent and its data';

  @override
  String get purgeShared => 'Delete only the torrent and keep the shared data';

  @override
  String purgeConflict(String names) {
    return 'A library file is also download data that must be kept. Check “$names” and the torrents sharing that data before deleting.';
  }

  @override
  String purgeRelated(String name) {
    return 'Seeding copy · $name';
  }

  @override
  String purgeUses(String names) {
    return 'Uses the same files: $names';
  }

  @override
  String purgeProtected(String reason) {
    return 'Protected: $reason';
  }

  @override
  String get purgeForce => 'Delete anyway';

  @override
  String get purgeGone => 'No longer in the downloader';

  @override
  String get purgeSectionFiles => 'Library files';

  @override
  String get purgeNoFiles => 'This torrent has no files in the library';

  @override
  String get purgeSectionExtras => 'Other hard links';

  @override
  String purgeExtrasFound(int count, String size) {
    return 'Found $count ($size); deleted too';
  }

  @override
  String get purgeNoExtras => 'No other hard links to delete';

  @override
  String purgeExtrasKept(int count, String size) {
    return 'All $count ($size) will be kept';
  }

  @override
  String purgeExtrasKeptSome(int count, String size, int deleted, int kept) {
    return 'Of $count found ($size), $deleted will be deleted and $kept will be kept';
  }

  @override
  String purgeExtraUnverified(String path) {
    return 'Keeping $path because the associated torrent could not be verified';
  }

  @override
  String purgeExtrasBlocked(int count, String size) {
    return '$count found ($size). Deletion is blocked.';
  }

  @override
  String purgeExtrasSome(int count, String size, int deleted, int kept) {
    return 'Found $count ($size); $deleted will be deleted, $kept stay because a torrent still uses them';
  }

  @override
  String purgeExtrasAllHeld(int count, String size) {
    return 'Found $count ($size); a torrent still uses each of them, so they stay';
  }

  @override
  String purgeExtraHeld(String path) {
    return '$path (stays: a torrent still uses it)';
  }

  @override
  String purgeUnseen(int count, int links) {
    return '$count files still have $links links where pt-tools can\'t see, so their space won\'t come back';
  }

  @override
  String purgeKept(int count, String labels) {
    return '$count files are used by other organize records ($labels); they stay and their space won\'t come back: delete them from that item\'s details';
  }

  @override
  String purgePartial(String name) {
    return 'Also uses these files · $name';
  }

  @override
  String purgePartialDesc(int count, String size) {
    return 'Has $count other files ($size); it is not deleted, and the links it uses stay';
  }

  @override
  String purgeBlocked(String reasons) {
    return 'Delete completely can\'t run this time: $reasons. Search again once that\'s fixed';
  }

  @override
  String purgeFileKept(String note) {
    return 'Not deleted: $note';
  }

  @override
  String purgeKeepData(String reason) {
    return 'Only the torrent is deleted, its data stays: $reason';
  }

  @override
  String get purgeUnsupported =>
      'This system can\'t look for other hard links: only the library files and torrents are deleted';

  @override
  String get purgeIncomplete =>
      'The search didn\'t finish (too many files or it took too long): links it didn\'t find stay';

  @override
  String purgeUnknown(String names) {
    return 'Torrents that may use these files ($names) are not deleted, and their links stay';
  }

  @override
  String get purgeSectionSubs => 'Subscriptions';

  @override
  String get purgePauseSubs => 'Pause the subscriptions that downloaded it';

  @override
  String get purgePauseSubsDesc =>
      'Otherwise the deleted episodes count as missing and get downloaded again';

  @override
  String get purgeRun => 'Delete completely';

  @override
  String get purgeStale =>
      'The torrent or library files changed after the search, so it searched again';

  @override
  String get purgeGoneScan =>
      'The search result expired (kept for 30 minutes), so it searched again';

  @override
  String purgeDoneAll(int count) {
    return 'Done: all $count steps succeeded';
  }

  @override
  String purgeDoneSome(int count) {
    return '$count steps failed (reasons below); the others are done';
  }

  @override
  String purgeDoneSkipped(int count, int skipped) {
    return 'Done: all $count steps succeeded; $skipped other links stay (reasons below)';
  }

  @override
  String purgeFreed(String size) {
    return 'Freed $size';
  }

  @override
  String get purgeNotFreed => 'No space freed';

  @override
  String purgeLeftRemaining(String name, int count) {
    return '$name: $count paths remain, so its space didn\'t come back';
  }

  @override
  String purgeLeftUnseen(String name, int count) {
    return '$name: $count links remain where pt-tools can\'t see, so its space didn\'t come back';
  }

  @override
  String get purgeStepSubscription => 'Subscription';

  @override
  String get purgeStepTorrent => 'Torrent';

  @override
  String get purgeStepFile => 'Library file';

  @override
  String get purgeStepLinks => 'Hard link';

  @override
  String get purgeClose => 'Done';
}
