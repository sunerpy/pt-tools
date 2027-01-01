# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.6.3](https://github.com/sunerpy/pt-tools/compare/v1.6.2...v1.6.3) (2027-01-01)


### Bug Fixes

* **brush:** 按 qB 保存目录核算空间，隔离刷流辅种并修复大批量彻底删除 ([#1095](https://github.com/sunerpy/pt-tools/issues/1095)) ([4e3b68a](https://github.com/sunerpy/pt-tools/commit/4e3b68ab012bbc44054d768a1499e4956f89738e))
* **media:** 取消硬链接核实时停止派发新的文件列表请求 ([#1098](https://github.com/sunerpy/pt-tools/issues/1098)) ([c4fb6f0](https://github.com/sunerpy/pt-tools/commit/c4fb6f07456531c3080371b79946b8368960ff52))

## [1.6.2](https://github.com/sunerpy/pt-tools/compare/v1.6.1...v1.6.2) (2026-12-31)


### Features

* **site:** 新增 HDCiTY（高清城市） ([#1083](https://github.com/sunerpy/pt-tools/issues/1083)) ([bccba1f](https://github.com/sunerpy/pt-tools/commit/bccba1f4e04f2808020b8869c0252277a5a8d385)), refs [#1078](https://github.com/sunerpy/pt-tools/issues/1078)


### Bug Fixes

* **notify:** RSS 新条目通知改用种子详情页，不再带下载地址 ([#1093](https://github.com/sunerpy/pt-tools/issues/1093)) ([c1df2d7](https://github.com/sunerpy/pt-tools/commit/c1df2d749c370c9c67d9d2bd06468ae820ae85df))
* **scheduler:** 停止免费结束监控时不再漏掉正在到点的处理 ([#1084](https://github.com/sunerpy/pt-tools/issues/1084)) ([3954a4a](https://github.com/sunerpy/pt-tools/commit/3954a4aa7638e8ee8c7d2d453cabc9da5b2e74d1))
* **scheduler:** 手动恢复免费结束暂停的种子后不再被监控暂停 ([#1082](https://github.com/sunerpy/pt-tools/issues/1082)) ([b347da0](https://github.com/sunerpy/pt-tools/commit/b347da02686d2e7081ef380ad977dc53921280da)), refs [#1079](https://github.com/sunerpy/pt-tools/issues/1079)
* **site:** 包子新版首页的魔力值与时魔 ([#1092](https://github.com/sunerpy/pt-tools/issues/1092)) ([149a04f](https://github.com/sunerpy/pt-tools/commit/149a04fb4b70cc824743c3a18c2fd1453bed360f))
* **site:** 发布前安全审查的修正：改路由站点的下载与 RSS 编号、恢复接口、凭据脱敏 ([#1085](https://github.com/sunerpy/pt-tools/issues/1085)) ([ff4371f](https://github.com/sunerpy/pt-tools/commit/ff4371f13664d87049a9c91ed24ec95d14ca76df))
* **site:** 补取四站时魔与 HDWinG 做种体积 ([#1080](https://github.com/sunerpy/pt-tools/issues/1080)) ([1da8179](https://github.com/sunerpy/pt-tools/commit/1da817979618f933aa1bbfb470f76df65d24c5a6)), refs [#1076](https://github.com/sunerpy/pt-tools/issues/1076)

## [1.6.1](https://github.com/sunerpy/pt-tools/compare/v1.6.0...v1.6.1) (2026-12-27)


### Bug Fixes

* **site:** 区分整站与单种 H&R，修复推送暂停和 Audiences 统计，接入 ColaPT ([#1074](https://github.com/sunerpy/pt-tools/issues/1074)) ([e2cae16](https://github.com/sunerpy/pt-tools/commit/e2cae1645f109fdab1160d2230eb07e0083b6943))

## [1.6.0](https://github.com/sunerpy/pt-tools/compare/v1.5.0...v1.6.0) (2026-12-27)


### Features

* **brush:** 刷流在磁盘保底之外留出空间给追剧等推送，追剧被磁盘拦下时 30 分钟后再搜 ([#1058](https://github.com/sunerpy/pt-tools/issues/1058)) ([846fc92](https://github.com/sunerpy/pt-tools/commit/846fc925db74fa1ba9c8cbb9caa82786d0407dca))
* **media:** 删除前列出媒体库、种子和硬链接中将删除与保留的位置 ([#1070](https://github.com/sunerpy/pt-tools/issues/1070)) ([121fcf8](https://github.com/sunerpy/pt-tools/commit/121fcf8b7ead7e4c4669d4e8f3f905aee2ba3223))
* **notify:** 企业微信智能机器人支持扫码创建和私聊核对管理员 ([#1072](https://github.com/sunerpy/pt-tools/issues/1072)) ([b586d30](https://github.com/sunerpy/pt-tools/commit/b586d304881c9ae4decc2d10bd3629a6d838ad69))
* **notify:** 新增企业微信智能机器人通道，经长连接收发命令与通知 ([#1054](https://github.com/sunerpy/pt-tools/issues/1054)) ([a736b86](https://github.com/sunerpy/pt-tools/commit/a736b866285aa20ab2d1ee57282ff1da6e48a91b)), refs [#1031](https://github.com/sunerpy/pt-tools/issues/1031)
* **notify:** 新增企业微信自建应用通知通道，打开接收消息以后能收命令 ([#1053](https://github.com/sunerpy/pt-tools/issues/1053)) ([6d16ea0](https://github.com/sunerpy/pt-tools/commit/6d16ea005f848c334b0995cdc6b0c10e20bca9f8))
* **site:** 多地址站点可以在站点设置里选首选地址 ([#1057](https://github.com/sunerpy/pt-tools/issues/1057)) ([fa2989d](https://github.com/sunerpy/pt-tools/commit/fa2989dfdfabe347b6bc7984c01bf4d81d3be33c))
* **site:** 新增 HDU（pt.hdupt.com） ([#1052](https://github.com/sunerpy/pt-tools/issues/1052)) ([05c4d49](https://github.com/sunerpy/pt-tools/commit/05c4d49e1053cfcf3671c432fbaa7f3779aeaf55))
* **site:** 新增 PT分享站（pt.itzmx.com） ([#1056](https://github.com/sunerpy/pt-tools/issues/1056)) ([73c351c](https://github.com/sunerpy/pt-tools/commit/73c351c8473ecf12a6116abebb238f3a1cb59722))
* **site:** 新增烧包（ptsbao.club） ([#1051](https://github.com/sunerpy/pt-tools/issues/1051)) ([909d8b1](https://github.com/sunerpy/pt-tools/commit/909d8b1aa03a9d51526010249f4b6311c21ca9d1))
* **subscribe:** 播出日期晚到时提前搜索，复查刚追完的剧集，连续缺集 14 天后汇总提醒 ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9))


### Bug Fixes

* **brush:** 最低保留为 0 时仍保留刷流额外空间，追剧备选补齐后不再提前重搜 ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9))
* **build:** 避免全仓格式检查的文件列表超出命令行长度限制 ([b586d30](https://github.com/sunerpy/pt-tools/commit/b586d304881c9ae4decc2d10bd3629a6d838ad69)), refs [#1031](https://github.com/sunerpy/pt-tools/issues/1031)
* **media:** Web 和 App 删除前复查任务、字幕与共享路径，旧确认不能扩大删除范围 ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9))
* **media:** 按实际选集显示下载进度，按分集表整理综艺并复核删除范围 ([#1071](https://github.com/sunerpy/pt-tools/issues/1071)) ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9)), refs [#1067](https://github.com/sunerpy/pt-tools/issues/1067)
* **notify:** 企业微信轮换回调后旧地址立即失效，命令与助手确认限原聊天，机器人各聊天从新对话开始 ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9))
* **notify:** 测试失败只提示当前通道的原因，凭证未保存或收件人变更时先核对 ([b586d30](https://github.com/sunerpy/pt-tools/commit/b586d304881c9ae4decc2d10bd3629a6d838ad69))
* **site:** KEEPFRDS 标为不支持自动签到，不再请求 attendance.php ([#1055](https://github.com/sunerpy/pt-tools/issues/1055)) ([27c8941](https://github.com/sunerpy/pt-tools/commit/27c89413a26cc58c5af8e61671866b09a425f75d))
* **site:** OurBits 的 H&R 只看种子标记，网页搜索推送记下种子的 H&R ([#960](https://github.com/sunerpy/pt-tools/issues/960)) ([04593d9](https://github.com/sunerpy/pt-tools/commit/04593d944251b8564de1de19979b114d4728ffb8))
* **site:** 切换首选地址后重新搜索使用新地址，旧结果不再覆盖新链接 ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9))
* **site:** 升级前请备份数据库，v18 为 OurBits 旧记录增加待核实保护，推送时一并保存 H&R 标记 ([e3c6557](https://github.com/sunerpy/pt-tools/commit/e3c6557f095b83dd3c3d4b2525d45475aee80ac9))
* **web:** 追剧与订阅、订阅详情的「删除」打开条目删除弹窗，默认只删订阅，也能连文件和硬链接一起删 ([#1060](https://github.com/sunerpy/pt-tools/issues/1060)) ([071b196](https://github.com/sunerpy/pt-tools/commit/071b1965d8c58dd620cbe3e5f8d1d3cb2cd7af43))

## [1.5.0](https://github.com/sunerpy/pt-tools/compare/v1.4.0...v1.5.0) (2026-12-19)


### Features

* **app-api:** 分享率保护的状态与恢复接口，手机概览显示已触发的站点 ([#1048](https://github.com/sunerpy/pt-tools/issues/1048)) ([52dce91](https://github.com/sunerpy/pt-tools/commit/52dce9151e675f07a5a2d35d99226ee5846152bd))
* **guard:** 分享率保护：分享率异常下降时停止站点的新增下载并通知 ([98d5e70](https://github.com/sunerpy/pt-tools/commit/98d5e705d1b0ebaab46b61ceeddfb75c1422f739))
* **mcp:** search_torrents 加 section 参数，M-Team 可以搜成人区 ([#1037](https://github.com/sunerpy/pt-tools/issues/1037)) ([6b82fbc](https://github.com/sunerpy/pt-tools/commit/6b82fbc014d395c396269c7fc5cf9d74d2e99a03))
* **reseed:** 辅种跳过校验（默认关） ([#1042](https://github.com/sunerpy/pt-tools/issues/1042)) ([8a41c81](https://github.com/sunerpy/pt-tools/commit/8a41c81ec0f3ff35318769fac99bff7bb2581ce5))
* **site:** 新增 TTG ([#1035](https://github.com/sunerpy/pt-tools/issues/1035)) ([9c0a934](https://github.com/sunerpy/pt-tools/commit/9c0a9340e353f8e35bbfb8ba7e2b3b4181ad9023))
* **web:** 分享率保护的设置、顶部提示条与各站点状态 ([#1047](https://github.com/sunerpy/pt-tools/issues/1047)) ([5ebdbfe](https://github.com/sunerpy/pt-tools/commit/5ebdbfecd5184111bb8f2a315d84f8b0d483df09))


### Bug Fixes

* **assistant:** 补齐无参 MCP 工具的 JSON Schema 以兼容严格校验的 OpenAI 兼容端点 ([#1034](https://github.com/sunerpy/pt-tools/issues/1034)) ([bae06ad](https://github.com/sunerpy/pt-tools/commit/bae06ad5c76c2adb49ebee21a92c146dbaab154c))
* **downloader:** 适配 qBittorrent 5.3 的会话数上限，写接口会话过期时重新登录 ([#1044](https://github.com/sunerpy/pt-tools/issues/1044)) ([609b54c](https://github.com/sunerpy/pt-tools/commit/609b54ce3fddec252f117e57d5a345ee0391710d))
* **extension:** 脱敏补上 Passkey 一格与路径里的 passkey，导出前再查一遍疑似凭据 ([#1040](https://github.com/sunerpy/pt-tools/issues/1040)) ([18ddb32](https://github.com/sunerpy/pt-tools/commit/18ddb327f050b4819364abd852d5414092540bc6))
* **push:** 免费结束暂停的推送开始以后读回状态，开始命令落空时重发 ([98d5e70](https://github.com/sunerpy/pt-tools/commit/98d5e705d1b0ebaab46b61ceeddfb75c1422f739))
* **site:** KEEPFRDS 详情页没有免费结束时间时到免费列表第一页补 ([#1041](https://github.com/sunerpy/pt-tools/issues/1041)) ([24e0d5c](https://github.com/sunerpy/pt-tools/commit/24e0d5c0748bb76db4cc550acc61dec3d172e3c3))
* **site:** NexusPHP 站点的发布时间按站点时区读，不再晚 8 小时 ([#1003](https://github.com/sunerpy/pt-tools/issues/1003)) ([b43f4a6](https://github.com/sunerpy/pt-tools/commit/b43f4a6a830894103dd72d00c0604d2264ef1dc3)), refs [#1019](https://github.com/sunerpy/pt-tools/issues/1019)
* **subscribe:** 追剧的种子下完以后订阅自己交给整理入库，不再一直显示下载中 ([#1050](https://github.com/sunerpy/pt-tools/issues/1050)) ([c8f3c73](https://github.com/sunerpy/pt-tools/commit/c8f3c736138d7df9e433cee2a63f621f6883f505))

## [1.4.0](https://github.com/sunerpy/pt-tools/compare/v1.3.1...v1.4.0) (2026-12-17)


### Features

* **brush:** 择优刷流：任务总体积满了时换掉上传效率最低的已下完种子 ([#1021](https://github.com/sunerpy/pt-tools/issues/1021)) ([76f4ab8](https://github.com/sunerpy/pt-tools/commit/76f4ab8b9ffacb985e634177378921bef6d4926a))
* **media:** 整理好的文件用 mediainfo 实测分辨率、HDR 与杜比视界 profile ([#1020](https://github.com/sunerpy/pt-tools/issues/1020)) ([4080ca1](https://github.com/sunerpy/pt-tools/commit/4080ca155d5e9f8f25681695d89a7cc376b46734))
* **mobile:** 手机 App 的 AI 助手能用语音输入（主机配了 Voltip 时） ([#1015](https://github.com/sunerpy/pt-tools/issues/1015)) ([1080e2f](https://github.com/sunerpy/pt-tools/commit/1080e2fa1a4c44c9f4da64dcf27995e304e89630))
* **subscribe:** 按播出时间追剧按前几集的发布时间预测下一集，那段时间每 10 分钟搜一次 ([#1017](https://github.com/sunerpy/pt-tools/issues/1017)) ([48e95a2](https://github.com/sunerpy/pt-tools/commit/48e95a29d4630cef48796133bc38b92ce10e64be))
* **subscribe:** 质量档案能排除只有杜比视界的种子（P5） ([#1014](https://github.com/sunerpy/pt-tools/issues/1014)) ([3a6e21e](https://github.com/sunerpy/pt-tools/commit/3a6e21ec8da9a146d4188ceee3bd97c65021aa15))
* **subscribe:** 追剧下载停了或很慢时在种子下面写明，第一次记一条运行记录 ([#1016](https://github.com/sunerpy/pt-tools/issues/1016)) ([5d5df03](https://github.com/sunerpy/pt-tools/commit/5d5df0364426151012b762af01c536e1fd846a7d))
* **task:** 任务列表加「清理记录」：勾选删除、按天数清理与自动清理（默认保留 30 天），种子还在下载器里的记录留着 ([#999](https://github.com/sunerpy/pt-tools/issues/999)) ([684acce](https://github.com/sunerpy/pt-tools/commit/684acce4897d6745e1252141aaf692c8caeb2a47))


### Bug Fixes

* **build:** Go 升到 1.26.12、golang.org/x/net 升到 v0.64.0（标准库与 x/net 安全修复） ([#1022](https://github.com/sunerpy/pt-tools/issues/1022)) ([224f7a8](https://github.com/sunerpy/pt-tools/commit/224f7a88d2d72ff259e511f3c6287a22cfc2804c))
* **downloader:** qBittorrent 5.2 起批量替换 tracker 不再报缺参数 ([#1011](https://github.com/sunerpy/pt-tools/issues/1011)) ([15272e7](https://github.com/sunerpy/pt-tools/commit/15272e7a42658a7d3d29e75627de90b96be30eec))
* **site:** HDSky 的所有搜索按 61 秒一次排队，追剧与按条目搜索不再被站点限流 ([#1010](https://github.com/sunerpy/pt-tools/issues/1010)) ([73d337b](https://github.com/sunerpy/pt-tools/commit/73d337b53714f11947b36252e4fc715c1bf4ede5))
* **subscribe:** TMDB 没写播出日期的集站点上有了就补，进度照样数上 ([#1013](https://github.com/sunerpy/pt-tools/issues/1013)) ([f9a15b5](https://github.com/sunerpy/pt-tools/commit/f9a15b53616bcb9824ed17e0d665b5573db58b9f))
* **subscribe:** 追剧接过刷流在做的同一个种子，刷流删掉的种子不再挡着重推 ([#1002](https://github.com/sunerpy/pt-tools/issues/1002)) ([f3e7f78](https://github.com/sunerpy/pt-tools/commit/f3e7f78ee71fce3da6a89a33c9a20d05a5746363))

## [1.3.1](https://github.com/sunerpy/pt-tools/compare/v1.3.0...v1.3.1) (2026-12-03)


### Bug Fixes

* **subscribe:** 集号偏移加「跨季接着编号」，跨季编号的种子能收到并整理进追的那一季 ([#996](https://github.com/sunerpy/pt-tools/issues/996)) ([551a37b](https://github.com/sunerpy/pt-tools/commit/551a37b2b944f1c0300640f615600d87c61b0071))

## [1.3.0](https://github.com/sunerpy/pt-tools/compare/v1.2.0...v1.3.0) (2026-12-03)


### Features

* **brush:** 不加种的时段里没下完的种子可以暂停，能加种时只恢复刷流暂停过的 ([#970](https://github.com/sunerpy/pt-tools/issues/970)) ([5d39e3c](https://github.com/sunerpy/pt-tools/commit/5d39e3c2871176620568b7645c2480c3fd06c08f))
* **brush:** 刷流任务加低收益规则组，组内条件都满足才删 ([#967](https://github.com/sunerpy/pt-tools/issues/967)) ([9ae87f9](https://github.com/sunerpy/pt-tools/commit/9ae87f97a4cad3221f13f1d4b85465bfafe02425))
* **brush:** 刷流任务可以设停刷日期，不加种的时段里没下完的种子可以选择删除 ([#969](https://github.com/sunerpy/pt-tools/issues/969)) ([7bcbeff](https://github.com/sunerpy/pt-tools/commit/7bcbeff8227206bd012fe48b70de96b8043a1726))
* **brush:** 刷流任务可以设运行时段，按星期和时段决定什么时候加种 ([#965](https://github.com/sunerpy/pt-tools/issues/965)) ([f5d9cc4](https://github.com/sunerpy/pt-tools/commit/f5d9cc4ccbe016b297c7e71a180fc5a964a1043a))
* **brush:** 刷流任务的优惠类型支持「无优惠」 ([#959](https://github.com/sunerpy/pt-tools/issues/959)) ([22d9ef0](https://github.com/sunerpy/pt-tools/commit/22d9ef00f53158327c5fbc81c0bc0f50ab3afcf9)), closes [#941](https://github.com/sunerpy/pt-tools/issues/941)
* **brush:** 推送前辅种接上刷流：刷流只查不辅种，别处已有这份数据的种子不收 ([#979](https://github.com/sunerpy/pt-tools/issues/979)) ([652badc](https://github.com/sunerpy/pt-tools/commit/652badc8163a9912529a1433b0cb66fdd9c0e49c))
* **brush:** 运行时段可以按中国法定节假日选日子：工作日、周末、工作日里的法定假日 ([#972](https://github.com/sunerpy/pt-tools/issues/972)) ([ea51f0c](https://github.com/sunerpy/pt-tools/commit/ea51f0cb4f160bf7a93e46cde8e52ed57796f96c))
* **free-watch:** 按搜索登记等免费：搜索订阅定时在一个站点上搜，命中的只登记成等免费，按作品去重 ([#975](https://github.com/sunerpy/pt-tools/issues/975)) ([027cf36](https://github.com/sunerpy/pt-tools/commit/027cf362d785bdbac2039e5788eec6813a73b433))
* **free-watch:** 等免费加设置与统计，按站点限制每小时读详情，读详情前先看本地记录 ([#973](https://github.com/sunerpy/pt-tools/issues/973)) ([746b92b](https://github.com/sunerpy/pt-tools/commit/746b92bf7a414a4555bcfd2a2d359163097b6bfe))
* **free-watch:** 等免费可以批量登记：搜索多选与 App API，登记前先试算会登记几条、跳过几条 ([#971](https://github.com/sunerpy/pt-tools/issues/971)) ([6c9b52c](https://github.com/sunerpy/pt-tools/commit/6c9b52ccf0a9278be0800565dd3b717a793b5ed5))
* **free-watch:** 等免费的时长可以自己定：最长等待天数最多一年，新增默认等待天数，重启以后照常接着等 ([#976](https://github.com/sunerpy/pt-tools/issues/976)) ([043ae7f](https://github.com/sunerpy/pt-tools/commit/043ae7f2b9be004bb5390be4c1b596df780c44c0))
* **reseed:** 推送前辅种：RSS、等免费推送一个新种子以前先在下载器里找同一份数据，找到了改为辅种 ([#977](https://github.com/sunerpy/pt-tools/issues/977)) ([21b1258](https://github.com/sunerpy/pt-tools/commit/21b12589d3f3e121ba8b6437858a45df90449f80))
* **search:** 推送前辅种接上网页手动推送：推送一个种子以前先看下载器里有没有同一份数据，问你改为辅种还是照常下载 ([#980](https://github.com/sunerpy/pt-tools/issues/980)) ([9727337](https://github.com/sunerpy/pt-tools/commit/9727337f2a05d76d5d62d67eb89865cc06c0c44f))
* **search:** 网页搜索可以选 M-Team 分区（综合区、成人区） ([#962](https://github.com/sunerpy/pt-tools/issues/962)) ([9838515](https://github.com/sunerpy/pt-tools/commit/983851512aeecfe1e4964c3ee9826e75738e2ed2))
* **subscribe:** 推送前辅种接上订阅：订阅推送新种子以前先在下载器里找同一份数据，找到了改为辅种 ([#978](https://github.com/sunerpy/pt-tools/issues/978)) ([fd2570e](https://github.com/sunerpy/pt-tools/commit/fd2570ea27dffa6db88219bd43dcf69f5caf5c6f))


### Bug Fixes

* **brush:** 刷流采样按 UTC 存、按时刻比较，平均上传低速规则的窗口不再提前约 8 小时 ([#958](https://github.com/sunerpy/pt-tools/issues/958)) ([ca1bd4c](https://github.com/sunerpy/pt-tools/commit/ca1bd4c06bb592bc515072e49e8f7a2d13c86ec3))
* **brush:** 放置闸门拒绝的种子 24 小时内不再下，删种前看进行中的辅种任务并重新确认共用数据 ([#983](https://github.com/sunerpy/pt-tools/issues/983)) ([5378ad2](https://github.com/sunerpy/pt-tools/commit/5378ad2dde0d3634e1fa619d100e54f1c2f43afd))
* **brush:** 没读列表的一轮不再写「列表 0 个」 ([#991](https://github.com/sunerpy/pt-tools/issues/991)) ([d76bc5f](https://github.com/sunerpy/pt-tools/commit/d76bc5f2a864ecc61502cb3cbab483297edfc2d0))
* **cleanup:** 自动删种里辅种跟着原种子：原种子还在就不单独删，删原种子时一起删 ([#981](https://github.com/sunerpy/pt-tools/issues/981)) ([a270993](https://github.com/sunerpy/pt-tools/commit/a2709933a0eea8a7b49339295cd478e87047fa32))
* **media:** 定期扫描按 info hash 排队，和整理过的种子共用数据的辅种不再反复排 ([#984](https://github.com/sunerpy/pt-tools/issues/984)) ([c5845fc](https://github.com/sunerpy/pt-tools/commit/c5845fc66d551485024109132d3ce533d2909567))
* **nas:** 飞牛的 ZFS 存储空间按成员盘的 zpool 状态判断，成员都在线时不再判成降级 ([#994](https://github.com/sunerpy/pt-tools/issues/994)) ([bc5432f](https://github.com/sunerpy/pt-tools/commit/bc5432ff524674becd9ca9f4ebf86470ff77a9d1))
* **push:** 免费结束时删掉的种子再推进下载器时清掉系统暂停标记，免费结束的监控照常管它 ([#986](https://github.com/sunerpy/pt-tools/issues/986)) ([abce263](https://github.com/sunerpy/pt-tools/commit/abce263144d87fe0169be1642d78160e500d081c))
* **reseed:** IYUU 辅种不接管别的下载器里同一个种子的记录：范围外的下载器里已经有就跳过，没下完的记录不改 ([#982](https://github.com/sunerpy/pt-tools/issues/982)) ([13dcd40](https://github.com/sunerpy/pt-tools/commit/13dcd40e8043e80eaa37c1bdaf16bc9c219e7f4a))
* **reseed:** 辅种照原种子在下载器里的内容布局加入，转移与辅种照保存路径放 ([#963](https://github.com/sunerpy/pt-tools/issues/963)) ([cca4227](https://github.com/sunerpy/pt-tools/commit/cca4227445b360aa5beee941f96422f9ec66699f))
* **search:** 分类筛选真的发给站点（HDSky、SpringSunday、HDDolby、M-Team） ([#968](https://github.com/sunerpy/pt-tools/issues/968)) ([7089d83](https://github.com/sunerpy/pt-tools/commit/7089d8389a2290e813555f5763e478663343b735))
* **site:** MyPTCC 的 H&R 做种要求按站点公告改成 24 小时 ([#966](https://github.com/sunerpy/pt-tools/issues/966)) ([8dfba2c](https://github.com/sunerpy/pt-tools/commit/8dfba2c49100af55bbb5ccc97bdf7e32830aa71c))
* **transfer:** 转移预览与定时规则不转和别的种子共用数据的种子 ([#974](https://github.com/sunerpy/pt-tools/issues/974)) ([28e1729](https://github.com/sunerpy/pt-tools/commit/28e172913992fb62b17cc0792dee9ae19c5ec384))

## [1.2.0](https://github.com/sunerpy/pt-tools/compare/v1.1.2...v1.2.0) (2026-11-30)


### Features

* **deploy:** 发布时附带飞牛 fnOS 应用包（fpk） ([#938](https://github.com/sunerpy/pt-tools/issues/938)) ([7d5ea91](https://github.com/sunerpy/pt-tools/commit/7d5ea9124e76f815768edbc69993d6eff4c694b4))
* **media:** 删除一部片加「下载器删除」「彻底删除」，找到同一个文件的所有硬链接一起删；剧集能删整部剧 ([#942](https://github.com/sunerpy/pt-tools/issues/942)) ([91e91c0](https://github.com/sunerpy/pt-tools/commit/91e91c082204f9bdf1672f627612cc4b148824fb))
* **mobile:** App「媒体」页新增「媒体库」标签，按库浏览整理好的电影与剧集 ([#940](https://github.com/sunerpy/pt-tools/issues/940)) ([33e7f3b](https://github.com/sunerpy/pt-tools/commit/33e7f3b19d71a4b6e643b21b61eed337ba24caa4))
* **mobile:** 手机 App 种子页可以下载器删除与彻底删除（连入库文件与其他硬链接） ([#943](https://github.com/sunerpy/pt-tools/issues/943)) ([d13fd4f](https://github.com/sunerpy/pt-tools/commit/d13fd4f5754c70fe666110e766871ff1c83bdb11))
* **site:** 新增 Star-space（FireFly 架构） ([#955](https://github.com/sunerpy/pt-tools/issues/955)) ([7d4ba28](https://github.com/sunerpy/pt-tools/commit/7d4ba287a1595959812189830d903e139aee159e))
* **site:** 新增葡萄（pt.sjtu.edu.cn） ([#950](https://github.com/sunerpy/pt-tools/issues/950)) ([daa21cf](https://github.com/sunerpy/pt-tools/commit/daa21cf1c237f736312f3a3351d578a2109b1b72))


### Bug Fixes

* **site:** 52PT 签到改为暂不支持，修正页面解析 ([#953](https://github.com/sunerpy/pt-tools/issues/953)) ([2d2372c](https://github.com/sunerpy/pt-tools/commit/2d2372ccc193a04824cc58a9d0992447faa83600))
* **site:** 猪猪（PigGo）换了新程序，改用实验室接口的存取令牌 ([#954](https://github.com/sunerpy/pt-tools/issues/954)) ([de09d01](https://github.com/sunerpy/pt-tools/commit/de09d01f63ddd5db87c55dc7c65d40d627d4c68e))
* **web:** 刷流任务的创建提示与几处只提 RSS 的文案 ([#956](https://github.com/sunerpy/pt-tools/issues/956)) ([b9abd9d](https://github.com/sunerpy/pt-tools/commit/b9abd9d7a62addd57ee73f4bd86ca314de718da6))

## [1.1.2](https://github.com/sunerpy/pt-tools/compare/v1.1.1...v1.1.2) (2026-11-23)


### Features

* **assistant:** 每一页右下角都能唤起 AI 助手：悬浮按钮、悬浮对话窗，一键进全屏会话 ([#927](https://github.com/sunerpy/pt-tools/issues/927)) ([567b47c](https://github.com/sunerpy/pt-tools/commit/567b47c6f376ffc67c04d3b99b8f05cdc3792fe9))

## [1.1.1](https://github.com/sunerpy/pt-tools/compare/v1.1.0...v1.1.1) (2026-11-22)


### Bug Fixes

* **brush:** HDSky 按勾的优惠类型各读一张列表，候选不够时补读第 2 页，放不下的种子跳过接着试 ([#925](https://github.com/sunerpy/pt-tools/issues/925)) ([1335edb](https://github.com/sunerpy/pt-tools/commit/1335edb136c443926e8c50d43b74c89742b76cc7))

## [1.1.0](https://github.com/sunerpy/pt-tools/compare/v1.0.0...v1.1.0) (2026-11-21)


### Features

* **extension:** 一键采集补全新站点适配要的页面与请求，脱敏补上 IPv6 与用户名 ([#924](https://github.com/sunerpy/pt-tools/issues/924)) ([d76eb12](https://github.com/sunerpy/pt-tools/commit/d76eb1239bbe64e9f848f15edb691e29a86776d9))
* **mobile:** 种子页与搜索结果可排序，推送时可选保存目录、分类与标签 ([#922](https://github.com/sunerpy/pt-tools/issues/922)) ([31b069c](https://github.com/sunerpy/pt-tools/commit/31b069c7ee5ace159d6d9d9537bbdf80e1dfc140))
* **site:** 新增 HDWinG ([#923](https://github.com/sunerpy/pt-tools/issues/923)) ([3864027](https://github.com/sunerpy/pt-tools/commit/3864027d3bd42527466c1887f84ad314ac0a9cbc))
* **site:** 新增 IPTorrents ([#921](https://github.com/sunerpy/pt-tools/issues/921)) ([6d0cd8a](https://github.com/sunerpy/pt-tools/commit/6d0cd8a4f092bb88bab892a8dcdd203dfc0b9238))


### Bug Fixes

* **site:** TangPT 时魔改取魔力值页的合计 ([#920](https://github.com/sunerpy/pt-tools/issues/920)) ([1ebe746](https://github.com/sunerpy/pt-tools/commit/1ebe74660b636c61edeabe69ca554660cf65314d))
* **site:** 猫站签到认不出 JSON 回包 ([#920](https://github.com/sunerpy/pt-tools/issues/920)) ([1ebe746](https://github.com/sunerpy/pt-tools/commit/1ebe74660b636c61edeabe69ca554660cf65314d))
* **subscribe:** 追剧不收英文名相同的另一部剧 ([#918](https://github.com/sunerpy/pt-tools/issues/918)) ([80d7582](https://github.com/sunerpy/pt-tools/commit/80d75829dc0cb7f030815f58e0794b5b65043b0c))

## [1.0.0](https://github.com/sunerpy/pt-tools/compare/v0.48.0...v1.0.0) (2026-11-19)

1.0 是 0.48.0 之后的第一个正式版，包含其间全部预览版（0.49.0-rc.1 到 rc.6、1.0.0-rc.1 到 rc.60）的改动，以及 rc.60 之后加入的飞书应用机器人与新标志。每项功能的说明见 [1.0 新功能](https://firlab.app/pt-tools/guide/whats-new-1.0)。

### 主要变化

- **刷流与辅种**：刷流任务从站点的种子列表里按条件挑免费的新种做种，按做种时长、分享率与上传速度删除，每一轮做了什么都记在运行记录里；IYUU 辅种校验到 100% 才开始做种，数据只存一份；下完的种子可以转移到另一台下载器继续做种。
- **追剧与媒体库**：订阅电影、追剧集的一季；追剧按每一集的播出时间到各站点搜同一个版本，打开洗版的订阅会接着换更好的；下载完按命名模板硬链接进媒体库，写好 NFO 与海报，通知 Emby、Jellyfin 或 Plex 扫描；还有条目详情页、订阅日历与按条目搜索，也能导入已有的媒体库。
- **手机 App 与远程访问**：Android App 扫码配对，先试直连，连不上经 relay 连回 pt-tools，连接端到端加密；安装包和服务端在同一个 Release 里。
- **AI 助手与 MCP**：接一个 OpenAI 兼容的大模型，在网页、App、Telegram、QQ 或飞书里用自然语言查数据、推送种子、管理订阅，改动类操作每次都要你确认；Claude、Cursor 这类 MCP 客户端也能调用同一套工具。
- **首页与 NAS 监控**：首页放今天播出的集、待处理的事、下载器与存储；NAS 概览读本机（Linux）、TrueNAS 与 Glances 的数据，群晖与飞牛是实验性的来源。
- **飞书应用机器人**：和 Telegram、QQ 一样，私聊机器人或在群里 @ 它发命令、和 AI 助手对话，每日战报、签到、追剧这些后台通知也能发到飞书；扫码就能建好机器人，不用去开发者后台开权限、发布版本（企业要求管理员审核应用时可能建不成，那时改用手动创建）。
- **通知**：新增钉钉、飞书群机器人、Bark、Server 酱与 ntfy；Webhook 通道可以自定义请求方法与请求体模板，内置 Discord、Slack、Gotify 等预设；每类事件的标题与正文都能用模板改写；每日战报、签到与追剧这类后台通知的投递都记进操作审计。
- **站点**：内置站点增加到 72 个；新增每日签到（HDSky、OpenCD 的验证码与 PTCHDBits、52PT 的签到题可以交给 AI）与 CookieCloud 导入，封号提醒发出前先补探测一次；多个站点的数据解析已修正。
- **兼容入口**：qB 兼容入口让 MoviePilot、Sonarr 这类工具把 pt-tools 当成 qBittorrent，加的种子照常经过磁盘空间与做种容量的检查；Servarr 兼容入口让 Seerr 把它当成 Radarr 与 Sonarr。
- **可靠性**：每天定时备份数据库，换成新版本第一次启动时先自动备份；推送前对免费资格、磁盘空间与站点做种容量的检查更严；系统体检一次检查各项配置并写明怎么修。
- **新标志**：种子徽标取代原来的终端提示符，浅色界面用墨黑版，深色界面用纯白版。

### 从 0.48 升级

换成新的镜像或二进制直接启动：数据库结构在启动时自动迁移，迁移以前先自动备份一次（数据目录 `backups/` 下的 `pt-tools-backup-<时间>-pre-upgrade.tar.gz`）。这份备份没做成时照常启动和迁移，结果写在「全局设置 → 备份设置」和首页「待处理」里；想稳妥，升级前先停掉 pt-tools，自己复制一份数据目录。

有几项设置在升级时自动换算：只开了做种竞争度、没开自动删种的安装会打开自动删种，只按竞争度处理；全局「免费结束自动删除」改成每条 RSS 自己选；自动删种的「免费到期仍未下完的种子自动删除」（1.0 里叫「其他免费种子免费过了没下完就删」）不再受最短保种时间限制，开着它时，加进来不满最短保种时间（默认 24 小时）的种子免费一过也会被删。详见 [1.0 新功能](https://firlab.app/pt-tools/guide/whats-new-1.0#可靠性与安全)。

要回到 0.48.0，不要直接换回旧镜像：0.48.0 没有恢复功能，会照常打开升级后的数据库，按换算后的设置运行。先停掉 pt-tools，把升级前备份里的 `torrents.db` 与 `secret.key` 放回数据目录，删掉 `torrents.db-wal` 与 `torrents.db-shm`，再启动 0.48.0，步骤见[升级与备份](https://firlab.app/pt-tools/guide/upgrade#不用恢复功能)。升级前备份只保留最新 3 份，要长期留着就复制到别处。

Docker 的 `latest` 标签从这一版起指向 1.0。

## [1.0.0-rc.60](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.59...v1.0.0-rc.60) (2026-11-18)


### Features

* **downloader:** 下载器 Web UI 加「活动中」状态筛选与「总速度」排序 ([#904](https://github.com/sunerpy/pt-tools/issues/904)) ([890b487](https://github.com/sunerpy/pt-tools/commit/890b48794385147fa08f567120febdb9de6f3e7e))


### Bug Fixes

* **site:** OpenCD 签到带上 CSRF 令牌，今天已签过时不再取验证码 ([#903](https://github.com/sunerpy/pt-tools/issues/903)) ([9fe0aa8](https://github.com/sunerpy/pt-tools/commit/9fe0aa8b96d4cef555b718dc0a67d0cb12b74530))
* **site:** PTFans 副标题取对，PTFans 与 DiscFan 读出 H&R 未达标数，签到认繁体回执 ([#905](https://github.com/sunerpy/pt-tools/issues/905)) ([034149d](https://github.com/sunerpy/pt-tools/commit/034149d2577f309c2626654ceb6617cb9ae51615))

## [1.0.0-rc.59](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.58...v1.0.0-rc.59) (2026-11-14)


### Features

* **media:** 刮削加 TheTVDB：每一集的标题与简介可以选它，TMDB 没有的集截图用它的 ([#898](https://github.com/sunerpy/pt-tools/issues/898)) ([8f26912](https://github.com/sunerpy/pt-tools/commit/8f26912339a28ca8f9e6883bee2495bca97d21ed))


### Bug Fixes

* **media:** 加了纠正以后已整理的文件能换到新条目，没有年份的同名候选不直接认定 ([#900](https://github.com/sunerpy/pt-tools/issues/900)) ([622393c](https://github.com/sunerpy/pt-tools/commit/622393cbe449ff5679867d2ce9acb99ea56fd208))

## [1.0.0-rc.58](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.57...v1.0.0-rc.58) (2026-11-11)


### Bug Fixes

* **media:** 追剧不认领刷流的种子、被删的种子马上重新找，缺集信息的刮削自动补 ([#895](https://github.com/sunerpy/pt-tools/issues/895)) ([ad14e2b](https://github.com/sunerpy/pt-tools/commit/ad14e2b74e9b8cda330621c4c5db56a2abf41bf0))

## [1.0.0-rc.57](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.56...v1.0.0-rc.57) (2026-11-11)


### Features

* **site:** 站点设置加「H&R 上传量达标」，下完以后上传够了也算 H&R 做满 ([#892](https://github.com/sunerpy/pt-tools/issues/892)) ([dada036](https://github.com/sunerpy/pt-tools/commit/dada036f3487081f37a48c486ecea06bd3900062))
* **subscribe:** 订阅设置加「版本锁等满几天改用别的版本」，默认一直等 ([#894](https://github.com/sunerpy/pt-tools/issues/894)) ([30ee733](https://github.com/sunerpy/pt-tools/commit/30ee733d6a003ae51a4fa9350792e349ca0f8d3a))


### Bug Fixes

* **backup:** 密钥检查和备份校验补上漏掉的加密列 ([#888](https://github.com/sunerpy/pt-tools/issues/888)) ([2db1e1b](https://github.com/sunerpy/pt-tools/commit/2db1e1bc97b012877f97e5432f67a41cbb5ed14d))
* **brush:** 优惠类型勾了免费以外的类型时读全部种子列表 ([#890](https://github.com/sunerpy/pt-tools/issues/890)) ([2277644](https://github.com/sunerpy/pt-tools/commit/2277644d8e99f630eb68b0275b0c354e2420268e))
* **build:** Go 升到 1.26.11（标准库安全修复） ([#893](https://github.com/sunerpy/pt-tools/issues/893)) ([b450c45](https://github.com/sunerpy/pt-tools/commit/b450c458e298636c055fb7151ca17c24dbd3b5ca))
* **subscribe:** 整理完一个种子以后马上刷新订阅 ([#891](https://github.com/sunerpy/pt-tools/issues/891)) ([858d5c8](https://github.com/sunerpy/pt-tools/commit/858d5c8835f428cd9dd6354ace50d15d161ed0b7))

## [1.0.0-rc.56](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.55...v1.0.0-rc.56) (2026-11-10)


### Features

* **site:** 新增库非、杏坛、HDKylin、OshenPT、Kelu ([#884](https://github.com/sunerpy/pt-tools/issues/884)) ([0a6be10](https://github.com/sunerpy/pt-tools/commit/0a6be100adab50ca992521703815839705b2fd50))
* 网页与手机 App 加 Star 提示，链到 GitHub 仓库 ([#875](https://github.com/sunerpy/pt-tools/issues/875)) ([6a50153](https://github.com/sunerpy/pt-tools/commit/6a5015367e2886a059f6e4e099621efc66a8e9f3))


### Bug Fixes

* **attendance:** 新版 NexusPHP 的「立即签到」表单提交一次，图片验证码交给 AI 识别；Audiences 已取消签到 ([#883](https://github.com/sunerpy/pt-tools/issues/883)) ([00bdaf5](https://github.com/sunerpy/pt-tools/commit/00bdaf5d843e104e9253d263bf52e91e2e1ded2e))
* **media:** 条目详情页主区窄时大图的按钮一行放不下，播放只留图标，重新刮削与删除收进「更多」 ([#878](https://github.com/sunerpy/pt-tools/issues/878)) ([f207f1c](https://github.com/sunerpy/pt-tools/commit/f207f1c657b6e58b7f15c324486032c86ea80351))
* **reseed:** IYUU token 没绑定合作站点时写明怎么绑定 ([#885](https://github.com/sunerpy/pt-tools/issues/885)) ([d1a80c3](https://github.com/sunerpy/pt-tools/commit/d1a80c30ed88a7fc7df9d407df738b95989dfc92)), closes [#740](https://github.com/sunerpy/pt-tools/issues/740)
* **site:** 用户详情页的上传量、下载量与分享率没取到时按「传输」一行再找 ([#887](https://github.com/sunerpy/pt-tools/issues/887)) ([a1836a4](https://github.com/sunerpy/pt-tools/commit/a1836a44689fe3f4440ee51d816a40befbbe30aa))
* **site:** 种子列表里的 2X 50% 不再读成 50% ([#886](https://github.com/sunerpy/pt-tools/issues/886)) ([4c4e404](https://github.com/sunerpy/pt-tools/commit/4c4e4042bd1244a90847f563d116e1b6a2341d9f))

## [1.0.0-rc.55](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.54...v1.0.0-rc.55) (2026-11-09)


### Features

* **mobile:** 手机 App 概览页新增「下载器做种」卡，列出每台下载器正在做种的个数与体积 ([#874](https://github.com/sunerpy/pt-tools/issues/874)) ([063b84e](https://github.com/sunerpy/pt-tools/commit/063b84ee5c291b72a934009e0ae7ee9a0754b75d))
* **userinfo:** 用户统计页新增「下载器做种」卡，列出每台下载器正在做种的个数与体积 ([#873](https://github.com/sunerpy/pt-tools/issues/873)) ([bc87cc8](https://github.com/sunerpy/pt-tools/commit/bc87cc859edf47044b04b32f12421b2bdea916e7))


### Bug Fixes

* **site:** HDArea 的做种体积改读魔力值页上的「做种总积」，做种列表一次只回 25 个种子 ([#871](https://github.com/sunerpy/pt-tools/issues/871)) ([cc0a629](https://github.com/sunerpy/pt-tools/commit/cc0a6291b8588449bed491783e52b8c5fc19c2e1))

## [1.0.0-rc.54](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.53...v1.0.0-rc.54) (2026-11-08)


### Bug Fixes

* **attendance:** 签到地址回 404 时当天直接记失败、写明地址，不再重试；没有内置定义的站点显示「不支持」，关掉自动签到后不再显示「待重试」 ([#868](https://github.com/sunerpy/pt-tools/issues/868)) ([0ba51d7](https://github.com/sunerpy/pt-tools/commit/0ba51d70c3456edc2e4e73634a287aff222aab1f))
* **extension:** U2 认出登录 Cookie，春天的 SPRINGID 先由 pt-tools 验证，「我的站点」只列启用或登录着的站点，验证没通过时行上写原因 ([#866](https://github.com/sunerpy/pt-tools/issues/866)) ([8408b0a](https://github.com/sunerpy/pt-tools/commit/8408b0aaf4e8a6bdf00936962d7e57f18f55b52f))
* **reseed:** 辅种的种子和原种子共用的数据在站点做种容量里只算一次，原种子还在时辅种不受上限限制 ([#869](https://github.com/sunerpy/pt-tools/issues/869)) ([8414364](https://github.com/sunerpy/pt-tools/commit/8414364a09ea4b01ade650f576f06e29684564cb))

## [1.0.0-rc.53](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.52...v1.0.0-rc.53) (2026-11-07)


### Features

* **backup:** 每天定时备份数据库、升级前自动备份，网页与命令行都能下载、上传与恢复 ([1a6a3c3](https://github.com/sunerpy/pt-tools/commit/1a6a3c38d57882fd982fc56ea50c92d3923bb066))
* **health:** 系统体检加「NAS」一组：看 NAS 连没连上、存储池健不健康、有没有严重告警、硬盘热不热 ([c9116c5](https://github.com/sunerpy/pt-tools/commit/c9116c5a1d31a9be1e7ddfda19fe36764dc7fbbe))
* **home:** 打开网页先到首页，写今天播出、待处理、最近入库与 NAS 状态；系统体检一次查完 TMDB、下载器、媒体库与备份 ([d4a99b8](https://github.com/sunerpy/pt-tools/commit/d4a99b85ce2ca3645cae4c59ae99825b8d531690))
* **media:** Seerr 能把 pt-tools 当成 Radarr 与 Sonarr，请求的电影建成订阅、剧集的每一季建成追剧，订阅的状态与入库的文件回给 Seerr ([80f2624](https://github.com/sunerpy/pt-tools/commit/80f2624f2f4c3b709355d3f64248dc629adc0231))
* **media:** 媒体库可以设新建订阅时带出的下载器、保存目录、分类与标签 ([4bcd2b1](https://github.com/sunerpy/pt-tools/commit/4bcd2b155ebf643ac50bee5b555e95085290af27))
* **media:** 媒体服务器的索引、Webhook、继续观看与播放通知；详情写服务器里有没有、能直接播放，服务器里删了的会提示 ([618e78b](https://github.com/sunerpy/pt-tools/commit/618e78bf7cf2afed78ec0e1e467946a8a3833f1f))
* **media:** 已有的媒体库能导入成整理记录，订阅不再重复下载；NFO 里的演员名能用中文，刮削没写全的每周补一次 ([75d6365](https://github.com/sunerpy/pt-tools/commit/75d6365d9a98cd3982df6c2c9a9ae59168566a69))
* **media:** 拉黑不要的种子，订阅不再选它；没免费的种子可以等免费了再自动推送 ([a497b56](https://github.com/sunerpy/pt-tools/commit/a497b566e0927859906817097345a7a66284091f))
* **media:** 探索页多了上映与播出的列表、按国家与类型找，以及 Bangumi 番剧日历 ([7c6b4e9](https://github.com/sunerpy/pt-tools/commit/7c6b4e9329932ce1d6cf5970651cd0371b7a961f))
* **media:** 整理历史写明失败原因、能按条目看与批量处理，认不出的让 AI 认；二级分类写明原因，加了短剧，源路径能浏览选 ([c0854e9](https://github.com/sunerpy/pt-tools/commit/c0854e94d3f1fdb53a68dbb8a36dd0909317b1e6))
* **media:** 条目详情能删除一部片，库里的文件、种子与订阅一起处理，受保护的种子要单独确认；库里的文件不见了会提示 ([dae8c05](https://github.com/sunerpy/pt-tools/commit/dae8c05e3d0837e88042901fdee91521865b4a2d))
* **media:** 电影、剧集有了详情页；订阅日历按天列出播出的集，每天可以推送今天的更新 ([1104ec2](https://github.com/sunerpy/pt-tools/commit/1104ec297984fa5c0f419b4526dd31be94e50152))
* **media:** 电影原盘与 ISO 能整理进媒体库，复制先试写时复制；目录监控收到改动就提前整理 ([5e02302](https://github.com/sunerpy/pt-tools/commit/5e02302eb655f41c16faa179c5f3c4ad791a1f8c))
* **media:** 种子里没有字幕时到站点上取字幕，也能交给 ChineseSubFinder 下载 ([c17df9e](https://github.com/sunerpy/pt-tools/commit/c17df9e7bcb7838e9627360039e95fea109f83b0))
* **media:** 订阅与按条目推送能按条目建下载子目录 ([7c6b4e9](https://github.com/sunerpy/pt-tools/commit/7c6b4e9329932ce1d6cf5970651cd0371b7a961f))
* **media:** 订阅弹窗里可以试搜索：按还没保存的表单搜一次，从结果上复制标题、加进包含或排除、锁版本、选起点种子 ([4da5b6e](https://github.com/sunerpy/pt-tools/commit/4da5b6ebfd216c945089674d2eec94afa08833d6))
* **media:** 订阅推送前能让 AI 助手复核候选是不是要的条目，说不是的跳过 ([7c6b4e9](https://github.com/sunerpy/pt-tools/commit/7c6b4e9329932ce1d6cf5970651cd0371b7a961f))
* **media:** 订阅推送的种子按订阅的条目整理，推送时记下条目，整理历史写明条目从哪来 ([fd5efb9](https://github.com/sunerpy/pt-tools/commit/fd5efb946bf03d73d738783474738b479c9a0113))
* **media:** 追剧能选 TMDB 剧集组，种子与文件名里的季集按它换成默认的季集 ([7c6b4e9](https://github.com/sunerpy/pt-tools/commit/7c6b4e9329932ce1d6cf5970651cd0371b7a961f))
* **mobile:** 手机追剧编辑页按媒体库带出下载设置，可以试搜索并从结果设条件 ([3eefa48](https://github.com/sunerpy/pt-tools/commit/3eefa4803a59cf623f3d4444412809c16659e2a1))
* **nas:** 接入 Glances 4：群晖、飞牛、Unraid 等 NAS 上用 Docker 跑的 Glances，首页的 NAS 概览显示它的主机、网络、存储、硬盘温度、容器与软 RAID ([62d22f0](https://github.com/sunerpy/pt-tools/commit/62d22f033630662b00f7c05219e278ce6779c3c3))
* **nas:** 接入 TrueNAS：用只读 API Key 读主机、存储池、硬盘温度、告警与应用，首页的 NAS 概览显示它 ([c9116c5](https://github.com/sunerpy/pt-tools/commit/c9116c5a1d31a9be1e7ddfda19fe36764dc7fbbe))
* **nas:** 接入群晖 DSM（实验性，只用假服务测过）：首页的 NAS 概览显示群晖的主机、CPU、内存、网络、存储空间与硬盘 ([3d8383f](https://github.com/sunerpy/pt-tools/commit/3d8383f2fb52ad39af563c9b42e7dd6b6749c4c3))
* **nas:** 接入飞牛 fnOS（实验性，在 fnOS 1.2.1000 真机上验证过）：首页的 NAS 概览显示飞牛的主机、CPU、内存、网络、存储空间、硬盘与容器 ([6b0ed8a](https://github.com/sunerpy/pt-tools/commit/6b0ed8a954010b7e3091b2939c28e2ed0f939779))
* **search:** 按条目搜索：选一部电影或剧集搜各站点，按质量档案打分、合并同一资源、写明能补上哪几集 ([2491e06](https://github.com/sunerpy/pt-tools/commit/2491e06047192c43f5de2f767e3c118f4291bda8))
* **web:** 系统体检页改成卡片：总览卡有环形图与计数块，问题集中在「需要处理」、带「去处理」，各组按瀑布流排，结果到了依次出现 ([cf017d8](https://github.com/sunerpy/pt-tools/commit/cf017d856d0a80ad2d0181cea75b8257d78482eb))
* **web:** 首页最上面是 NAS 概览：主机行、CPU、内存、网络与存储四张数值卡，存储池、硬盘温度与告警；新增「系统 → NAS 监控」，本机来源读 pt-tools 所在主机 ([158f2be](https://github.com/sunerpy/pt-tools/commit/158f2becf2192b2ac1105f0a1579cd7927d9ef7a))


### Bug Fixes

* **mobile:** App 探索页卡片不再溢出、可以下拉刷新，订阅详情写出版本锁，编辑页的 TMDB 编号改成普通输入框，Android 13 起复制只提示一次 ([867e2f6](https://github.com/sunerpy/pt-tools/commit/867e2f647e6f6eceb57a84b5656bca0ef3eefce7))
* **nas:** 飞牛在 fnOS 1.2.1000 真机上验证过：内存已用与飞牛网页一致，没有容器时写 0 个，普通账号的容器写没有权限 ([1c8c343](https://github.com/sunerpy/pt-tools/commit/1c8c343b7d9204e27ee498f6f2de4656eb012c24))
* **notify:** Telegram 长轮询失败时照常推送，后台通知的重试加上 2 小时、6 小时两档 ([#838](https://github.com/sunerpy/pt-tools/issues/838)) ([bf8adbe](https://github.com/sunerpy/pt-tools/commit/bf8adbe732f3874ee57b65bdd3f472e3ceab65ee))
* **site:** 跳过 NexusPHP 的第一次下载提示，UHDDolby 只知道编号时用 Cookie 下载，辅种不再把网页当成种子 ([#829](https://github.com/sunerpy/pt-tools/issues/829)) ([fca0b10](https://github.com/sunerpy/pt-tools/commit/fca0b10d74b41c54f58d53b33b9d4f1105ed6273))
* **web:** 手机上导出的海报，标题与小标签不再折行压住下一行的字 ([#854](https://github.com/sunerpy/pt-tools/issues/854)) ([17d3a1e](https://github.com/sunerpy/pt-tools/commit/17d3a1edcdf10a5c09c4568f922a0f99a5a0fcb2))

## [1.0.0-rc.52](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.51...v1.0.0-rc.52) (2026-11-02)


### Bug Fixes

* **site:** HDDolby 换到 www.uhddolby.com，免费与结束时间按站点 API 读，只要 API Key，新增签到 ([#827](https://github.com/sunerpy/pt-tools/issues/827)) ([59d93f2](https://github.com/sunerpy/pt-tools/commit/59d93f2e941fe9a27838c5b7176b82ab0a50274f))

## [1.0.0-rc.51](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.50...v1.0.0-rc.51) (2026-11-02)


### Bug Fixes

* **site:** CHDBits 认出文字显示的促销、限时结束时间与 H3/H5 的 H&R，运行时建站不再丢站点定义的优惠映射与副标题取法 ([#824](https://github.com/sunerpy/pt-tools/issues/824)) ([c0f8b18](https://github.com/sunerpy/pt-tools/commit/c0f8b18aab08469f05e49bd65980df4e7d7c3ee8))

## [1.0.0-rc.50](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.49...v1.0.0-rc.50) (2026-11-01)


### Features

* **brush:** 删除刷流任务时可选保留种子，不活跃按下载器时间判断 ([#819](https://github.com/sunerpy/pt-tools/issues/819)) ([b78f637](https://github.com/sunerpy/pt-tools/commit/b78f63791d90b6b66a27b862d4e4682e8ac98269))
* **cleanup:** 一键保留种子，自动删除统一遵守保留与保护规则 ([#818](https://github.com/sunerpy/pt-tools/issues/818)) ([6b6b974](https://github.com/sunerpy/pt-tools/commit/6b6b9746c80c043a10b960839544d7d1eafe3dc8))
* **cleanup:** 做种竞争度并进自动删种，加「空间低于下限时紧急清理」 ([#820](https://github.com/sunerpy/pt-tools/issues/820)) ([2fc8dd7](https://github.com/sunerpy/pt-tools/commit/2fc8dd794f53d1c8003c8f4a3784088c45788cd6))
* **rss:** 免费结束时没下完改成每条 RSS 选不处理、暂停或删除，去掉全局的免费结束自动删除 ([#821](https://github.com/sunerpy/pt-tools/issues/821)) ([6008945](https://github.com/sunerpy/pt-tools/commit/6008945a679f783e7f9fafed25e83b9ddd4d9916))


### Bug Fixes

* **core:** 保存站点时按编号原地更新 RSS，不再删掉重建 ([#816](https://github.com/sunerpy/pt-tools/issues/816)) ([8fe753c](https://github.com/sunerpy/pt-tools/commit/8fe753c9c8dadfbbe39fad9f855a4765a7ce5b2b))
* **site:** 做种体积不再把标题读成几千 PB，M-Team 做种统计改从 myPeerStatus 与做种列表取，取到 0 的计数存成 0 ([#822](https://github.com/sunerpy/pt-tools/issues/822)) ([829ba55](https://github.com/sunerpy/pt-tools/commit/829ba552b191a207c7abc2588a0942a3e93983c7))
* **subscribe:** 综艺副标题把集号写成期号时按标题的集号要，下载成功后自动记集号规则 ([#815](https://github.com/sunerpy/pt-tools/issues/815)) ([050f9e1](https://github.com/sunerpy/pt-tools/commit/050f9e1721e7aee4ceb6ed13c7bc5104a9eae56a))
* **web:** 删除单条 RSS 时一起删过滤规则关联，全局设置不再返回新版不用的两个字段，迁移备份文件名带上真实版本 ([#823](https://github.com/sunerpy/pt-tools/issues/823)) ([24d6294](https://github.com/sunerpy/pt-tools/commit/24d6294fcf3adac010172c8fa66dcd1196d6930f))

## [1.0.0-rc.49](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.48...v1.0.0-rc.49) (2026-11-01)


### Features

* **media:** 手动整理可以选这一次的整理方式，重试按选的方式 ([#811](https://github.com/sunerpy/pt-tools/issues/811)) ([e0388a1](https://github.com/sunerpy/pt-tools/commit/e0388a192a9e19776b7678df159c55bbfaf4bdcb))
* **media:** 整理入库可以手动指定一个文件或目录，自动识别或填 TMDB 编号 ([#808](https://github.com/sunerpy/pt-tools/issues/808)) ([5bd9b74](https://github.com/sunerpy/pt-tools/commit/5bd9b74a7d4338cc78b9c82813f861bda330e5d2))
* **site:** 新增北洋园（TJUPT），猫站补上副标题、时魔、做种体积与等级要求 ([#812](https://github.com/sunerpy/pt-tools/issues/812)) ([2e4e8b1](https://github.com/sunerpy/pt-tools/commit/2e4e8b1540826b3d6ed98e3bbc214e0dfb00e7de))


### Bug Fixes

* **cleanup:** 「不活跃」按最后活动时间判，预览写明受保护的种子为什么不删 ([#810](https://github.com/sunerpy/pt-tools/issues/810)) ([599aa14](https://github.com/sunerpy/pt-tools/commit/599aa148328073822b26dc59e971332c3d2d71a9))
* **push:** 推送的种子出现在下载器里以后不再按预留重复扣空间 ([#813](https://github.com/sunerpy/pt-tools/issues/813)) ([299726f](https://github.com/sunerpy/pt-tools/commit/299726f067402bd44c7f8ac8b5bc8232bbde1aa0))

## [1.0.0-rc.48](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.47...v1.0.0-rc.48) (2026-10-31)


### Features

* **notify:** 每日战报可以选统计前一天（默认）或当天截至发送时刻，标题写明统计的是哪一天 ([26f9588](https://github.com/sunerpy/pt-tools/commit/26f958891a33022321f2aeba1d83077aaaec10ed))
* **settings:** 全局设置加「站点代理」，选哪些站点走代理，保存后立即生效不用重启 ([ceaa04f](https://github.com/sunerpy/pt-tools/commit/ceaa04f0563dab74dc2fecc7d08fc9389febcf7e))
* **site:** BYR 补上等级规则，时魔从魔力值页读 ([#805](https://github.com/sunerpy/pt-tools/issues/805)) ([555dc2c](https://github.com/sunerpy/pt-tools/commit/555dc2c45c7f8391ebe1b804bc14d4dfbd2808fe))


### Bug Fixes

* **remote:** 配对会话关闭时不再截掉回应，修好远程访问的偶发测试失败 ([#802](https://github.com/sunerpy/pt-tools/issues/802)) ([0f59363](https://github.com/sunerpy/pt-tools/commit/0f593639abb372b891105417883e25a7e97ea640))
* **rss:** RSS 下载种子也按环境变量里的代理走，以前一直直连 ([ceaa04f](https://github.com/sunerpy/pt-tools/commit/ceaa04f0563dab74dc2fecc7d08fc9389febcf7e))

## [1.0.0-rc.47](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.46...v1.0.0-rc.47) (2026-10-31)


### Bug Fixes

* **site:** BYR 标为不支持签到，站点上没有签到页 ([d983d48](https://github.com/sunerpy/pt-tools/commit/d983d48e2db90c727efd33ab2ebca98f460a217f))
* **site:** BYR 的魔力值不再被用户详情页那一格盖成 0 ([d983d48](https://github.com/sunerpy/pt-tools/commit/d983d48e2db90c727efd33ab2ebca98f460a217f))

## [1.0.0-rc.46](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.45...v1.0.0-rc.46) (2026-10-30)


### Features

* **notify:** 辅种每轮结果推送到通知通道，也可以写进每日战报 ([17f25cb](https://github.com/sunerpy/pt-tools/commit/17f25cbb713563317b0205267ab4aede3afb0a1b))
* **reseed:** IYUU 请求计数、每天上限与请求间隔，被限流以后按 IYUU 给的时间冷却 ([17f25cb](https://github.com/sunerpy/pt-tools/commit/17f25cbb713563317b0205267ab4aede3afb0a1b))
* **reseed:** 辅种的站点用开关打开或关掉，全部关闭不再等于全部站点 ([17f25cb](https://github.com/sunerpy/pt-tools/commit/17f25cbb713563317b0205267ab4aede3afb0a1b))
* **reseed:** 辅种统计面板，按日、周、月、季、年或自定义范围查看 ([17f25cb](https://github.com/sunerpy/pt-tools/commit/17f25cbb713563317b0205267ab4aede3afb0a1b))
* **reseed:** 辅种记录可以筛选、分页、重试、删除与取消 ([17f25cb](https://github.com/sunerpy/pt-tools/commit/17f25cbb713563317b0205267ab4aede3afb0a1b))
* **reseed:** 辅种轮次可以暂停、停止与继续，提前停下的由下一轮接着查 ([17f25cb](https://github.com/sunerpy/pt-tools/commit/17f25cbb713563317b0205267ab4aede3afb0a1b))


### Bug Fixes

* **reseed:** IYUU 辅种遇到站点上已经删了的种子记为「站点已删除」，不再每 7 天重试 ([fed8867](https://github.com/sunerpy/pt-tools/commit/fed8867a11d61779b33445e87b2788a56b7e4604))
* **site:** 站点上已经删了的种子不再报「种子格式不对」：认出 M-Team 的「種子未找到」与 NexusPHP 的「没有该ID的种子」，日志记警告 ([fed8867](https://github.com/sunerpy/pt-tools/commit/fed8867a11d61779b33445e87b2788a56b7e4604))

## [1.0.0-rc.45](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.44...v1.0.0-rc.45) (2026-10-29)


### Features

* **brush:** 刷流收益按日、周、月、季、年分段查看（网页与 App） ([6686aea](https://github.com/sunerpy/pt-tools/commit/6686aeafce4ff4a6ad1ac8fa4ae7fc18f493630f))
* **chatops:** 后台通知的每一次投递记进操作审计，通知设置里显示最近一次失败的原因 ([6686aea](https://github.com/sunerpy/pt-tools/commit/6686aeafce4ff4a6ad1ac8fa4ae7fc18f493630f))
* **chatops:** 绑定页列出通道与收件人，名单里的账号可以在网页上直接绑定，没用掉的绑定码可以作废 ([6686aea](https://github.com/sunerpy/pt-tools/commit/6686aeafce4ff4a6ad1ac8fa4ae7fc18f493630f))


### Bug Fixes

* **extension:** 扩展通用识别站点的登录 Cookie，认不出格式时交给 pt-tools 先验证再保存 ([6686aea](https://github.com/sunerpy/pt-tools/commit/6686aeafce4ff4a6ad1ac8fa4ae7fc18f493630f))
* **notify:** QQ 与 Telegram 的每日战报、签到、追剧等通知补上收件人 ([6686aea](https://github.com/sunerpy/pt-tools/commit/6686aeafce4ff4a6ad1ac8fa4ae7fc18f493630f))
* **site:** BYR 续期换发的登录令牌接着用并存回设置 ([6686aea](https://github.com/sunerpy/pt-tools/commit/6686aeafce4ff4a6ad1ac8fa4ae7fc18f493630f))

## [1.0.0-rc.44](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.43...v1.0.0-rc.44) (2026-10-28)


### Features

* **mobile:** App 改成黑白主色，加入四套主题与描边图标 ([6b2e885](https://github.com/sunerpy/pt-tools/commit/6b2e8854cfcf87ce1f0a0c798afb2faa39468d38))
* **mobile:** App 里可以编辑追剧与刷流任务、分享统计海报 ([6b2e885](https://github.com/sunerpy/pt-tools/commit/6b2e8854cfcf87ce1f0a0c798afb2faa39468d38))

## [1.0.0-rc.43](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.42...v1.0.0-rc.43) (2026-10-27)


### Features

* **subscribe:** 订阅与追剧可以写标题包含、标题排除 ([#789](https://github.com/sunerpy/pt-tools/issues/789)) ([27d85f3](https://github.com/sunerpy/pt-tools/commit/27d85f3d47dd968d796b7fba624cc6e4664ef342))


### Bug Fixes

* **subscribe:** 综艺副标题把集号写成期号时按标题的集号 ([#788](https://github.com/sunerpy/pt-tools/issues/788)) ([f7c6649](https://github.com/sunerpy/pt-tools/commit/f7c664906923fd3025ff4ac514db6a707a4fd4ad))

## [1.0.0-rc.42](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.41...v1.0.0-rc.42) (2026-10-27)


### Bug Fixes

* **sites:** 请求站点按指数退避重试，二次验证不再误判，无穷分享率统一显示 ∞ ([#786](https://github.com/sunerpy/pt-tools/issues/786)) ([3b11395](https://github.com/sunerpy/pt-tools/commit/3b1139591bd51311a821223ac5f5f4b60c7dd6ef))

## [1.0.0-rc.41](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.40...v1.0.0-rc.41) (2026-10-27)


### Features

* **brush:** 刷流任务的运行记录：每一轮的结果、步骤与错误 ([#785](https://github.com/sunerpy/pt-tools/issues/785)) ([f47e9d9](https://github.com/sunerpy/pt-tools/commit/f47e9d92a37c18c2ca325090adadbfd145e76eee))


### Bug Fixes

* **sites:** OurBits 扩展同步认 ourbits_jwt，列表认出文字促销、H&R、副标题 ([#783](https://github.com/sunerpy/pt-tools/issues/783)) ([4abb62e](https://github.com/sunerpy/pt-tools/commit/4abb62e07501ebf1cfff4985ce485908b0147cde))

## [1.0.0-rc.40](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.39...v1.0.0-rc.40) (2026-10-26)


### Features

* **follow:** 修改追剧时直接改锁住的版本，可以从最近一次搜索找到的版本里选 ([#772](https://github.com/sunerpy/pt-tools/issues/772)) ([837a2a8](https://github.com/sunerpy/pt-tools/commit/837a2a8309c1ed9b4df09a1e1ac7ebd87018b4a1))
* **sites:** PTTime 补上等级要求，用户统计里的等级不再错成「小学」 ([#782](https://github.com/sunerpy/pt-tools/issues/782)) ([f267065](https://github.com/sunerpy/pt-tools/commit/f267065e1eec53dfe2f80bad3bbcf49b1ddedc3b))
* **ui:** 填下载器路径的地方都能选预设目录，也能直接输入 ([#781](https://github.com/sunerpy/pt-tools/issues/781)) ([04b78d2](https://github.com/sunerpy/pt-tools/commit/04b78d2870432a3d7c28ff0f18f62ae09cd5209d))


### Bug Fixes

* **brush:** 刷流任务的站点下拉框只列启用的站点 ([#778](https://github.com/sunerpy/pt-tools/issues/778)) ([b0a1159](https://github.com/sunerpy/pt-tools/commit/b0a1159177c7439621df48474a2cb20f92e4548f))
* **extension:** 弹窗先显示上次的结果；读不到登录状态时不再写未启用；认出上一级域名的 Cookie ([#771](https://github.com/sunerpy/pt-tools/issues/771)) ([4504f74](https://github.com/sunerpy/pt-tools/commit/4504f7456f981f48784018983f2ad4e3ffbf57a5))
* **extension:** 新版 NexusPHP 只有一个 c_secure_pass 时也算登录着 ([#775](https://github.com/sunerpy/pt-tools/issues/775)) ([25119f0](https://github.com/sunerpy/pt-tools/commit/25119f008f9ef90be2b4262137fc72b040f7d20b))
* **follow:** 改锁的提示按有没有搜到的版本来写；分辨率框放得下占位 ([#773](https://github.com/sunerpy/pt-tools/issues/773)) ([a2b77da](https://github.com/sunerpy/pt-tools/commit/a2b77da8ae1758b7fd7c9de6b455e971e756070a))
* **follow:** 整季包补缺的集时只下缺的集，库里已有的设成不下载 ([#774](https://github.com/sunerpy/pt-tools/issues/774)) ([86164b4](https://github.com/sunerpy/pt-tools/commit/86164b4b8d528790aa6fdca490cc3fe1ada589e7))
* **follow:** 清掉版本锁以后不再按库里已有的集锁回去，下一个下载成功的版本成为新锁 ([#769](https://github.com/sunerpy/pt-tools/issues/769)) ([b0708be](https://github.com/sunerpy/pt-tools/commit/b0708bef7cd350031dbb91fbb94b2dbae429c28a))
* **search:** 指定的站点都没有启用时不再变成搜所有站点 ([#776](https://github.com/sunerpy/pt-tools/issues/776)) ([8a2fd04](https://github.com/sunerpy/pt-tools/commit/8a2fd0433e128d78cf09e017eaeb8056235397e3))
* **search:** 搜索结果的下载地址用站点注册的 ID，星陨阁等站点下载不再 404 ([#777](https://github.com/sunerpy/pt-tools/issues/777)) ([9c7d29c](https://github.com/sunerpy/pt-tools/commit/9c7d29c0e24a147e920c2740bad7ba51f8426004))
* **sites:** PTTime 读出免费结束时间；优惠映射按最长的关键词匹配 ([#780](https://github.com/sunerpy/pt-tools/issues/780)) ([5aa7341](https://github.com/sunerpy/pt-tools/commit/5aa734120d510771963bdf91711e5cf5c48f7a25))

## [1.0.0-rc.39](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.38...v1.0.0-rc.39) (2026-10-23)


### Bug Fixes

* **login:** 发封号提醒前先探测一次；Rousi 最近活跃只认站点记录，凭据写明是个人 API Key ([#767](https://github.com/sunerpy/pt-tools/issues/767)) ([a064718](https://github.com/sunerpy/pt-tools/commit/a064718fad5359c29e459025ef8f2cac7db58f36))

## [1.0.0-rc.38](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.37...v1.0.0-rc.38) (2026-10-23)


### Bug Fixes

* **brush:** M-Team 刷流可选读综合区、成人区或两个都读，单种免费的种子不再扫不到 ([#765](https://github.com/sunerpy/pt-tools/issues/765)) ([8c484e4](https://github.com/sunerpy/pt-tools/commit/8c484e4a7e5deb25fe8feae6770a31c1e60a8969))
* **extension:** 定时同步「全部站点」也推 pt-tools 里停用的站点，只存 Cookie、不替用户启用 ([#764](https://github.com/sunerpy/pt-tools/issues/764)) ([0014015](https://github.com/sunerpy/pt-tools/commit/0014015ca9346284e37c4df628f70c3304dae455))
* **webui:** 走查修页面缺陷：表格列宽、下载器视图面板、长表单贴底保存、站点「未探测」、导出默认打码用户名 ([#763](https://github.com/sunerpy/pt-tools/issues/763)) ([057399f](https://github.com/sunerpy/pt-tools/commit/057399f7333a9de89c8512ed2e4d971e0ae9ebed))

## [1.0.0-rc.37](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.36...v1.0.0-rc.37) (2026-10-22)


### Features

* **api:** 配置网关：经 MCP 工具与 App API 读改大部分配置，密钥只写不读，新增 app:config 权限 ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **assistant:** AI 助手对话页改版：显示推理内容与工具调用，可选模型与推理等级，能带图片与文本附件，上下文到阈值自动压缩 ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **assistant:** 会产生变更的工具先给差异预览，确认后才执行 ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **assistant:** 语音输入（Voltip） ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **attendance:** 自动签到独立页与按天的签到详情，HDSky、OpenCD 的验证码与 PTCHDBits、52PT 的答题交给 AI，支持 Rousi Pro 签到 ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **mcp:** MCP 接入开关与路径（新装默认关），补齐追剧、重新整理与重新刮削的工具 ([0dd1ed7](https://github.com/sunerpy/pt-tools/commit/0dd1ed7e49914f4ae3de372447ab2f25da02c276))
* **media:** 一键追剧：剧集订阅按播出时间或定时搜索，版本锁、每集台账、综艺集号与运行记录 ([#758](https://github.com/sunerpy/pt-tools/issues/758)) ([22f2dd8](https://github.com/sunerpy/pt-tools/commit/22f2dd8e2c60a531c76525938d94bf81665ac636))
* **media:** 刮削按项选来源（TMDB、豆瓣、Bangumi、Fanart.tv、OMDb），整理历史记刮削结果、可以重新刮削 ([#757](https://github.com/sunerpy/pt-tools/issues/757)) ([bd5b2a1](https://github.com/sunerpy/pt-tools/commit/bd5b2a18c4ab3288a7e1e9a747edcf47d9e6e90d))
* **media:** 识别比对 TMDB 各语言译名、NFO 主要评分写在最后、发布构建可以内置 TMDB Key ([0545474](https://github.com/sunerpy/pt-tools/commit/054547461ee9057671eb7473db6edb0d8a7c137d))
* **media:** 追剧定时可按间隔或 cron，种子能重新整理与刮削，订阅可以带站点、下载器与保存路径 ([0dd1ed7](https://github.com/sunerpy/pt-tools/commit/0dd1ed7e49914f4ae3de372447ab2f25da02c276))
* **rss:** 「调度器」改名「RSS 任务」，加状态接口与没在运行时的提示条 ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **rss:** 过滤规则试跑可以选一个 RSS 现拉实时数据，站点详情的 RSS 能先试一下 ([0dd1ed7](https://github.com/sunerpy/pt-tools/commit/0dd1ed7e49914f4ae3de372447ab2f25da02c276))
* **webui:** 宽屏两栏布局，浏览器扩展弹窗的主页改成「我的站点」 ([8b33244](https://github.com/sunerpy/pt-tools/commit/8b33244286fe1d4ef18eb44a7753466ea11fdceb))
* **webui:** 数据导出海报五种样式（便当、素笺、夜幕、回顾、小票），预览就是导出的图 ([#762](https://github.com/sunerpy/pt-tools/issues/762)) ([17b676a](https://github.com/sunerpy/pt-tools/commit/17b676af15dd4366bf3e382c9f5b3358e279ef46))


### Bug Fixes

* **build:** Go 升到 1.26.10（标准库安全修复） ([#754](https://github.com/sunerpy/pt-tools/issues/754)) ([128c496](https://github.com/sunerpy/pt-tools/commit/128c496c44f40b9f0aabc29472a8fce697ab040b))
* **media:** 追剧按真实下载修正：下载种子文件自动重试（所有站点）、没做完的提前重搜、认领按选中的文件认集 ([#759](https://github.com/sunerpy/pt-tools/issues/759)) ([fb6dfbc](https://github.com/sunerpy/pt-tools/commit/fb6dfbcee82d5362784a9c150722cf96b6a3ca29))
* **rss:** 取 RSS 的错误分成中文提示、不再带完整地址，示例里的占位地址不开任务、不让保存 ([0dd1ed7](https://github.com/sunerpy/pt-tools/commit/0dd1ed7e49914f4ae3de372447ab2f25da02c276))
* **site:** 取用户信息时少了几页也回部分结果，HDSky、SSD 不再整次失败 ([#760](https://github.com/sunerpy/pt-tools/issues/760)) ([47d3ff7](https://github.com/sunerpy/pt-tools/commit/47d3ff7d291800db9db51bbb5e49e98a45c10420))
* **webui:** 所有弹窗限高，页头页脚固定、正文滚动 ([0dd1ed7](https://github.com/sunerpy/pt-tools/commit/0dd1ed7e49914f4ae3de372447ab2f25da02c276))

## [1.0.0-rc.36](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.35...v1.0.0-rc.36) (2026-10-17)


### Features

* **hdarea:** 支持 HDArea 每日自动签到 ([#744](https://github.com/sunerpy/pt-tools/issues/744)) ([323ee3f](https://github.com/sunerpy/pt-tools/commit/323ee3f40c29cee7725b2917130b4a86af13bcf4))


### Bug Fixes

* **sites:** 修正 CrabPT/GameGamePT/HDArea/OpenCD 的积分、分享率与时魔解析 ([#742](https://github.com/sunerpy/pt-tools/issues/742)) ([ca8691a](https://github.com/sunerpy/pt-tools/commit/ca8691a7a2b92903d038349c0e7116cdf292f823))
* **sites:** 分享率不到 1 时不再取到颜色值，GameGamePT 无穷分享率按 9999999 记 ([#747](https://github.com/sunerpy/pt-tools/issues/747)) ([b9f48ad](https://github.com/sunerpy/pt-tools/commit/b9f48ad1fe6f04fa19393acba56643c71e3679e5))
* **version:** 预发版改用 semver 库比较，修复旧版本被当成新版本 ([#743](https://github.com/sunerpy/pt-tools/issues/743)) ([8bc4621](https://github.com/sunerpy/pt-tools/commit/8bc4621b00241e766379c1a5dca3d363027c3e0f))

## [1.0.0-rc.35](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.34...v1.0.0-rc.35) (2026-10-16)


### Bug Fixes

* **brush:** 站点规则里没有 H&R 做种时长时按站点设置算，整站 H&R 也能刷流 ([#738](https://github.com/sunerpy/pt-tools/issues/738)) ([375ef23](https://github.com/sunerpy/pt-tools/commit/375ef23b5116210cf3f5f089bd9c0ef3f10d1a30)), closes [#727](https://github.com/sunerpy/pt-tools/issues/727)

## [1.0.0-rc.34](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.33...v1.0.0-rc.34) (2026-10-16)


### Bug Fixes

* **rss:** 已推送种子的来源与规则只跟着同一份资格一起写 ([#736](https://github.com/sunerpy/pt-tools/issues/736)) ([b52a125](https://github.com/sunerpy/pt-tools/commit/b52a12503c1dd8a7cf5cd172a5b9015112cf4e67))

## [1.0.0-rc.33](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.32...v1.0.0-rc.33) (2026-10-16)


### Bug Fixes

* **rss:** 已推送的种子每轮刷新来源与命中的过滤规则，命中数按推送时的规则 ([#734](https://github.com/sunerpy/pt-tools/issues/734)) ([fafee29](https://github.com/sunerpy/pt-tools/commit/fafee29344866e1a7c6541fa6865dd8d3c0f0804))

## [1.0.0-rc.32](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.31...v1.0.0-rc.32) (2026-10-16)


### Bug Fixes

* **push:** 暂存按文件名对应记录、计划暂停已到不开始、每轮刷新已有记录 ([#732](https://github.com/sunerpy/pt-tools/issues/732)) ([0b4e3b8](https://github.com/sunerpy/pt-tools/commit/0b4e3b8c669dfead8a088b085ac67e7d528c4136))

## [1.0.0-rc.31](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.30...v1.0.0-rc.31) (2026-10-16)


### Features

* **push:** 免费资格门禁、RSS 暂存归属与到期暂停确认 ([#730](https://github.com/sunerpy/pt-tools/issues/730)) ([283d51c](https://github.com/sunerpy/pt-tools/commit/283d51cf22bbbee3ff4dac47705aa4a1ddfe21ac))

## [1.0.0-rc.30](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.29...v1.0.0-rc.30) (2026-10-15)


### Features

* **cleanup:** 自动删种可以先预览会删哪些，页面写明上一轮的结果 ([#715](https://github.com/sunerpy/pt-tools/issues/715)) ([cb5cb19](https://github.com/sunerpy/pt-tools/commit/cb5cb195047e76479410bfaecc74c7c1dd2ee360))
* **media:** TMDB 接口地址与图片地址可以换 ([#707](https://github.com/sunerpy/pt-tools/issues/707)) ([1f9a3b5](https://github.com/sunerpy/pt-tools/commit/1f9a3b5e8640e7d124b8382a83662c2147b93b82))
* **media:** 刮削内容可以分别开关，海报与 Logo 可以选图片语言 ([#709](https://github.com/sunerpy/pt-tools/issues/709)) ([7626961](https://github.com/sunerpy/pt-tools/commit/7626961427c88d64e7537cd394e30ce2340da5f9))
* **media:** 刮削的简介与评分可以用豆瓣的 ([#713](https://github.com/sunerpy/pt-tools/issues/713)) ([42d10c8](https://github.com/sunerpy/pt-tools/commit/42d10c87c2372987105ed183603eef07e6c72ce7))
* **media:** 整理入库可以按二级分类放进子目录 ([#710](https://github.com/sunerpy/pt-tools/issues/710)) ([c0ac37a](https://github.com/sunerpy/pt-tools/commit/c0ac37a4b83294161fadf372941a666cdb899da1))
* **media:** 整理时同名的旧版本可以按策略替换 ([#711](https://github.com/sunerpy/pt-tools/issues/711)) ([d92cd88](https://github.com/sunerpy/pt-tools/commit/d92cd8826c1bc9fd55450dd0c53de47929d2f970))
* **media:** 没填 TMDB API Key 时媒体页写明要用它、带链接；整理设置写明扫描的上次与下次 ([#717](https://github.com/sunerpy/pt-tools/issues/717)) ([fd4aea8](https://github.com/sunerpy/pt-tools/commit/fd4aea85f9cb8e6f7ada7dc8fe1a1721dbfa45bf))
* **media:** 目录监控：放进监控目录的视频按媒体库整理 ([#712](https://github.com/sunerpy/pt-tools/issues/712)) ([8ce72f3](https://github.com/sunerpy/pt-tools/commit/8ce72f3dd5fa542d6902ab4f64d5a9c5cee4f302))
* **notify:** 「最近的通知」列出 RSS 与后台通知，结果写中文 ([#725](https://github.com/sunerpy/pt-tools/issues/725)) ([06bd700](https://github.com/sunerpy/pt-tools/commit/06bd7009227840c36f818d90d9cb9dfb649ef756))
* **notify:** 通知通道的投递统计算上签到、战报等后台通知，按来源写明 ([#719](https://github.com/sunerpy/pt-tools/issues/719)) ([5ec3785](https://github.com/sunerpy/pt-tools/commit/5ec3785b32d0fbde2cc45e1f97ea4f8a512488ad))
* **qbit:** qB 兼容入口的监听地址在页面上设，页面写明状态与登录情况 ([#714](https://github.com/sunerpy/pt-tools/issues/714)) ([832133d](https://github.com/sunerpy/pt-tools/commit/832133d61e08b980076fa9c5a4ba8e8cd6eff233))
* **settings:** IYUU 辅种与 CookieCloud 写明每项填什么，以及上次与下次运行 ([#716](https://github.com/sunerpy/pt-tools/issues/716)) ([d09df4a](https://github.com/sunerpy/pt-tools/commit/d09df4a4831d2a5c9d814938bcd7feac861c97dc))
* **settings:** 失效种子定时扫描写明上次与下次，保号配置写明探测周期与签到时间窗在哪 ([#718](https://github.com/sunerpy/pt-tools/issues/718)) ([58a6479](https://github.com/sunerpy/pt-tools/commit/58a6479503387d350cd08b15886eb0701435adb2))


### Bug Fixes

* **build:** CloakBrowser 的 compose 示例改用存在的镜像标签、正确的端口与数据目录 ([#722](https://github.com/sunerpy/pt-tools/issues/722)) ([4ad01a8](https://github.com/sunerpy/pt-tools/commit/4ad01a8b1b1f95438fea0b06a1a1f6296f02f493))
* **cloak:** 登录探测的后备能连上现在的 CloakBrowser-Manager，compose 示例的镜像与健康检查 ([#724](https://github.com/sunerpy/pt-tools/issues/724)) ([3c666ef](https://github.com/sunerpy/pt-tools/commit/3c666ef536b707665b88cf271e427571b76507b2))
* **settings:** 读不到下载器列表时失效种子扫描下一次检查就重试 ([#726](https://github.com/sunerpy/pt-tools/issues/726)) ([a6f1cd9](https://github.com/sunerpy/pt-tools/commit/a6f1cd91fef5a1d07c220825c3db60eba449275b))
* **web:** 媒体、qB 兼容入口、远程访问等 14 个页面在导航上高亮自己 ([#720](https://github.com/sunerpy/pt-tools/issues/720)) ([ff12c2c](https://github.com/sunerpy/pt-tools/commit/ff12c2ca88d9cdfb8bbd7a7412f7fd33ab0c629c))

## [1.0.0-rc.29](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.28...v1.0.0-rc.29) (2026-10-14)


### Features

* **remote:** relay 留空时默认用内置的托管 relay，可以关掉只直连 ([#705](https://github.com/sunerpy/pt-tools/issues/705)) ([9ebea36](https://github.com/sunerpy/pt-tools/commit/9ebea3643a787d0a1df50154b4ddac7715ad1f3b))

## [1.0.0-rc.28](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.27...v1.0.0-rc.28) (2026-10-14)


### Features

* **mobile:** App 跟着 pt-tools 的 Release 一起发布 ([#703](https://github.com/sunerpy/pt-tools/issues/703)) ([142a7b5](https://github.com/sunerpy/pt-tools/commit/142a7b5b566da2ad5ca0ff5e3f5aa54a98c8c74e))

## [1.0.0-rc.27](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.26...v1.0.0-rc.27) (2026-10-13)


### Features

* **app-api:** 在 App API 里管理消息模板 ([#685](https://github.com/sunerpy/pt-tools/issues/685)) ([30ed23a](https://github.com/sunerpy/pt-tools/commit/30ed23a3a66b4d8fbfef1f92eaabe79ee43ade9d))
* **chatops:** ChatOps 命令回复与 AI 助手回复可以套用消息模板 ([#684](https://github.com/sunerpy/pt-tools/issues/684)) ([9d3ed66](https://github.com/sunerpy/pt-tools/commit/9d3ed662bdabc6c1d7f81cddcd92da7adadc7123))
* **extension:** 定时同步 Cookie，并可加密上传到 CookieCloud ([#686](https://github.com/sunerpy/pt-tools/issues/686)) ([9e3db1c](https://github.com/sunerpy/pt-tools/commit/9e3db1c6fdbd45d6817d811f79d730704594ccc6))
* **notify:** Webhook 可以按响应内容判断成败 ([#683](https://github.com/sunerpy/pt-tools/issues/683)) ([5a5734d](https://github.com/sunerpy/pt-tools/commit/5a5734d30a62634153b62fe0e57620ed1f43f8f2))


### Bug Fixes

* **extension:** 定时同步把没有可用 Cookie 的站点按名字报出来 ([#688](https://github.com/sunerpy/pt-tools/issues/688)) ([baaa57b](https://github.com/sunerpy/pt-tools/commit/baaa57b8361e905b9109347230ad1509179a74a1))
* **sitelogin:** 没写最近动向选择器的 NexusPHP 站点不再报解析失败 ([#680](https://github.com/sunerpy/pt-tools/issues/680)) ([c9afa5b](https://github.com/sunerpy/pt-tools/commit/c9afa5bff949b859261db320a13aa5e6d4ec99a6))
* **site:** NexusPHP 用户详情页的实际上传、下载量按通用写法取 ([#682](https://github.com/sunerpy/pt-tools/issues/682)) ([0972481](https://github.com/sunerpy/pt-tools/commit/097248113d4b6df8546cda383c8921918f9f5ff8))
* **site:** 上游 NexusPHP 做种汇总的条数解析成 0（[#332](https://github.com/sunerpy/pt-tools/issues/332)） ([#687](https://github.com/sunerpy/pt-tools/issues/687)) ([5bd0fff](https://github.com/sunerpy/pt-tools/commit/5bd0fffab312b837263e7dccea0ec415ac3cac48))
* **web:** 过滤规则的用途经接口存取，列表加一列用途 ([#678](https://github.com/sunerpy/pt-tools/issues/678)) ([e93f040](https://github.com/sunerpy/pt-tools/commit/e93f04099dd8628629f57a79eeefcaaf96591f01))

## [1.0.0-rc.26](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.25...v1.0.0-rc.26) (2026-10-13)


### Features

* **chatops:** 消息模板：按事件自定义通知的标题与正文 ([#673](https://github.com/sunerpy/pt-tools/issues/673)) ([92bcbff](https://github.com/sunerpy/pt-tools/commit/92bcbff2df3bb2410abbd86d3fc6e3c5129922c2))
* **chatops:** 自定义 Webhook 请求：方法、格式、请求体模板与预设 ([#676](https://github.com/sunerpy/pt-tools/issues/676)) ([f9ee075](https://github.com/sunerpy/pt-tools/commit/f9ee075207bb9fc31c7c26f2290a08fbf58cbf99))

## [1.0.0-rc.25](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.24...v1.0.0-rc.25) (2026-10-12)


### Features

* **assistant:** 服务商加 Groq 与 Google AI Studio，支持获取模型列表 ([#668](https://github.com/sunerpy/pt-tools/issues/668)) ([916a101](https://github.com/sunerpy/pt-tools/commit/916a101e896c1e05c33e52427fa893f1e8ad56e9))

## [1.0.0-rc.24](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.23...v1.0.0-rc.24) (2026-10-11)


### Features

* **assistant:** App 里的 AI 助手 ([#665](https://github.com/sunerpy/pt-tools/issues/665)) ([73bbae4](https://github.com/sunerpy/pt-tools/commit/73bbae466da1a294199bbbaa133e647c0bb38d2f))
* **assistant:** 内置 AI 助手（核心与网页） ([#662](https://github.com/sunerpy/pt-tools/issues/662)) ([7d4eb79](https://github.com/sunerpy/pt-tools/commit/7d4eb794e7d7e2efab48f2b8c3017f3b07e0c211))
* **assistant:** 通知渠道里的 AI 助手 ([#664](https://github.com/sunerpy/pt-tools/issues/664)) ([42d2a42](https://github.com/sunerpy/pt-tools/commit/42d2a4241cdf746edcc3f38f532bf4d73835106d))


### Bug Fixes

* **assistant:** 兼容 DeepSeek 经 OpenAI 兼容网关时的工具调用 ([#666](https://github.com/sunerpy/pt-tools/issues/666)) ([160fab7](https://github.com/sunerpy/pt-tools/commit/160fab709ae518e4887b77445869532c2b88c437))

## [1.0.0-rc.23](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.22...v1.0.0-rc.23) (2026-10-11)


### Bug Fixes

* 到期重试不被关着的开关挤占、过滤规则建立原子化、relay 收尾核对待收尾 ([#660](https://github.com/sunerpy/pt-tools/issues/660)) ([08a8397](https://github.com/sunerpy/pt-tools/commit/08a839757b4c12af2ebeb91a084748dce22cea6a))

## [1.0.0-rc.22](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.21...v1.0.0-rc.22) (2026-10-11)


### Bug Fixes

* 1.0.0-rc 报告里的已知问题（半价种子、整理重试、App 撤销提示等） ([#658](https://github.com/sunerpy/pt-tools/issues/658)) ([ac494fb](https://github.com/sunerpy/pt-tools/commit/ac494fbb06612aed385d41818c98ed7e8644833c))

## [1.0.0-rc.21](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.20...v1.0.0-rc.21) (2026-10-10)


### Features

* **deploy:** 托管 relay 可以放在负载均衡器后面（--bind） ([#656](https://github.com/sunerpy/pt-tools/issues/656)) ([d7049ff](https://github.com/sunerpy/pt-tools/commit/d7049ff9d99a19f75630d0a4ba25a9505040b142))

## [1.0.0-rc.20](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.19...v1.0.0-rc.20) (2026-10-10)


### Features

* **release:** 发布与部署流水线（M18） ([#654](https://github.com/sunerpy/pt-tools/issues/654)) ([2aa2685](https://github.com/sunerpy/pt-tools/commit/2aa268584624418c2f0d94c09286f63b85e06dda))

## [1.0.0-rc.19](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.18...v1.0.0-rc.19) (2026-10-10)


### Features

* **relay:** 健康检查、监控、连接数上限与平滑重启 ([#652](https://github.com/sunerpy/pt-tools/issues/652)) ([99765e1](https://github.com/sunerpy/pt-tools/commit/99765e1000b0bc688258cd25f722c20cdbd153e0))

## [1.0.0-rc.18](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.17...v1.0.0-rc.18) (2026-10-10)


### Features

* **app:** 手机 App（M17） ([#650](https://github.com/sunerpy/pt-tools/issues/650)) ([285bd46](https://github.com/sunerpy/pt-tools/commit/285bd4681bc03314ae9cb48f23446f976ce0f2fc))

## [1.0.0-rc.17](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.16...v1.0.0-rc.17) (2026-10-09)


### Features

* **remote:** relay 的 Go 自建版与 Cloudflare 版（M16） ([#648](https://github.com/sunerpy/pt-tools/issues/648)) ([9ce0421](https://github.com/sunerpy/pt-tools/commit/9ce0421ce08cf1941f2254b68a9cb65839420d95))

## [1.0.0-rc.16](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.15...v1.0.0-rc.16) (2026-10-09)


### Features

* **remote:** 远程访问协议与主机端（M15） ([#645](https://github.com/sunerpy/pt-tools/issues/645)) ([3fb885e](https://github.com/sunerpy/pt-tools/commit/3fb885eca15bdb69cc681da3e59835744fd320f3))


### Bug Fixes

* **build:** Go 升到 1.26.9（标准库安全修复） ([#646](https://github.com/sunerpy/pt-tools/issues/646)) ([9b03686](https://github.com/sunerpy/pt-tools/commit/9b036862605d4f631edb461d9d384e9ec4bad709))

## [1.0.0-rc.15](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.14...v1.0.0-rc.15) (2026-10-08)


### Features

* **mcp:** MCP 接入（M14） ([#643](https://github.com/sunerpy/pt-tools/issues/643)) ([52af554](https://github.com/sunerpy/pt-tools/commit/52af554e8ed386d96feaed02ba242c08ff76b64d))

## [1.0.0-rc.14](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.13...v1.0.0-rc.14) (2026-10-08)


### Features

* **web:** qB 兼容入口（M13） ([#641](https://github.com/sunerpy/pt-tools/issues/641)) ([5e885fb](https://github.com/sunerpy/pt-tools/commit/5e885fb342a3b77d3692998bcc8fa74bbc0be4fe))

## [1.0.0-rc.13](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.12...v1.0.0-rc.13) (2026-10-08)


### Features

* **web:** API 令牌与 App API v1（M12） ([#639](https://github.com/sunerpy/pt-tools/issues/639)) ([853e5f7](https://github.com/sunerpy/pt-tools/commit/853e5f795e746cedaac66b96dc1382285f8b83d9))

## [1.0.0-rc.12](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.11...v1.0.0-rc.12) (2026-10-08)


### Features

* **media:** 订阅、洗版、豆瓣想看与探索 ([#637](https://github.com/sunerpy/pt-tools/issues/637)) ([dd140ce](https://github.com/sunerpy/pt-tools/commit/dd140cecec863458570f4ae311f6cdef8d33f7c5))

## [1.0.0-rc.11](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.10...v1.0.0-rc.11) (2026-10-07)


### Features

* **media:** 整理入库、刮削与媒体服务器 ([#634](https://github.com/sunerpy/pt-tools/issues/634)) ([2554e53](https://github.com/sunerpy/pt-tools/commit/2554e53a18ae7c576b34606e2245c351b3a87559))


### Bug Fixes

* **scheduler:** 配置重载与停止调度器之间的数据竞争 ([#636](https://github.com/sunerpy/pt-tools/issues/636)) ([1aed807](https://github.com/sunerpy/pt-tools/commit/1aed807548170354ea0fac559ce6775b4dee6ab6))

## [1.0.0-rc.10](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.9...v1.0.0-rc.10) (2026-10-07)


### Features

* **media:** 媒体识别：标题解析、TMDB 匹配与 IMDb、豆瓣编号 ([#632](https://github.com/sunerpy/pt-tools/issues/632)) ([85102ed](https://github.com/sunerpy/pt-tools/commit/85102ed652cd1be8735c699416a6f916de3b9020))

## [1.0.0-rc.9](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.8...v1.0.0-rc.9) (2026-10-07)


### Features

* **notify:** 新增 Bark、Server 酱、ntfy、钉钉、飞书通知通道 ([#630](https://github.com/sunerpy/pt-tools/issues/630)) ([730ee31](https://github.com/sunerpy/pt-tools/commit/730ee31a7721377b1bcbdd63bacd8bef5c25c480))

## [1.0.0-rc.8](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.7...v1.0.0-rc.8) (2026-10-07)


### Features

* **cookiecloud:** CookieCloud 导入 ([#628](https://github.com/sunerpy/pt-tools/issues/628)) ([34ea75a](https://github.com/sunerpy/pt-tools/commit/34ea75ac3f1efdf99ebdb56d292258572494d27e))

## [1.0.0-rc.7](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.6...v1.0.0-rc.7) (2026-10-07)


### Features

* **reseed:** IYUU 辅种 ([#626](https://github.com/sunerpy/pt-tools/issues/626)) ([37ab2b2](https://github.com/sunerpy/pt-tools/commit/37ab2b292f804341c430ce42b3215be096ead47d))

## [1.0.0-rc.6](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.5...v1.0.0-rc.6) (2026-10-07)


### Features

* **transfer:** 转移做种（M5） ([#624](https://github.com/sunerpy/pt-tools/issues/624)) ([459d19f](https://github.com/sunerpy/pt-tools/commit/459d19fc33063ac03d4923e46094b6787e6d98dd))

## [1.0.0-rc.5](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.4...v1.0.0-rc.5) (2026-10-07)


### Features

* **downloader:** 下载器能力扩展与下载器助手（M4） ([#622](https://github.com/sunerpy/pt-tools/issues/622)) ([6289db4](https://github.com/sunerpy/pt-tools/commit/6289db4d27a04b1b192bab9ece89ace8dc9e8550))

## [1.0.0-rc.4](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.3...v1.0.0-rc.4) (2026-10-06)


### Features

* **deploy:** NAS 应用定义、国内镜像与入口脚本修复 ([#618](https://github.com/sunerpy/pt-tools/issues/618)) ([2ff3604](https://github.com/sunerpy/pt-tools/commit/2ff36048eb7c47299aa5202fac656a838bf8ffc5))

## [1.0.0-rc.3](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.2...v1.0.0-rc.3) (2026-10-06)


### Features

* **brush:** 刷流任务：按条件选种、按规则删种、收益统计 ([#605](https://github.com/sunerpy/pt-tools/issues/605)) ([d30ace9](https://github.com/sunerpy/pt-tools/commit/d30ace94359d5a964f1d11c6c5203657b9b0bc50))
* **userinfo:** 站点数据每日快照、周期增量与每日战报 ([#602](https://github.com/sunerpy/pt-tools/issues/602)) ([4b8c86b](https://github.com/sunerpy/pt-tools/commit/4b8c86bfd4070e02417f66bf1d900395c579494c))


### Bug Fixes

* **site:** 走过代理的请求之后，没配代理的请求不再被带进那个代理 ([#604](https://github.com/sunerpy/pt-tools/issues/604)) ([e7ecce2](https://github.com/sunerpy/pt-tools/commit/e7ecce23b1d4946f931eaac9dbe327a6b4cb0dda))

## [1.0.0-rc.2](https://github.com/sunerpy/pt-tools/compare/v1.0.0-rc.1...v1.0.0-rc.2) (2026-10-06)


### Bug Fixes

* **cmd:** 关闭流程按顺序停后台任务、调度器与下载器，Telegram 健康跟随长轮询 ([#599](https://github.com/sunerpy/pt-tools/issues/599)) ([da78bac](https://github.com/sunerpy/pt-tools/commit/da78bacf70d7329b78901105f6d91b28692a57f3))
* **extension:** 采集脱敏、多域 Cookie、Pending Action 与存储并发的问题 ([#601](https://github.com/sunerpy/pt-tools/issues/601)) ([00646b6](https://github.com/sunerpy/pt-tools/commit/00646b6d3bccbb53d696290658b5afefef44a696))
* **frontend:** 详情页切换参数时重新加载，RSS 链接不进控制台，保存与轮询的错误处理 ([#598](https://github.com/sunerpy/pt-tools/issues/598)) ([415cad4](https://github.com/sunerpy/pt-tools/commit/415cad477ae486aba98439bb55e64b8177b81074))
* **internal:** 推送闸门补齐 RSS 站点容量与待占用空间 fail-closed ([#594](https://github.com/sunerpy/pt-tools/issues/594)) ([06b00ff](https://github.com/sunerpy/pt-tools/commit/06b00ff0c8fdef3b6856f2eb69e36baea475cf3f))
* **notify:** 通知投递去重、outbox 经运行中通道重试、企业微信识别业务错误 ([#596](https://github.com/sunerpy/pt-tools/issues/596)) ([e41bd35](https://github.com/sunerpy/pt-tools/commit/e41bd35611fb4ef508578ebd92f0be6618daaa99))
* **scheduler:** 停止任务只停 RSS，修复重载、任务计数与监控停止的竞态 ([#591](https://github.com/sunerpy/pt-tools/issues/591)) ([5d005f8](https://github.com/sunerpy/pt-tools/commit/5d005f8f9ab8ce5dc9d4616f6555e2316a92a68e))
* **scheduler:** 免费到期监控不关共享下载器、防重复处理、批次轮转 ([#592](https://github.com/sunerpy/pt-tools/issues/592)) ([4f59eb8](https://github.com/sunerpy/pt-tools/commit/4f59eb895568ab236ad808389fdd2ee9ca824184))
* **scheduler:** 紧急清理计入已选中种子，保留数据时不再额外删种 ([#595](https://github.com/sunerpy/pt-tools/issues/595)) ([03c4181](https://github.com/sunerpy/pt-tools/commit/03c41814594a1d821c842a2b6f379ef26cdb682a))
* **sitelogin:** 登录探测按哨兵错误归类失败原因，出错的搜索结果不进缓存 ([#597](https://github.com/sunerpy/pt-tools/issues/597)) ([6233a03](https://github.com/sunerpy/pt-tools/commit/6233a03c9f0d92241512a85a0376b57a72010f3d))
* 迁移原子化、批量下载限额、验证接口与审计如实报告结果 ([#600](https://github.com/sunerpy/pt-tools/issues/600)) ([aad1a6e](https://github.com/sunerpy/pt-tools/commit/aad1a6e950b080fa9d3aa337c057e756af20f86d))

## [1.0.0-rc.1](https://github.com/sunerpy/pt-tools/compare/v0.49.0-rc.6...v1.0.0-rc.1) (2026-10-06)


### Bug Fixes

* **chatops:** 绑定按通道隔离，QQ 通道鉴权与连接管理加固 ([#588](https://github.com/sunerpy/pt-tools/issues/588)) ([789434a](https://github.com/sunerpy/pt-tools/commit/789434a4412ad29f1e022ba022fd82a58a9a7872))
* **core:** 密钥文件损坏时不再被覆盖，密钥与库里密文对不上时拒绝启动 ([#590](https://github.com/sunerpy/pt-tools/issues/590)) ([b927ea2](https://github.com/sunerpy/pt-tools/commit/b927ea231d29d030692d9a63d5d468d3cc597767))
* **site:** 修复站点驱动的凭证外泄与种子下载失败 ([#585](https://github.com/sunerpy/pt-tools/issues/585)) ([7783387](https://github.com/sunerpy/pt-tools/commit/77833871155286cb83558ddbf9e94d5567d63c37))
* **version:** 自升级核对 checksums.txt，Web 发起的升级不再被取消 ([#589](https://github.com/sunerpy/pt-tools/issues/589)) ([6e8c599](https://github.com/sunerpy/pt-tools/commit/6e8c59931548c2abaa66529ca95c7638c22b2de8))
* **web:** 会话与登录加固，日志里的订阅地址脱敏 ([#587](https://github.com/sunerpy/pt-tools/issues/587)) ([380a25d](https://github.com/sunerpy/pt-tools/commit/380a25d0042736ad9644bb88fefa1dbfa37e0d26))

## [0.49.0-rc.6](https://github.com/sunerpy/pt-tools/compare/v0.49.0-rc.5...v0.49.0-rc.6) (2026-10-05)


### Bug Fixes

* **web:** 自动停用不可用站点时保留凭证 ([#583](https://github.com/sunerpy/pt-tools/issues/583)) ([c92f2cb](https://github.com/sunerpy/pt-tools/commit/c92f2cbf6cc148b85a5ecc43ab34c97b2bc26729))

## [0.49.0-rc.5](https://github.com/sunerpy/pt-tools/compare/v0.49.0-rc.4...v0.49.0-rc.5) (2026-10-05)


### Bug Fixes

* **config:** 拒绝修改内置站点的地址 ([#579](https://github.com/sunerpy/pt-tools/issues/579)) ([a4479c6](https://github.com/sunerpy/pt-tools/commit/a4479c64e634218d315d8eb01c293ff6b193e525))
* **config:** 站点 Cookie 只以密文落库，并迁移清除存量明文 ([#578](https://github.com/sunerpy/pt-tools/issues/578)) ([c625d87](https://github.com/sunerpy/pt-tools/commit/c625d87a8332328a7281c8cb7a26c4d0cd49ef6d))

## [0.49.0-rc.4](https://github.com/sunerpy/pt-tools/compare/v0.49.0-rc.3...v0.49.0-rc.4) (2026-10-05)


### Bug Fixes

* **site-login:** 探测认证方式说明补上 Passkey ([#575](https://github.com/sunerpy/pt-tools/issues/575)) ([91dfd8d](https://github.com/sunerpy/pt-tools/commit/91dfd8dc2e0c5f40ae6903ed138698110047ce31))

## [0.49.0-rc.3](https://github.com/sunerpy/pt-tools/compare/v0.49.0-rc.2...v0.49.0-rc.3) (2026-10-05)


### Bug Fixes

* **site-login:** 修正投递静默判断、访问未生效清除与签到请求方法 ([#573](https://github.com/sunerpy/pt-tools/issues/573)) ([64f04db](https://github.com/sunerpy/pt-tools/commit/64f04db6a12d304c728f15b11c8fa9ceeea7a5ba))

## [0.49.0-rc.2](https://github.com/sunerpy/pt-tools/compare/v0.49.0-rc.1...v0.49.0-rc.2) (2026-10-05)


### Features

* **site-login:** 登录探测接通 CloakBrowser 后备 ([#571](https://github.com/sunerpy/pt-tools/issues/571)) ([74d2e9f](https://github.com/sunerpy/pt-tools/commit/74d2e9f4e3ea05cc865685607a8228edee22bf78))

## [0.49.0-rc.1](https://github.com/sunerpy/pt-tools/compare/v0.48.0...v0.49.0-rc.1) (2026-10-05)


### Features

* **site-login:** 新增每日签到与 /signin 命令 ([#569](https://github.com/sunerpy/pt-tools/issues/569)) ([ad17f58](https://github.com/sunerpy/pt-tools/commit/ad17f582cebe0a90fb53a114f6246e3df948d07c))


### Bug Fixes

* **site-login:** 登录探测复用用户信息服务并在凭证更新后即时探测 ([#568](https://github.com/sunerpy/pt-tools/issues/568)) ([bc86dd7](https://github.com/sunerpy/pt-tools/commit/bc86dd7039a54cd2b1259d249d1b9c2a2dea97ab))
* **site-login:** 登录探测改为到期调度并修复提醒投递与判定活跃 ([#566](https://github.com/sunerpy/pt-tools/issues/566)) ([b2a6f8d](https://github.com/sunerpy/pt-tools/commit/b2a6f8da2d36389f901dd3e9f7aec100af4b07f4))

## [0.48.0](https://github.com/sunerpy/pt-tools/compare/v0.47.3...v0.48.0) (2026-10-01)


### Features

* **brand:** 新增 pt-tools 标志与应用图标 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **webui:** 按 Penpot G 设计稿重构 Web UI，提供四种配色方案与明暗主题 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **webui:** 用户统计、任务列表与下载器控制台补齐筛选、排序、列设置与导出 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **webui:** 用户统计站点表可拖拽调整高度，默认收起低频列 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **webui:** 移动端列表改为行卡布局，宽屏下放大正文字号与表格行高 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **webui:** 运行日志支持正文搜索与按级别筛选 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))


### Bug Fixes

* **chatops:** 审计日志的时间窗按本地时区比较 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **chatops:** 通道热重载不再与读取方并发改写同一张通道表 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **downloader:** 下载器暂时连不上时删除暂停任务会报错并保留记录，不再只删数据库记录 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))
* **web:** 下载器控制台的任务详情不再恒定返回 400 ([b23ef31](https://github.com/sunerpy/pt-tools/commit/b23ef315c96e1910e1e12260ba8da902e404c8ff))

## [0.47.3](https://github.com/sunerpy/pt-tools/compare/v0.47.2...v0.47.3) (2026-09-14)


### Bug Fixes

* **ci:** 排除 release-please 托管的脚手架元数据 ([bc29e99](https://github.com/sunerpy/pt-tools/commit/bc29e9977454d290c501f7171d6e2e7989bbb3f6))
* **ci:** 排除 release-please 托管的脚手架元数据 ([695a895](https://github.com/sunerpy/pt-tools/commit/695a895cd83cdbdb006063a4f42a24a18abb3cbe))
* **release:** 修复发布恢复并整理项目基础设施 ([1a0eec5](https://github.com/sunerpy/pt-tools/commit/1a0eec5b6405d875140b983de79c5ddf66a458a0))
* **release:** 修复草稿发布恢复与容器构建 ([c188419](https://github.com/sunerpy/pt-tools/commit/c18841903e6ae3cf1350b0435cd4c66c2f2b7049))
* **release:** 兼容旧版本文档门禁 ([69a8cc6](https://github.com/sunerpy/pt-tools/commit/69a8cc64d86ee5daee9c8ba5b4ef475b8b8bc40d))
* **release:** 兼容旧版本文档门禁 ([0eedd49](https://github.com/sunerpy/pt-tools/commit/0eedd49e8386df2885aa6d751e18b6b92fadd661))
* **secret:** 修复密钥导入后的加载格式 ([ac7206f](https://github.com/sunerpy/pt-tools/commit/ac7206fdd5a56613a9f3ac3fbf18fe0f0000e5dd))

## [0.47.2](https://github.com/sunerpy/pt-tools/compare/v0.47.1...v0.47.2) (2026-09-13)


### Bug Fixes

* **ci:** 公告渲染器按 marker 契约丢弃安装说明并识别代码块 ([ba359a6](https://github.com/sunerpy/pt-tools/commit/ba359a661986dd3c0292c5c5ca494b182813d466))
* **ci:** 公告渲染器按 marker 契约丢弃安装说明并识别代码块 ([b9ee3d9](https://github.com/sunerpy/pt-tools/commit/b9ee3d9b3f7298ba05355e8bf9254e86d7618adb))
* **scripts:** 修复下载脚本中未加引号的变量展开 ([d2e724a](https://github.com/sunerpy/pt-tools/commit/d2e724a22b09b16bc946dd8e16a98041a5c46285))

## [0.47.1] - 2026-09-11

### Bug Fixes

- **docker**: Go builder 镜像版本与 go.mod 对齐
- go.mod 要求 go >= 1.26.7，builder 镜像固定在 golang:1.26.5 - 容器内 GOTOOLCHAIN=local 禁止自动拉取工具链，go mod tidy 直接失败 - v0.47.0 发布时 Build and Release 因此中断，资产上传与镜像推送被跳过 - Makefile 的 BUILD_IMAGE 经 --build-arg 传入，是发布路径实际生效值，与 Dockerfile 默认值一并对齐

## [0.47.0] - 2026-09-11

### Dependencies (Go)

- **go**: Bump github.com/stretchr/testify from 1.11.1 to 1.12.0 ([#523](https://github.com/sunerpy/pt-tools/issues/523)) ([#523](https://github.com/sunerpy/pt-tools/pull/523))
  Bumps [github.com/stretchr/testify](https://github.com/stretchr/testify) from 1.11.1 to 1.12.0. - [Release notes](https://github.com/stretchr/testify/releases) - [Commits](https://github.com/stretchr/testify/compare/v1.11.1...v1.12.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/stretchr/testify
       dependency-version: 1.12.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/mmcdole/gofeed from 1.4.0 to 1.4.1 ([#525](https://github.com/sunerpy/pt-tools/issues/525)) ([#525](https://github.com/sunerpy/pt-tools/pull/525))
  Bumps [github.com/mmcdole/gofeed](https://github.com/mmcdole/gofeed) from 1.4.0 to 1.4.1. - [Release notes](https://github.com/mmcdole/gofeed/releases) - [Commits](https://github.com/mmcdole/gofeed/compare/v1.4.0...v1.4.1)

      ---
      updated-dependencies:
      - dependency-name: github.com/mmcdole/gofeed
       dependency-version: 1.4.1
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **go**: Bump github.com/stretchr/testify from 1.12.0 to 1.12.1 ([#527](https://github.com/sunerpy/pt-tools/issues/527)) ([#527](https://github.com/sunerpy/pt-tools/pull/527))
  Bumps [github.com/stretchr/testify](https://github.com/stretchr/testify) from 1.12.0 to 1.12.1. - [Release notes](https://github.com/stretchr/testify/releases) - [Commits](https://github.com/stretchr/testify/compare/v1.12.0...v1.12.1)

      ---
      updated-dependencies:
      - dependency-name: github.com/stretchr/testify
       dependency-version: 1.12.1
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **go**: Bump github.com/mmcdole/gofeed from 1.4.1 to 1.4.2 ([#529](https://github.com/sunerpy/pt-tools/issues/529)) ([#529](https://github.com/sunerpy/pt-tools/pull/529))
  Bumps [github.com/mmcdole/gofeed](https://github.com/mmcdole/gofeed) from 1.4.1 to 1.4.2. - [Release notes](https://github.com/mmcdole/gofeed/releases) - [Commits](https://github.com/mmcdole/gofeed/compare/v1.4.1...v1.4.2)

      ---
      updated-dependencies:
      - dependency-name: github.com/mmcdole/gofeed
       dependency-version: 1.4.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **go**: Bump github.com/mymmrac/telego from 1.11.1 to 1.11.2 ([#528](https://github.com/sunerpy/pt-tools/issues/528)) ([#528](https://github.com/sunerpy/pt-tools/pull/528))
  Bumps [github.com/mymmrac/telego](https://github.com/mymmrac/telego) from 1.11.1 to 1.11.2. - [Release notes](https://github.com/mymmrac/telego/releases) - [Commits](https://github.com/mymmrac/telego/compare/v1.11.1...v1.11.2)

      ---
      updated-dependencies:
      - dependency-name: github.com/mymmrac/telego
       dependency-version: 1.11.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **go**: Bump github.com/PuerkitoBio/goquery from 1.12.0 to 1.13.0 ([#531](https://github.com/sunerpy/pt-tools/issues/531)) ([#531](https://github.com/sunerpy/pt-tools/pull/531))
  Bumps [github.com/PuerkitoBio/goquery](https://github.com/PuerkitoBio/goquery) from 1.12.0 to 1.13.0. - [Release notes](https://github.com/PuerkitoBio/goquery/releases) - [Commits](https://github.com/PuerkitoBio/goquery/compare/v1.12.0...v1.13.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/PuerkitoBio/goquery
       dependency-version: 1.13.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/mymmrac/telego from 1.11.2 to 1.12.1 ([#533](https://github.com/sunerpy/pt-tools/issues/533)) ([#533](https://github.com/sunerpy/pt-tools/pull/533))
  Bumps [github.com/mymmrac/telego](https://github.com/mymmrac/telego) from 1.11.2 to 1.12.1. - [Release notes](https://github.com/mymmrac/telego/releases) - [Commits](https://github.com/mymmrac/telego/compare/v1.11.2...v1.12.1)

      ---
      updated-dependencies:
      - dependency-name: github.com/mymmrac/telego
       dependency-version: 1.12.1
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Documentation

- **sites**: 补充 PigGo 站点适配说明
- 站点总数更新为 66，NexusPHP 分节更新为 62

### Features

- **site**: 新增 PigGo 站点适配
- 基于 issue #532 采集件实现 NexusPHP 定义，列表页九列与默认列序一致 - 副标题走 SubtitleSelector 提取徽章 span 之后的裸文本节点 - 优惠结束时间用 :not([style]) 排除审核状态 span，避免无优惠时误解析 - 补 search / detail 双态 / userinfo fixture 及真实 HTML 回归清单
- **extension**: 浏览器扩展支持 PigGo 站点
- KNOWN_SITES 增加 piggo 条目以启用 Cookie 同步
- **extension**: 一键采集扩充为七类样本并从首页解析用户 ID
- 用户 ID 改从 /index.php 的 info_block 解析，正则同时匹配 div 与 table 版 - 删除全页出现频次回退，未识别时返回空并提示手动采集，不再误采发布者资料页 - 新增首页、免费筛选列表页、无优惠详情页与 H&R 页样本，进度总数动态计算 - 每次请求间隔 1.5 秒，贴合站点 RateLimit 0.5 的限速习惯 - 免费种与无优惠样本缺失时显式上报，不再静默回退
- **extension**: 导出 ZIP 记录样本能力与新页面文件名
- 新增 search-free/detail-nopromo/hr 文件名，原三类文件名保持不变 - site-info.json 增加 capabilities 字段，标明本次采到哪些语义样本
- **extension**: 采集面板展示缺失样本与采集提示
- 一键采集结束后以警告形式展示站点无法提供的样本 - 手动采集清单区分必需样本与可选样本，并给出各自打开方式
- **filter**: 下载决策支持全局最小种子大小
- SettingsGlobal 新增 TorrentMinSizeGB，0 表示无下限 - DecisionContext 新增 GlobalMinSize，与上限同为硬限，规则只能收窄 - Decide 与 DecideWithoutRules 在上限检查后增加下限检查 - 大小未知（SizeGB 为 0）时不触发下限拦截，避免详情解析失败导致全量漏下 - 新旧两条 RSS worker 路径同步传入，避免行为分叉
- **config**: 全局设置持久化最小种子大小并校验上下界
- SaveGlobal 与 SaveGlobalSettingsWithPatch 显式复制新字段，避免静默丢值 - 新增 validateTorrentSizeBounds：负数拒绝，下限须严格小于上限 - POST /api/global 在入参层返回 400，错误信息面向用户 - 补用例覆盖 min==max、min>max、负数、0 与保存往返
- **ui**: 全局设置新增最小种子大小输入项
- 与最大种子大小并列展示，自动启动移至下一行 - 提示说明 0 = 不限制且必须小于最大种子大小

### Styling

- **site**: 修正 PigGo 注释拼写以通过 misspell

### Testing

- **extension**: 补充用户 ID 解析与优惠筛选用例
- 锁定列表页不再回退到发布者 ID 的行为 - 覆盖 table 版 info_block、无免费种与无优惠种筛选场景
- **filter**: 覆盖带规则路径的全局最小大小下限
- 与上限回归守卫对称：匹配规则不得绕过全局下限 - 覆盖边界放行、0 表示不限制、大小未知放行

## [0.46.0] - 2026-08-10

### Bug Fixes

- **site**: 计数解析收紧为仅去除千分位分隔符 ([#522](https://github.com/sunerpy/pt-tools/issues/522)) ([#522](https://github.com/sunerpy/pt-tools/pull/522))
- 改用 strings.ReplaceAll 去逗号，不再复用 extractNumber 的宽松提取 - 保留负号解析，避免 -3 被解析为 3 - 日期、相对时间、空格分组等误配内容继续返回 0 以显性失败 - 补充 7 条用例覆盖收紧后的边界行为

### Dependencies (Frontend)

- **pnpm**: Bump vue-tsc from 3.3.7 to 3.3.9 in /web/frontend ([#514](https://github.com/sunerpy/pt-tools/issues/514)) ([#514](https://github.com/sunerpy/pt-tools/pull/514))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.3.7 to 3.3.9. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.9/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.9
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vite from 8.1.5 to 8.2.0 in /web/frontend ([#515](https://github.com/sunerpy/pt-tools/issues/515)) ([#515](https://github.com/sunerpy/pt-tools/pull/515))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.1.5 to 8.2.0. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/create-vite@8.2.0/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.2.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @vueuse/core from 14.3.0 to 14.4.0 in /web/frontend ([#516](https://github.com/sunerpy/pt-tools/issues/516)) ([#516](https://github.com/sunerpy/pt-tools/pull/516))
  Bumps [@vueuse/core](https://github.com/vueuse/vueuse/tree/HEAD/packages/core) from 14.3.0 to 14.4.0. - [Release notes](https://github.com/vueuse/vueuse/releases) - [Commits](https://github.com/vueuse/vueuse/commits/v14.4.0/packages/core)

      ---
      updated-dependencies:
      - dependency-name: "@vueuse/core"
       dependency-version: 14.4.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **site**: 新增 PTzone 站点适配并修复计数千分位解析 ([#520](https://github.com/sunerpy/pt-tools/issues/520)) ([#520](https://github.com/sunerpy/pt-tools/pull/520))

* fix(site): 修复种子计数千分位分隔符被解析为零

      - 做种数、下载数、完成数改为先经 extractNumber 去除分隔符
      - 与用户详情页做种积分的既有处理方式保持一致
      - 新增 7 条用例覆盖千分位、普通整数、空值与无数字文本

      * feat(site): 新增 PTzone 站点适配

      - 繁体界面，传输行标签为「傳送」，体积行标签为「基本資訊」
      - 详情页含隐藏标题域，优惠类名为 twoupfree
      - 含 search/detail/userinfo fixture 测试
      - 同步扩展 KNOWN_SITES 与 docs/sites.md 计数

## [0.45.0] - 2026-08-01

### Dependencies (Frontend)

- **pnpm**: Bump vue from 3.5.39 to 3.5.40 in /web/frontend ([#503](https://github.com/sunerpy/pt-tools/issues/503)) ([#503](https://github.com/sunerpy/pt-tools/pull/503))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.39 to 3.5.40. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.39...v3.5.40)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.40
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.59.0 to 0.61.0 in /web/frontend ([#504](https://github.com/sunerpy/pt-tools/issues/504)) ([#504](https://github.com/sunerpy/pt-tools/pull/504))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.59.0 to 0.61.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.61.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.61.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-router from 5.1.0 to 5.2.0 in /web/frontend ([#506](https://github.com/sunerpy/pt-tools/issues/506)) ([#506](https://github.com/sunerpy/pt-tools/pull/506))
  Bumps [vue-router](https://github.com/vuejs/router) from 5.1.0 to 5.2.0. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v5.1.0...v5.2.0)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.2.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **site**: 新增 DiscFan、TCCF、TLFBits 三个站点适配 ([#509](https://github.com/sunerpy/pt-tools/issues/509)) ([#509](https://github.com/sunerpy/pt-tools/pull/509))
- discfan.net 繁体界面，传输行标签为繁体「傳送」- et8.org 种子列表含额外进度列，详情页优惠为 2X 免费 - pt.eastgame.org 标准表格布局 - 三站各含 search/detail/userinfo fixture 测试 - 同步扩展 KNOWN_SITES 与 docs/sites.md 计数
- **site**: 新增四个站点适配并修复采集脱敏缺陷 ([#511](https://github.com/sunerpy/pt-tools/issues/511)) ([#511](https://github.com/sunerpy/pt-tools/pull/511))

* feat(site): 新增 LuckPT、青蛙、RailgunPT、HDArea 四个站点适配

      - pt.luckpt.de 与 bilibili.download 详情页混用 GiB 单位
      - www.qingwapt.com 使用自定义 span 优惠标签而非标准图标
      - bilibili.download 站点自称 RailgunPT，ID 按站名而非域名
      - hdarea.club 搜索页含两个 torrents 表，行选择器仅绑定真实列表
      - 四站各含 search/detail/userinfo fixture 测试
      - 同步扩展 KNOWN_SITES 与 docs/sites.md 计数

      * fix(extension): 修复脱敏正则吞掉属性闭合导致采集数据损坏

      - passkey 值匹配按等号与 JSON 两种形式分支处理
      - 等号形式排除引号与右尖括号，保留标签闭合
      - JSON 形式强制匹配闭合引号，撇号与 & 也一并脱敏
      - 新增 12 条用例覆盖三种引号形态与隐私回归

- **site**: 新增财神、HHCLUB、U2 三个站点适配 ([#512](https://github.com/sunerpy/pt-tools/issues/512)) ([#512](https://github.com/sunerpy/pt-tools/pull/512))
- cspt.top 种子列表为 div 布局，详情页为标准表格 - hhanclub.net 列表与详情页均为 div 布局，优惠标签为自定义 span - u2.dmhy.org 详情页无隐藏标题域，标题走文本回退解析 - 三站各含 search/detail/userinfo fixture 测试 - 同步扩展 KNOWN_SITES 与 docs/sites.md 计数

## [0.44.0] - 2026-07-27

### Features

- **site**: 扩展 NexusPHP 解析器以适配非标准页面 ([#488](https://github.com/sunerpy/pt-tools/issues/488)) ([#488](https://github.com/sunerpy/pt-tools/pull/488))
- ParseSizeMB 支持 KiB/MiB/GiB/TiB 二进制单位 - ParseTitleAndID 在无 value 属性时回退读取元素文本 - 标题回退按已知优惠词表剥离尾部促销标记 - SiteSelectors 新增 SubtitleSelector 支持属性与过滤器提取 - 补齐单位换算、标题回退与副标题提取回归测试
- **site**: 新增 PT@KEEPFRDS 站点适配 ([#490](https://github.com/sunerpy/pt-tools/issues/490)) ([#490](https://github.com/sunerpy/pt-tools/pull/490))
- 标题取 h1#top 并按优惠词表剥离尾部促销标记 - 自定义 SizeRegex 兼容 GiB 二进制单位 - 副标题走 SubtitleSelector 提取 br 之后的裸文本 - 补充 search/detail/userinfo 三项 fixture 测试

## [0.43.0] - 2026-07-26

### Features

- **extension**: 修复 div 布局采集并新增 bilibili.download 支持 ([#486](https://github.com/sunerpy/pt-tools/issues/486)) ([#486](https://github.com/sunerpy/pt-tools/pull/486))

* chore(build): 为浏览器扩展补齐测试与类型环境

      - 引入 vitest 并新增 test 脚本
      - 增加 @types/node 并将 node 加入 tsconfig types
      - 修复 vite.config.ts 缺少 node 类型导致的 typecheck 失败

      * fix(extension): 修复 div 布局站点无法识别种子 ID

      - 表格行扫描无命中时回退到按种子链接切分窗口
      - 排除 userdetails.php 链接被误判为种子 ID
      - 免费标记匹配兼容单引号 class 写法
      - 新增 7 条回归用例覆盖表格与 div 两种布局

      * feat(extension): 新增 bilibili.download 站点采集支持

      - pt-sites.ts 增加 bilibili.download 到 NexusPHP 域名列表
      - CI 的扩展构建任务增加测试执行步骤

## [0.42.2] - 2026-07-26

### Bug Fixes

- **site**: 修复 M-Team 商城免费活动已结束仍判定为免费
- MallSingleFree 增加 status 字段解析 - 仅当 status 为 ONGOING 时才覆盖基础优惠为免费 - 避免已结束活动导致 50% 计费种子被误判为免费

### Dependencies (Frontend)

- **pnpm**: Bump oxlint from 1.72.0 to 1.73.0 in /web/frontend ([#471](https://github.com/sunerpy/pt-tools/issues/471)) ([#471](https://github.com/sunerpy/pt-tools/pull/471))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.72.0 to 1.73.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.73.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.73.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump element-plus from 2.14.2 to 2.14.3 in /web/frontend ([#472](https://github.com/sunerpy/pt-tools/issues/472)) ([#472](https://github.com/sunerpy/pt-tools/pull/472))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.14.2 to 2.14.3. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.14.2...2.14.3)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.14.3
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-tsc from 3.3.6 to 3.3.7 in /web/frontend ([#474](https://github.com/sunerpy/pt-tools/issues/474)) ([#474](https://github.com/sunerpy/pt-tools/pull/474))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.3.6 to 3.3.7. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.7/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.7
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump dompurify from 3.4.11 to 3.4.12 in /web/frontend ([#469](https://github.com/sunerpy/pt-tools/issues/469)) ([#469](https://github.com/sunerpy/pt-tools/pull/469))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.11 to 3.4.12. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.11...3.4.12)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.12
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @vitejs/plugin-vue from 6.0.7 to 6.0.8 in /web/frontend ([#479](https://github.com/sunerpy/pt-tools/issues/479)) ([#479](https://github.com/sunerpy/pt-tools/pull/479))
  Bumps [@vitejs/plugin-vue](https://github.com/vitejs/vite-plugin-vue/tree/HEAD/packages/plugin-vue) from 6.0.7 to 6.0.8. - [Release notes](https://github.com/vitejs/vite-plugin-vue/releases) - [Changelog](https://github.com/vitejs/vite-plugin-vue/blob/main/packages/plugin-vue/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite-plugin-vue/commits/plugin-vue@6.0.8/packages/plugin-vue)

      ---
      updated-dependencies:
      - dependency-name: "@vitejs/plugin-vue"
       dependency-version: 6.0.8
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.57.0 to 0.59.0 in /web/frontend ([#478](https://github.com/sunerpy/pt-tools/issues/478)) ([#478](https://github.com/sunerpy/pt-tools/pull/478))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.57.0 to 0.59.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.59.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.59.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vite from 8.1.3 to 8.1.5 in /web/frontend ([#481](https://github.com/sunerpy/pt-tools/issues/481)) ([#481](https://github.com/sunerpy/pt-tools/pull/481))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.1.3 to 8.1.5. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.1.5/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.1.5
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/sys from 0.46.0 to 0.47.0 ([#464](https://github.com/sunerpy/pt-tools/issues/464)) ([#464](https://github.com/sunerpy/pt-tools/pull/464))
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.46.0 to 0.47.0. - [Commits](https://github.com/golang/sys/compare/v0.46.0...v0.47.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.47.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/mmcdole/gofeed from 1.3.0 to 1.4.0 ([#467](https://github.com/sunerpy/pt-tools/issues/467)) ([#467](https://github.com/sunerpy/pt-tools/pull/467))
  Bumps [github.com/mmcdole/gofeed](https://github.com/mmcdole/gofeed) from 1.3.0 to 1.4.0. - [Release notes](https://github.com/mmcdole/gofeed/releases) - [Commits](https://github.com/mmcdole/gofeed/compare/v1.3.0...v1.4.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/mmcdole/gofeed
       dependency-version: 1.4.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/crypto from 0.53.0 to 0.54.0 ([#465](https://github.com/sunerpy/pt-tools/issues/465)) ([#465](https://github.com/sunerpy/pt-tools/pull/465))
  Bumps [golang.org/x/crypto](https://github.com/golang/crypto) from 0.53.0 to 0.54.0. - [Commits](https://github.com/golang/crypto/compare/v0.53.0...v0.54.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/crypto
       dependency-version: 0.54.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/mymmrac/telego from 1.10.0 to 1.11.1 ([#477](https://github.com/sunerpy/pt-tools/issues/477)) ([#477](https://github.com/sunerpy/pt-tools/pull/477))
  Bumps [github.com/mymmrac/telego](https://github.com/mymmrac/telego) from 1.10.0 to 1.11.1. - [Release notes](https://github.com/mymmrac/telego/releases) - [Commits](https://github.com/mymmrac/telego/compare/v1.10.0...v1.11.1)

      ---
      updated-dependencies:
      - dependency-name: github.com/mymmrac/telego
       dependency-version: 1.11.1
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/chromedp/chromedp from 0.15.1 to 0.16.0 ([#480](https://github.com/sunerpy/pt-tools/issues/480)) ([#480](https://github.com/sunerpy/pt-tools/pull/480))
  Bumps [github.com/chromedp/chromedp](https://github.com/chromedp/chromedp) from 0.15.1 to 0.16.0. - [Release notes](https://github.com/chromedp/chromedp/releases) - [Commits](https://github.com/chromedp/chromedp/compare/v0.15.1...v0.16.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/chromedp/chromedp
       dependency-version: 0.16.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

## [0.42.1] - 2026-07-13

### Bug Fixes

- 修复清理工作目录 RetainHours 误清零并增强已用空间展示与 Windows 兼容 ([#462](https://github.com/sunerpy/pt-tools/issues/462)) ([#462](https://github.com/sunerpy/pt-tools/pull/462))

* fix: 修复保存全局设置误清零 RetainHours 等字段导致清理工作目录失效

      - apiGlobal POST 请求缺失 default_enabled/retain_hours/max_retry/default_concurrency
       四个字段，每次保存全局设置都会被 Go 零值静默清零，导致「清理工作目录」暂存种子
       恒显示已禁用、删除 0 项，并连带关闭 #450 的 RSS 自动 sweep
      - A：新增 GlobalSettingsPatch 指针 patch 与 SaveGlobalSettingsWithPatch，
       用指针区分 omitted(nil→保留 DB 现值) 与 explicit-0(写入)，INSERT 分支兜底默认值；
       apiGlobal 改用 patch 通道，SaveGlobalSettings 保持全量赋值语义不变
      - B：cleanStaging 手动清理在 RetainHours<=0 时改用兜底 24h 继续清理而非整类禁用；
       #450 的 sweepStagingDir 自动 sweep 保持 retain<=0 禁用语义不变
      - C：api/index.ts GlobalSettings 接口新增 4 字段，GlobalSettings.vue 新增
       「种子文件保留 / 暂存种子清理」小节暴露 retain_hours/max_retry(min=0)

      * feat: 清理工作目录增加当前已用空间列并在清理后刷新预览，兼容 Windows

      - D：AutoCleanup.vue 执行清理成功后重新拉取预览（previewClean），使"可清理项"
       统计反映清理后最新状态，同时保留清理完成结果提示
      - E：新增各清理类别目录当前总占用（口径 b，非整盘）。CategoryResult 增
       DirUsedBytes 字段与 dirTotalSize 递归求和辅助（filepath.WalkDir，跨平台无
       整盘 syscall）；DTO 增 dirUsedBytes/dirUsedHuman；前端 CleanCategoryResult
       增 2 字段并在预览表/结果表新增「当前已用空间」列
      - F：isRedLine 改用 strings.EqualFold 大小写不敏感，防 Windows 上 Torrents.DB/
       SECRET.KEY/All.Log 等变体漏判；withinRoot 补 Windows 平台语义注释；应用
       删除失败优雅跳过已具备并补测试（TF2）

## [0.42.0] - 2026-07-13

### Features

- 适配 TangPT 与 T-Baozi 两个 NexusPHP 站点 (#456, #457) ([#460](https://github.com/sunerpy/pt-tools/issues/460)) ([#460](https://github.com/sunerpy/pt-tools/pull/460))
- 新增 TangPT（www.tangpt.top，糖果，CHD 模板）站点定义与 fixture 测试 - 新增 T-Baozi（p.t-baozi.cc，包子）站点定义与 fixture 测试 - 两站点均为 NexusPHP + Cookie 认证，覆盖搜索/详情/用户信息解析 - UserInfo 补充 lastAccessAt 选择器，支持登录态保号探测 - 浏览器扩展 KNOWN_SITES 同步 baozi 与 tangpt 条目 - docs/sites.md 更新站点列表与计数（51→53，NexusPHP 47→49）

## [0.41.0] - 2026-07-13

### Features

- 新增 .pt-tools 工作目录统一清理入口(CLI 命令 + Web 按钮) ([#458](https://github.com/sunerpy/pt-tools/issues/458)) ([#458](https://github.com/sunerpy/pt-tools/pull/458))
- 抽取共享 internal/maintenance.Cleaner，采用白名单(logs/staging/backups)+红线黑名单(DB/secret.key/日志基座)+软链逃逸防护+dry-run - 新增 pt-tools clean CLI 命令(默认 --dry-run，--confirm 才删除，--category 分类，--keep-backups 保留备份) - 新增鉴权 /api/maintenance/clean 接口(GET 预览 / POST 执行)及 AutoCleanup.vue 清理按钮 - 复用 #450 staging sweep 规则(提取为 maintenance.ShouldSweepStaging，不破坏 #450 回归)

## [0.40.5] - 2026-07-13

### Bug Fixes

- 修复超大种子触发磁盘保护后阻塞推送并清理暂存种子文件 ([#450](https://github.com/sunerpy/pt-tools/issues/450)) ([#451](https://github.com/sunerpy/pt-tools/issues/451)) ([#451](https://github.com/sunerpy/pt-tools/pull/451))

* fix: 修复超大种子触发磁盘保护后阻塞推送并清理暂存种子文件 ([#450](https://github.com/sunerpy/pt-tools/issues/450))

      - 超大种子命中磁盘保护时跳过单个种子而非停止整批推送
      - 新增 ErrTorrentTooLarge 哨兵错误区分磁盘保护语义
      - 提取 runPushLoop 统一分类推送错误并记录 last_error
      - 按 mtime 清理暂存目录残留的 .torrent 文件

      * ci: 增加覆盖率门禁与 Codecov 上传

      - 新增 coverage-gate/coverage-gate-check/coverage-parity 目标
      - 设置覆盖率下限 COVERAGE_MIN=55 后续逐步提升
      - 新增 codecov.yml 配置 project 55% patch 80% 并忽略 mocks 与测试文件
      - CI 增加覆盖率门禁与 codecov-action@v5 上传步骤并补充徽章

      * fix: 升级 go 版本至 1.26.5 修复 crypto/tls 漏洞

      - 修复 govulncheck 报告的 GO-2026-5856 stdlib 漏洞
      - 仅调整 go 指令版本 CI 通过 GOTOOLCHAIN=local 拉取修复后标准库

- 对齐 Dockerfile 构建镜像 Go 版本至 1.26.5 修复发布镜像构建失败 ([#454](https://github.com/sunerpy/pt-tools/issues/454)) ([#454](https://github.com/sunerpy/pt-tools/pull/454))
- Dockerfile ARG BUILD_IMAGE 由 golang:1.26.4 升级至 1.26.5 - Makefile BUILD_IMAGE 默认值同步升级保持与 go.mod 一致

### CI/CD

- TG 发版公告折叠依赖与杂项分区为计数摘要 ([#448](https://github.com/sunerpy/pt-tools/issues/448)) ([#448](https://github.com/sunerpy/pt-tools/pull/448))
- 回退到 release body 的自动公告会逐条渲染 dependabot 升级，噪声淹没重要修复 - 新增 _fold_noise_sections 按标题层级识别依赖/杂项分区，折叠为一行"本次含 N 项，详见 Release 页面"摘要 - 仅统计顶层 bullet，忽略嵌套明细与 updated-dependencies 子块；0 项分区整体丢弃 - 修复 Installation 块内 H3 子标题误重置 H2 跳过导致 Browser Extension 泄漏 - 手动 announcement 与 release-notes 覆盖路径不受影响 - 补充 --selftest 断言与贴近真实 v0.40.3 结构的 smoke 样本

### Testing

- 补齐单元测试将过滤覆盖率提升至 92% 并将门禁下限抬至 90% ([#453](https://github.com/sunerpy/pt-tools/issues/453)) ([#453](https://github.com/sunerpy/pt-tools/pull/453))

* fix(downloader): 修复 requests 会话复用陈旧代理导致环回请求被误路由

      - api_favicon.go 与 http_doer.go 始终显式设置代理，空字符串表示清除
      - 避免 requests 库池化 transport 残留代理污染命中 NO_PROXY 的直连请求

      * test: 补齐单元测试提升整体过滤覆盖率至 92%

      - 覆盖 cmd/web/site/v2/internal/scheduler/models/core 等包的 happy 与 error 路径
      - 修复若干 -race 竞态：异步 goroutine 读取包级全局与测试清理写入建立同步边
      - favicon 测试限制 :memory: SQLite 连接数为 1，避免后台刷新访问未迁移空库

      * ci(coverage): 覆盖率门禁下限提升至 90%

      - Makefile COVERAGE_MIN 55 → 90
      - codecov.yml project target 55% → 90%（patch 与 ignore 排除集不变）

      * test: 修复新增测试的 lint 告警

      - web_run_test.go 重命名内层 err 避免 govet shadow
      - free_end_extra4_test.go 传 context.Background 替代 nil（SA1012）
      - coverage2_test.go 合并变量声明与赋值（S1021）

      * test(cmd): 修复关闭处理器测试 SIGTERM 注册竞态导致的偶发超时

      - 先等待 goroutine 注册 signal.Notify 再发信号，避免注册前 SIGTERM 直接终止进程
      - 注册后周期性重发 SIGTERM，覆盖首个信号偶发早到丢失的情况

      * test: 整合冗余覆盖率测试文件为按源文件命名的结构(web/models/core/internal/scheduler/notify/downloaders/version)

      - 纯测试文件合并/重命名，无任何生产代码改动
      - 无断言/逻辑改动，测试函数逐字迁移
      - 覆盖率保持不变(statement 92.0%)

      * test: 整合 cmd/site-v2/cloakdriver 剩余冗余测试文件命名

      - 纯测试文件合并/重命名，无任何生产代码改动
      - 无断言/逻辑改动，测试函数逐字迁移
      - cmd: 6 个 cov2/extra 文件按源文件归并
      - site/v2: 17 个 coverage 文件按源文件归并
      - internal/cloakdriver: 5 个 extra 文件并入同目录 driver/manager_client 测试
      - 覆盖率保持不变(statement 92.0%)

      * ci(coverage): codecov project 改为 auto 并排除 cloakdriver/version 等 live-env 胶水

      - codecov project 目标由固定 90 改为 auto，防回退且不受行覆盖率无法达标制约
      - codecov ignore 与 Makefile COVERAGE_EXCLUDE 新增 internal/cloakdriver 与 version
      - coverage-parity 断言项数由 3 调整为 5，保持双侧一致

      * fix(version): 消除 TestUpgraderDownloadFile 的数据竞争

      - downloadFile 始终显式调用 WithProxy，proxyURL 为空时清空代理
      - 底层 requests 会话复用池化 Transport，归还时不清除 tr.Proxy，会继承陈旧代理
      - 修复本应直连的环回请求被误路由，消除并发跑测试时的偶发失败

## [0.40.3] - 2026-07-08

### Bug Fixes

- 站点探测失败时展示状态与原因避免误报成功 ([#446](https://github.com/sunerpy/pt-tools/issues/446)) ([#446](https://github.com/sunerpy/pt-tools/pull/446))
- 探测结果 last_probe_status 为状态码而非成功标志，原前端无条件弹绿色成功提示导致 PARSE_ERROR 等失败被误报为成功；改为按状态严重级别分级提示，仅 OK 显示成功 - 新增 probeStatus.ts 统一 ProbeStatus→严重级别+中文标签映射 - probeNow 接口补充返回 last_probe_error，前端在探测未通过时展示具体失败原因（如 Cookie 未配置或已失效）- 批量探测按 last_probe_status===OK 计成功，修正 HTTP 200 即计成功的同类问题

### Dependencies (Frontend)

- **pnpm**: Bump vue-tsc from 3.3.5 to 3.3.6 in /web/frontend ([#441](https://github.com/sunerpy/pt-tools/issues/441)) ([#441](https://github.com/sunerpy/pt-tools/pull/441))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.3.5 to 3.3.6. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.6/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.6
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.56.0 to 0.57.0 in /web/frontend ([#442](https://github.com/sunerpy/pt-tools/issues/442)) ([#442](https://github.com/sunerpy/pt-tools/pull/442))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.56.0 to 0.57.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.57.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.57.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vite from 8.1.0 to 8.1.3 in /web/frontend ([#445](https://github.com/sunerpy/pt-tools/issues/445)) ([#445](https://github.com/sunerpy/pt-tools/pull/445))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.1.0 to 8.1.3. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.1.3/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.1.3
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vitest from 4.1.9 to 4.1.10 in /web/frontend ([#443](https://github.com/sunerpy/pt-tools/issues/443)) ([#443](https://github.com/sunerpy/pt-tools/pull/443))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.9 to 4.1.10. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Changelog](https://github.com/vitest-dev/vitest/blob/main/docs/releases.md) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.10/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.10
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.71.0 to 1.72.0 in /web/frontend ([#444](https://github.com/sunerpy/pt-tools/issues/444)) ([#444](https://github.com/sunerpy/pt-tools/pull/444))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.71.0 to 1.72.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.72.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.72.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/text from 0.38.0 to 0.39.0 ([#440](https://github.com/sunerpy/pt-tools/issues/440)) ([#440](https://github.com/sunerpy/pt-tools/pull/440))
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.38.0 to 0.39.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.38.0...v0.39.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.39.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump gorm.io/gorm from 1.31.1 to 1.31.2 ([#430](https://github.com/sunerpy/pt-tools/issues/430)) ([#430](https://github.com/sunerpy/pt-tools/pull/430))
  Bumps [gorm.io/gorm](https://github.com/go-gorm/gorm) from 1.31.1 to 1.31.2. - [Release notes](https://github.com/go-gorm/gorm/releases) - [Commits](https://github.com/go-gorm/gorm/compare/v1.31.1...v1.31.2)

      ---
      updated-dependencies:
      - dependency-name: gorm.io/gorm
       dependency-version: 1.31.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

## [0.40.2] - 2026-07-06

### Bug Fixes

- Web 启动时异步加载下载器配置避免下载器不可达阻塞端口 ([#437](https://github.com/sunerpy/pt-tools/issues/437)) ([#437](https://github.com/sunerpy/pt-tools/pull/437))
- 下载器不可达时 mgr.Reload 经 createWithRetry 阻塞约 3.5 分钟，原同步调用会拖住 srv.Serve 使 8080 端口在此期间不可用 - 抽出 maybeAutoStartReload 承载自动启动判定与 go mgr.Reload 异步派发，webCmd.Run 改为调用该函数，行为与原异步修复一致 - 重写 web_startup_test 驱动真实函数：注入阻塞 reloader 断言快速返回，已验证同步实现下失败、异步实现下通过 - 重写 web_startup_preservation_test 改用真实判定函数做表驱动，移除手动重载是同步的错误前提

## [0.40.1] - 2026-07-04

### Bug Fixes

- **docker**: Alpine 运行镜像补装 tzdata 修复容器时区不生效 ([#435](https://github.com/sunerpy/pt-tools/issues/435)) ([#435](https://github.com/sunerpy/pt-tools/pull/435))
- Alpine 默认不含 tzdata 仅设置 TZ 环境变量不生效补装 tzdata - 将 ca-certificates 移出 .gosu-deps 虚拟包避免随虚拟包删除 - 保证运行时 HTTPS 证书常驻及时区数据可用 - 用户反馈 Docker 设置 TZ=Asia/Shanghai 时区不生效

### Dependencies (Frontend)

- **pnpm**: Bump vite from 8.0.16 to 8.1.0 in /web/frontend ([#428](https://github.com/sunerpy/pt-tools/issues/428)) ([#428](https://github.com/sunerpy/pt-tools/pull/428))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.16 to 8.1.0. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/create-vite@8.1.0/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.1.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxfmt from 0.55.0 to 0.56.0 in /web/frontend ([#431](https://github.com/sunerpy/pt-tools/issues/431)) ([#431](https://github.com/sunerpy/pt-tools/pull/431))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.55.0 to 0.56.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.56.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.56.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump dompurify from 3.4.10 to 3.4.11 in /web/frontend ([#434](https://github.com/sunerpy/pt-tools/issues/434)) ([#434](https://github.com/sunerpy/pt-tools/pull/434))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.10 to 3.4.11. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.10...3.4.11)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.11
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue from 3.5.38 to 3.5.39 in /web/frontend ([#429](https://github.com/sunerpy/pt-tools/issues/429)) ([#429](https://github.com/sunerpy/pt-tools/pull/429))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.38 to 3.5.39. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.38...v3.5.39)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.39
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.69.0 to 1.71.0 in /web/frontend ([#433](https://github.com/sunerpy/pt-tools/issues/433)) ([#433](https://github.com/sunerpy/pt-tools/pull/433))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.69.0 to 1.71.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.71.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.71.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

## [0.40.0] - 2026-06-28

### Documentation

- **web**: 全局设置增加免费期提前处理项及说明
- 全局设置页面新增免费期提前处理分钟数配置项 - API 类型定义同步 FreeEndAdvanceMinutes 字段 - 配置文档补充免费结束管理与日志相关说明

### Features

- **scheduler**: 免费期结束前支持提前 N 分钟删除/暂停未完成种子
- models 增加 FreeEndAdvanceMinutes 配置字段 - 免费结束监控支持提前 N 分钟触发删除/暂停逻辑 - 修复调度过程中的锁使用问题并补充候选数量限制 - config_store 持久化 FreeEndAdvanceMinutes 并补充往返测试 - API 层对提前分钟数做 [0,60] 范围钳制

### Miscellaneous

- Ignore .codegraph index directory

## [0.39.0] - 2026-06-27

### Documentation

- **site**: 更新站点列表、扩展常量与真实 HTML 校验用例
  将 ptchdbits/pterclub/pthome 加入 real_html_validation_test 用例表(针对采集
  到的真实页面校验解析)；docs/sites.md 新增三行并更新站点总数(48->51)与 NexusPHP
  分类计数(44->47)；浏览器扩展 KNOWN_SITES 同步新增三站(Cookie 鉴权)。
- **log**: 补充飞牛/群晖等 NAS 用户的容器日志轮转指引
  README 与 configuration.md 增补「Docker 用户注意」小节，覆盖 Docker Compose、
  docker run、飞牛 NAS(fnOS)/群晖 DSM/Unraid/Portainer 图形界面，以及 daemon.json
  全局配置等多种部署方式的日志轮转(max-size/max-file)设置方法，避免容器日志膨胀。
- **log**: NAS 用户补充手动清理容器日志的即时补救方式
  针对飞牛/群晖等图形界面创建的容器(无法配置日志驱动)，除推荐改用 Compose 部署外，
  补充即时补救方式：SSH 截断容器日志文件(truncate -s 0 $(docker inspect
  --format='{{.LogPath}}' pt-tools))或重建容器。README 与 configuration.md 同步。

### Features

- **site**: 新增 ptchdbits/pterclub/pthome 三个 NexusPHP 站点适配
  新增 ptchdbits.co、pterclub.net、pthome.net 三个 NexusPHP 站点定义及 fixture
  测试。三站均从 #info_block 解析上传/下载/分享率/魔力值/做种积分等数据，并补充
  lastAccessAt 支持保号探测。

      站点差异化处理：
      - ptchdbits 详情页促销为 img.pro_free(无 font.free)，DiscountMapping 增加
       pro_* 类名键，详情解析正确识别免费
      - pterclub 魔力值标签为「猫粮」且位于 <span> 内，使用专用正则提取
      - pthome 采集页为隐私保护页(仅含本人 info_block)，等级/加入/动向选择器保留
       生产标准行并加多语言回退

- **log**: 启动清理历史日志备份并支持环境变量与 Docker 日志限制
  针对日志膨胀（如 8GB）问题做综合治理：- 启动时执行 PruneOldLogs，按 MaxAge/MaxBackups 清理滞留的滚动备份（补足
  lumberjack 仅在切割时清理、频繁重启容器旧备份滞留的缺口）- 新增环境变量 PT_TOOLS_LOG_LEVEL / PT_TOOLS_LOG_CONSOLE，在日志器构建前生效 - 控制台输出保持默认开启，便于 docker logs / NAS(飞牛/群晖) 控制台查看；
  容器日志膨胀根因是 Docker json-file 驱动默认无上限，应通过 --log-opt
  max-size 限制 - docker-compose 示例增加 logging.max-size 限制；configuration.md 增补
  日志管理章节说明应用日志滚动与容器 stdout 日志的区别与治理方式

### Styling

- **docs**: Oxfmt 格式化日志管理章节表格对齐

## [0.38.0] - 2026-06-19

### Documentation

- **site**: 更新站点列表与浏览器扩展站点常量
  docs/sites.md 新增 pandapt/ptfans/kamept 三行并更新站点总数(45->48)与
  NexusPHP 分类计数(41->44)；浏览器扩展 KNOWN_SITES 同步新增三站(Cookie 鉴权)。

### Features

- **site**: 新增 pandapt/ptfans/kamept 三个 NexusPHP 站点适配
  新增 pandapt.net([#416](https://github.com/sunerpy/pt-tools/issues/416))、ptfans.cc([#417](https://github.com/sunerpy/pt-tools/issues/417))、kamept.com([#418](https://github.com/sunerpy/pt-tools/issues/418)) 三个 NexusPHP
  站点定义及 fixture 测试。三站均从 #info_block 解析上传/下载/分享率/魔力值/
  做种/下载数据(区别于传输行模式)，并补充 lastAccessAt 以支持保号探测。
  ptfans 启用 H&R(168 小时)，kamept 额外解析做种积分。

### Testing

- **site**: 为三个新站点补充真实 HTML 校验用例
  将 pandapt/ptfans/kamept 加入 TestRealHTML_UserInfo/Search/Detail 用例表，
  针对采集到的真实页面 HTML 验证搜索/详情/用户信息字段解析正确。

## [0.37.0] - 2026-06-16

### Bug Fixes

- **site-login**: 细化无 Cookie 时的探测诊断文案
- UNKNOWN 探测在 cookie/401/403 类错误时给出可操作提示 - 引导用户用浏览器扩展同步 Cookie，非认证错误保留原始错误 - .gitignore 忽略 .omo 内部状态目录
- **rss**: 推送失败种子不再重复下载触发站点限制
- 新增 shouldSkipSiteDownload 闸门：已推送/超重试上限/已下载且文件存在时跳过重新下载 - 两处 RSS 下载循环接入，避免每周期重抓站点 .torrent 触发 M-Team 下载次数限制
- **rss**: 兼容无 enclosure 的 RSS 并记录丢弃项
- 入队放宽：有 enclosure 或有 Link 的 item 均处理（适配 mteam API 型 RSS）- torrentURL 缺 enclosure 时回退 item.Link - 无下载链接的条目不再静默丢弃，记录丢弃数量

### Dependencies (Frontend)

- **pnpm**: Bump sass from 1.100.0 to 1.101.0 in /web/frontend ([#406](https://github.com/sunerpy/pt-tools/issues/406)) ([#406](https://github.com/sunerpy/pt-tools/pull/406))
  Bumps [sass](https://github.com/sass/dart-sass) from 1.100.0 to 1.101.0. - [Release notes](https://github.com/sass/dart-sass/releases) - [Changelog](https://github.com/sass/dart-sass/blob/main/CHANGELOG.md) - [Commits](https://github.com/sass/dart-sass/compare/1.100.0...1.101.0)

      ---
      updated-dependencies:
      - dependency-name: sass
       dependency-version: 1.101.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-tsc from 3.3.4 to 3.3.5 in /web/frontend ([#409](https://github.com/sunerpy/pt-tools/issues/409)) ([#409](https://github.com/sunerpy/pt-tools/pull/409))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.3.4 to 3.3.5. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.5/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.5
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.54.0 to 0.55.0 in /web/frontend ([#411](https://github.com/sunerpy/pt-tools/issues/411)) ([#411](https://github.com/sunerpy/pt-tools/pull/411))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.54.0 to 0.55.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.55.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.55.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump element-plus from 2.14.1 to 2.14.2 in /web/frontend ([#413](https://github.com/sunerpy/pt-tools/issues/413)) ([#413](https://github.com/sunerpy/pt-tools/pull/413))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.14.1 to 2.14.2. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.14.1...2.14.2)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.14.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump dompurify from 3.4.8 to 3.4.10 in /web/frontend ([#410](https://github.com/sunerpy/pt-tools/issues/410)) ([#410](https://github.com/sunerpy/pt-tools/pull/410))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.8 to 3.4.10. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.8...3.4.10)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.10
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue from 3.5.35 to 3.5.38 in /web/frontend ([#412](https://github.com/sunerpy/pt-tools/issues/412)) ([#412](https://github.com/sunerpy/pt-tools/pull/412))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.35 to 3.5.38. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.35...v3.5.38)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.38
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vitest from 4.1.8 to 4.1.9 in /web/frontend ([#408](https://github.com/sunerpy/pt-tools/issues/408)) ([#408](https://github.com/sunerpy/pt-tools/pull/408))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.8 to 4.1.9. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Changelog](https://github.com/vitest-dev/vitest/blob/main/docs/releases.md) - [Commits](https://github.com/vitest-dev/vitest/commits/HEAD/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.9
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump github.com/mymmrac/telego from 1.9.0 to 1.10.0 ([#407](https://github.com/sunerpy/pt-tools/issues/407)) ([#407](https://github.com/sunerpy/pt-tools/pull/407))
  Bumps [github.com/mymmrac/telego](https://github.com/mymmrac/telego) from 1.9.0 to 1.10.0. - [Release notes](https://github.com/mymmrac/telego/releases) - [Commits](https://github.com/mymmrac/telego/compare/v1.9.0...v1.10.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/mymmrac/telego
       dependency-version: 1.10.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/tidwall/gjson from 1.18.0 to 1.19.0 ([#365](https://github.com/sunerpy/pt-tools/issues/365)) ([#365](https://github.com/sunerpy/pt-tools/pull/365))
  Bumps [github.com/tidwall/gjson](https://github.com/tidwall/gjson) from 1.18.0 to 1.19.0. - [Commits](https://github.com/tidwall/gjson/compare/v1.18.0...v1.19.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/tidwall/gjson
       dependency-version: 1.19.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **site**: 增加单站点刷流容量限制
- SiteSetting 新增 SeedingCapacityGB（0=不限制）- 推送前按下载器实时聚合该站点做种总量，超限拒绝推送 - 获取做种量失败时 fail-closed 拒绝，避免超刷
- **web**: 站点配置增加刷流容量上限输入
- SiteConfig 运行时结构、ConfigStore 映射、Web API DTO 透传 SeedingCapacityGB - 站点详情页增加「刷流容量上限 (GB)」输入项，0=不限制

### Styling

- **web**: Oxfmt 格式化站点容量上限提示

## [0.36.0] - 2026-06-09

### Features

- **site**: 适配 ZmPT 站点
- 新增 NexusPHP 架构站点 zmpt.cc（织梦）定义与 fixture 测试 - 从 #info_block 解析用户数据，bonus 适配「电力值」标签 - 配置 lastAccessAt 选择器以支持保号探测 - 浏览器扩展 KNOWN_SITES 增加 zmpt - docs/sites.md 更新站点列表与计数

## [0.35.2] - 2026-06-09

### Bug Fixes

- **site**: Parse lastAccess for hdfans/pttime/btschool & fix hdfans bonus
  The NexusPHP login-state probe classifies a site as PARSE_ERROR whenever
  GetUserInfo returns LastAccess == 0 (internal/sitelogin/probe_nexusphp.go),
  even when the cookie is valid and the username/stats parse fine. hdfans,
  pttime and btschool had no `lastAccessAt` selector, so their probe always
  failed with PARSE_ERROR. Add the standard `最近动向` lastAccessAt selector and
  wire it into each site's userdetails process.

      Also fix hdfans bonus always reading 0. hdfans was the only site listing
      `bonus` in its userdetails process. On userdetails the 魔力值 value lives in
      its own cell (e.g. "15,879,858.1") with no inline label, so the
      label-anchored bonus regex fails; parseNumber then yields "0", which (being
      non-empty) overwrites the correct value already parsed from #info_block on
      index.php. Drop `bonus` from hdfans' userdetails process to match every
      other site (bonus is sourced from #info_block on index.php).

      Verified against real userdetails HTML for all three sites; adds last-access
      backfill cases and an hdfans full-flow regression test (bonus + lastAccess).

- **build**: Fmt 流程排除 CHANGELOG 与 release 清单
- 新增 .oxfmtignore，fmt-oxfmt/fmt-check 经 --ignore-path 跳过
  CHANGELOG.md 及 release-please 清单 - 这些文件由 release 工作流 update-changelog job 专门格式化 - 修复两次 release 之间 format-check 对所有 PR 误报的问题

### Dependencies (Frontend)

- **pnpm**: Bump vitest from 4.1.7 to 4.1.8 in /web/frontend ([#394](https://github.com/sunerpy/pt-tools/issues/394)) ([#394](https://github.com/sunerpy/pt-tools/pull/394))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.7 to 4.1.8. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Changelog](https://github.com/vitest-dev/vitest/blob/main/docs/releases.md) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.8/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.8
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.68.0 to 1.69.0 in /web/frontend ([#396](https://github.com/sunerpy/pt-tools/issues/396)) ([#396](https://github.com/sunerpy/pt-tools/pull/396))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.68.0 to 1.69.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.69.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.69.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-tsc from 3.3.2 to 3.3.4 in /web/frontend ([#397](https://github.com/sunerpy/pt-tools/issues/397)) ([#397](https://github.com/sunerpy/pt-tools/pull/397))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.3.2 to 3.3.4. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.4/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.4
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.53.0 to 0.54.0 in /web/frontend ([#398](https://github.com/sunerpy/pt-tools/issues/398)) ([#398](https://github.com/sunerpy/pt-tools/pull/398))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.53.0 to 0.54.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.54.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.54.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @types/node from 25.9.1 to 25.9.2 in /web/frontend ([#400](https://github.com/sunerpy/pt-tools/issues/400)) ([#400](https://github.com/sunerpy/pt-tools/pull/400))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.9.1 to 25.9.2. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.9.2
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/sys from 0.45.0 to 0.46.0 ([#391](https://github.com/sunerpy/pt-tools/issues/391)) ([#391](https://github.com/sunerpy/pt-tools/pull/391))
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.45.0 to 0.46.0. - [Commits](https://github.com/golang/sys/compare/v0.45.0...v0.46.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.46.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/sync from 0.20.0 to 0.21.0 ([#395](https://github.com/sunerpy/pt-tools/issues/395)) ([#395](https://github.com/sunerpy/pt-tools/pull/395))
  Bumps [golang.org/x/sync](https://github.com/golang/sync) from 0.20.0 to 0.21.0. - [Commits](https://github.com/golang/sync/compare/v0.20.0...v0.21.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sync
       dependency-version: 0.21.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/text from 0.37.0 to 0.38.0 ([#393](https://github.com/sunerpy/pt-tools/issues/393)) ([#393](https://github.com/sunerpy/pt-tools/pull/393))
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.37.0 to 0.38.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.37.0...v0.38.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.38.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/crypto from 0.51.0 to 0.53.0 ([#392](https://github.com/sunerpy/pt-tools/issues/392)) ([#392](https://github.com/sunerpy/pt-tools/pull/392))
  Bumps [golang.org/x/crypto](https://github.com/golang/crypto) from 0.51.0 to 0.53.0. - [Commits](https://github.com/golang/crypto/compare/v0.51.0...v0.53.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/crypto
       dependency-version: 0.53.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

## [0.35.1] - 2026-06-05

### Bug Fixes

- **build**: Docker 构建镜像同步升级至 Go 1.26.4
- Makefile BUILD_IMAGE 默认值与 go.mod / Dockerfile 保持一致 - 修复 release 流水线 Docker 构建因 go.mod 要求 >=1.26.4 而失败

## [0.35.0] - 2026-06-05

### Bug Fixes

- **rss**: RSS 推送路径应用站点限速
- processSingleTorrentWithDownloader 推送前调用 applySiteSpeedLimits - 此前仅手动推送应用站点限速，RSS 自动下载种子无限速 - 新增端到端回归测试验证限速送达 AddTorrentFileEx
- **web**: Favicon 未缓存时返回占位图避免 404 刷屏
- nofetch 模式下站点图标未缓存时返回透明占位图（200）- 此前返回 404，浏览/添加站点页因前端预取持续刷屏 404 日志 - 占位图可缓存，消除重复请求

### Dependencies

- **deps**: 升级 Go 至 1.26.4
- 修复 net/textproto (GO-2026-5039) 与 crypto/x509 (GO-2026-5037) 标准库漏洞 - 同步更新 Dockerfile 构建镜像版本

### Dependencies (Frontend)

- **pnpm**: Bump dompurify from 3.4.5 to 3.4.8 in /web/frontend ([#379](https://github.com/sunerpy/pt-tools/issues/379)) ([#379](https://github.com/sunerpy/pt-tools/pull/379))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.5 to 3.4.8. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.5...3.4.8)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.8
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.50.0 to 0.53.0 in /web/frontend ([#381](https://github.com/sunerpy/pt-tools/issues/381)) ([#381](https://github.com/sunerpy/pt-tools/pull/381))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.50.0 to 0.53.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.53.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.53.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue from 3.5.34 to 3.5.35 in /web/frontend ([#384](https://github.com/sunerpy/pt-tools/issues/384)) ([#384](https://github.com/sunerpy/pt-tools/pull/384))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.34 to 3.5.35. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.34...v3.5.35)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.35
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.66.0 to 1.68.0 in /web/frontend ([#382](https://github.com/sunerpy/pt-tools/issues/382)) ([#382](https://github.com/sunerpy/pt-tools/pull/382))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.66.0 to 1.68.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.68.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.68.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump element-plus from 2.14.0 to 2.14.1 in /web/frontend ([#383](https://github.com/sunerpy/pt-tools/issues/383)) ([#383](https://github.com/sunerpy/pt-tools/pull/383))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.14.0 to 2.14.1. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.14.0...2.14.1)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.14.1
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-router from 5.0.7 to 5.1.0 in /web/frontend ([#380](https://github.com/sunerpy/pt-tools/issues/380)) ([#380](https://github.com/sunerpy/pt-tools/pull/380))
  Bumps [vue-router](https://github.com/vuejs/router) from 5.0.7 to 5.1.0. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v5.0.7...v5.1.0)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.1.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vite from 8.0.14 to 8.0.16 in /web/frontend ([#385](https://github.com/sunerpy/pt-tools/issues/385)) ([#385](https://github.com/sunerpy/pt-tools/pull/385))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.14 to 8.0.16. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.16/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.16
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Documentation

- **release-notes**: 添加 v0.34.0 公告覆盖文件
  用于 telegram-release-announce.yml workflow，替代 release-please 自动生成
  的 release body（含 commit SHA / 内部术语，对外用户视角不友好）。
- 精简 README 并补充 chatops 命令文档
- README 移除冗长版本亮点，改为指向 Release 与 CHANGELOG - 功能表增加登录态保号条目 - chatops 快速开始补充 /addrss 与 /delrss 命令

### Features

- **site-login**: 站点登录态探测保号体系与扩展协同
- 站点登录态探测(双轨 HTTP/cookie + API key)与封号提醒 - NexusPHP/Rousi/HDDolby 最近动向解析,38+ 站点 lastAccessAt 回填 - 探测调度每 6 小时 + 启动延迟初探,reminder 路径结构化日志 - 站点登录态探测端点(REST + 兼容路由)与一键/批量探测 - 测试提醒一键推送至通知通道,绕过 cron/tier 门控 - CloakBrowser 底层驱动(manager/CDP/各 schema)与配置页(端到端 fallback 待接入) - 非 cookie 站点保留登录态 cookie,driver 接受但隔离检索 - 浏览器扩展:cookie 跨域检测/登录状态错误本地化/批量打开站点/更新检查 - WebUI:站点页与用户统计页判定活跃/剩余天数/打开站点/风险提示横幅 - 修复 RSS 推送站点限速、favicon 占位、cookie 持久化、操作列布局 - vite 抑制 @vueuse INVALID_ANNOTATION 警告 - 文档:扩展优先 Edge 商店安装,CloakBrowser 接入状态澄清
- **chatops**: 增加互动添加和删除 RSS 订阅命令
- 新增 /addrss 向导命令，支持多步文本向导与单行快捷格式 - 新增 /delrss 命令，先列出站点 RSS 再按名称/ID/序号选择删除 - 站点和下载器选择均支持名称或列表序号 - ConfigStore 增加原子 AppendRSSToSite/DeleteRSSFromSite/ListRSSForSite - 抽取共享 RSS 校验器 rss_validator
- **web**: 支持在登录管理页编辑站点保号配置
- 站点列表新增保号配置弹窗，可编辑封禁阈值、提前提醒天数、提醒 cron、通知通道与探测模式 - 提醒 cron 增加格式说明 tooltip - 通知通道说明留空发送全部已启用通道，配置后仅发所选 - 修复 probe_mode 经配置接口未持久化的问题 - 收窄站点列表各列并压缩操作列间距，避免横向滚动
- **site**: 适配 PTLGS 站点
- 新增 NexusPHP 架构站点 ptlgs.org 定义与 fixture 测试 - 配置 lastAccessAt 选择器以支持保号探测 - 浏览器扩展 KNOWN_SITES 增加 ptlgs - docs/sites.md 更新站点列表与计数（close #377）

### Miscellaneous

- **ci**: 发版公告改为手动输入触发
- telegram-release-announce 增加 announcement 手动输入，优先级高于覆盖文件 - 更新 release-notes 说明文档为新流程

### Styling

- **changelog**: 应用 oxfmt 自动格式化

## [0.34.0] - 2026-05-28

### Bug Fixes

- **downloader**: RSS 推送遵循站点-下载器绑定，不再静默回退到 is_default
- **scheduler**: 磁盘预留独立于 CleanupEnabled 周期归零，避免单调累加

### Dependencies (Frontend)

- **pnpm**: Bump sass from 1.99.0 to 1.100.0 in /web/frontend ([#364](https://github.com/sunerpy/pt-tools/issues/364)) ([#364](https://github.com/sunerpy/pt-tools/pull/364))
  Bumps [sass](https://github.com/sass/dart-sass) from 1.99.0 to 1.100.0. - [Release notes](https://github.com/sass/dart-sass/releases) - [Changelog](https://github.com/sass/dart-sass/blob/main/CHANGELOG.md) - [Commits](https://github.com/sass/dart-sass/compare/1.99.0...1.100.0)

      ---
      updated-dependencies:
      - dependency-name: sass
       dependency-version: 1.100.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump dompurify from 3.4.2 to 3.4.5 in /web/frontend ([#368](https://github.com/sunerpy/pt-tools/issues/368)) ([#368](https://github.com/sunerpy/pt-tools/pull/368))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.2 to 3.4.5. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.2...3.4.5)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.5
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-tsc from 3.3.0 to 3.3.2 in /web/frontend ([#369](https://github.com/sunerpy/pt-tools/issues/369)) ([#369](https://github.com/sunerpy/pt-tools/pull/369))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.3.0 to 3.3.2. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.2/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.2
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.65.0 to 1.66.0 in /web/frontend ([#367](https://github.com/sunerpy/pt-tools/issues/367)) ([#367](https://github.com/sunerpy/pt-tools/pull/367))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.65.0 to 1.66.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.66.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.66.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vite from 8.0.13 to 8.0.14 in /web/frontend ([#370](https://github.com/sunerpy/pt-tools/issues/370)) ([#370](https://github.com/sunerpy/pt-tools/pull/370))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.13 to 8.0.14. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.14/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.14
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vitest from 4.1.6 to 4.1.7 in /web/frontend ([#372](https://github.com/sunerpy/pt-tools/issues/372)) ([#372](https://github.com/sunerpy/pt-tools/pull/372))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.6 to 4.1.7. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Changelog](https://github.com/vitest-dev/vitest/blob/main/docs/releases.md) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.7/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.7
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @types/node from 25.9.0 to 25.9.1 in /web/frontend ([#371](https://github.com/sunerpy/pt-tools/issues/371)) ([#371](https://github.com/sunerpy/pt-tools/pull/371))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.9.0 to 25.9.1. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.9.1
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Features

- **sites**: 新增 2 个 NexusPHP 站点适配（ourbits / mua）
  新增站点（均为 NexusPHP + Cookie 鉴权）：

      - OurBits (ourbits.club) — Issue #329
       - 标准 10 列 NexusPHP 表格
       - 详情页 h1 嵌入 free 折扣 + onmouseover 含剩余时间
       - 用户信息：标准 userdetails.php?id 路径
      - Mua (mua.xloli.cc, 二次元站点) — Issue #339
       - 9 列变体（无'进度'列）
       - userdetails URL 使用 uuid= 而非 id=，因此 id 字段从
       'td.rowhead:contains(用户ID/UID) + td' 提取整数 UID
       - 副标题在 td.embedded > span（无 optiontag/tag class）

      每站包含完整定义 + fixture 测试（搜索/详情/用户信息 + 无密钥校验）。
      此外两站点都被加入 real_html_validation_test.go 的 TestRealHTML_*
      测试列表，本地放置 issue 附件 ZIP 解压到 /tmp/site-zips/<id>/ 后
      即可对真实站点 HTML 跑回归。本次实现已用 issue 附件验证：

      - OurBits: 真实搜索 100 行解析 OK；详情 SizeMB=88709.1 / Discount=FREE；
       userinfo 全字段（id/name/bonus/seeding/leeching/uploaded/downloaded/ratio/
       levelName/joinTime/trueUploaded/trueDownloaded）解析非空
      - Mua: 真实搜索 100 行解析 OK；详情 SizeMB=1402.9 / Discount=FREE；
       userinfo 全字段（含 uuid 路径下的 UID 提取）解析非空

      浏览器扩展 KNOWN_SITES 同步更新（pt-sites.ts 中两域名已存在）。
      docs/sites.md 已适配站点数从 41 → 43，NexusPHP 系列从 37 → 39。

### Styling

- **changelog**: 应用 oxfmt 自动格式化
  CI Format Check 触发 oxfmt 重排已有 CHANGELOG 行；本次修复仅是格式调整，无内容变更。

## [0.33.0] - 2026-05-24

### Bug Fixes

- **ci**: Edge 商店 InReview 阻塞时软失败而非硬失败
  实验发现：Edge Add-ons Public API 不允许在前一次 submission 处于
  InReview 状态时上传新 draft package。0.2.2 实验中验证：

      - 0.2.0 / 0.2.1 失败：都是"InProgress → Failed"，~10s（验证管线后期失败）
      - 0.2.2 失败：直接"Failed"，<1s（同步前置条件检查失败）

      时间差 + null errorCode/errors 是"product 已被锁定，无法接受新 submission"
      的特征签名。Public API 没有公开端点查询 submission 列表（/overview/submissions
      是内部 Cookie 鉴权 endpoint），因此无法预检。

      修复：Wait for upload processing 步骤改为：
      - 失败 < 5s 且 errorCode/errors 都为 null
       → 视为前置条件失败（很可能是 InReview 阻塞）
       → 输出 ::warning:: + 操作指引（手动 workflow_dispatch 重试）
       → exit 0，软失败
      - 其它失败（慢速 / 有 errorCode / 有 errors）
       → 真实包错误，硬失败 exit 1

      Publish submission + Wait for publish processing 两步增加
      `if: env.UPLOAD_SOFT_FAIL != 'true'` 跳过保护。

      操作指引：前一次 submission 进入 InExtensionStore (Live) 后，
      `gh workflow run extension-publish.yml --ref main` 手动重试发布。

      Release artifact (zip + GitHub Release) 始终生成，软失败不影响。

- **qbit**: 检测到 HTML 响应时拒绝认证，避免错误 URL 静默通过

### CI/CD

- **extension-publish**: 放宽 InReview 软失败判定为基于响应 message
  Edge API 在已有 InReview 的提交时，会以 'An error occurred while performing the operation'+空 errorCode/errors 形式失败。原本 <5s 的时间窗口判定不够稳健，实测有 31s 才返回 Failed 的情况，会被误判为硬失败。改成基于响应 message 字面识别，时间窗口去掉。

### Features

- **extension**: API 错误分类与超时控制
- 新增 PtToolsApiError 类型化错误码：network_unreachable / timeout
  / auth_required / client_error / server_error / invalid_response
  / ping_failed / unknown - 错误码以 "[code] message" 前缀编码，可穿越 chrome.runtime 消息总线
  保留分类信息（messages.ts 的 Error→string 序列化只保留 .message）- friendlyErrorMessage() 把错误码映射到 i18n key，server/client 错误
  附带 HTTP 状态详情 - fetchWithTimeout: AbortController + 默认 10s 超时
  TypeError → network_unreachable
  AbortError → timeout - classifyHttpResponse: 401/0/opaqueredirect → auth_required
  4xx → client_error，5xx → server_error - api-client.ts: - 所有 fetch 改用 fetchWithTimeout - 4xx/5xx 通过 classifyHttpResponse 抛 PtToolsApiError - 移除硬编码中文 AUTH_REQUIRED_MESSAGE - ping() 不再静默吞掉错误（旧版 catch{} 返回 false 让用户看不到原因），
  现在抛 PtToolsApiError，由调用方决定如何处理
- **extension**: SYNC_COOKIES 区分 test-vs-save，加 chrome.notifications 自动同步反馈
- onMessage("SYNC_COOKIES") 新行为：- 提供用户名密码 = 显式 "测试连接"，ping 失败抛错，弹窗看到具体原因 - 仅 baseUrl = 静默 "保存设置"，ping 失败仍保存 URL 但 connected=false，
  弹窗显示 warning（设置已保存但未连通）- 修复旧 bug：ping 失败时弹窗显示绿色「连接成功」（旧 ping 永远 boolean）- maybeAutoSyncByDomain() 在弹窗关着时通过 chrome.notifications 推送：- 成功：「{site} Cookie 自动同步成功」- 失败：「{site} 同步失败：{friendly reason}」priority 2 - 失败原因经 friendlyErrorMessage() 翻译为可读中文 - 之前 logger.warn 是后台静默日志，用户完全看不见
- **extension**: 用 toast 替代单行 feedback；按操作分类显示成功/失败/警告
- 新增 useToast composable + ToastStack 组件 - 4 种 severity：success/error/warning/info，各自配色 + 图标 - 自动消失：success/info 3.5s，warning 6s，error 8s - 点击立即关闭，多条堆叠 - 进出场动画 - App.vue 重写所有 7 个 handler：- 单点同步成功 → success（含站点名）- 同步失败 → error，错误码经 friendlyErrorMessage() 翻译 - 自动同步开关 → info - 测试连接 → 服务器在线 success；离线 warning（提示设置已保存）- 保存设置（无凭据）→ ping 通 success，ping 不通 warning（不再误显绿色）- 批量同步分四档：全部成功 success / 部分成功 warning / 全部失败 error / 无可同步 warning - 失败站点列表显示站点名（之前只显示 siteId）- 删除孤儿组件 CookieSync.vue（零引用）
- **extension**: 新增 i18n 错误分类 key 与 notifications 权限
- manifest 增加 "notifications" 权限以支持 chrome.notifications.create()
  自动同步运行时弹窗关闭，依赖 OS 通知反馈 - 新增 i18n key（zh-CN + en-US 双语）：- feedback.syncSuccess（带站点名占位符）- feedback.autoSyncEnabled / autoSyncDisabled - feedback.settingsSavedNotConnected - feedback.batchAllSynced / batchPartial / batchAllFailed - error.networkUnreachable / timeout / authRequired - error.clientError（占位符填 HTTP 状态详情）- error.serverError / pingFailed / invalidResponseFromPtTools - notification.autoSyncSuccess / autoSyncSuccessBody - notification.autoSyncFailure / autoSyncFailureBody - 修复历史漏译（中文 locale 中夹杂英文）：- error.noActiveTab "No active tab" → "未找到活动标签页" - error.invalidResponse "Invalid response" → "响应数据无效" - error.ptToolsLoginFailed "pt-tools login failed" → "pt-tools 登录失败，请检查用户名密码" - 版本 0.2.2 → 0.2.3

## [ext-v0.2.2] - 2026-05-23

### Documentation

- **extension**: 新增 PRIVACY.md 用于 Edge 商店隐私策略 URL
  Microsoft Edge 商店 0.2.1 提交被拒，API 返回仅
  "An error occurred while performing the operation"。通过
  Partner Center 页面诊断定位到隐私表未填。

      隐私策略 URL 为隐私表必填项。本文档详细阐述：
      - 数据读取/传输/不传输范围（仅同步到用户自部署 pt-tools）
      - 自动脱敏规则（Cookie 值 / 邮箱 / IP / API Key 等）
      - 所有权限（storage / activeTab / scripting / cookies / tabs）逆向用途
      - 未使用远程代码声明
      - 开源审计指引与联系方式

      提交后 URL 会预在 Edge 商店扩展页面公开展示。

### Miscellaneous

- **extension**: 发布 0.2.2 验证 API 发布路径
  0.2.1 经 Partner Center Web UI 提交后已 InReview，stuck draft 槽位
  被消费。本次纯版本号 bump（无任何代码改动）作为判别实验：

      - 通过 ext-v0.2.2 tag 触发 extension-publish workflow
      - workflow 仅走 Public Add-ons API（非 Web UI）
      - 若 publish-edge job 全绿、商店 Submission 进入 InReview：
       hypothesis (a) stuck-draft 已消除，未来 API path 可持续使用
      - 若仍报 status=Failed errorCode=null：
       hypothesis (c) 后端流水线差异占主导，需进一步排查 zip 内容
       （locale/manifest 归一化）或申请 Microsoft 工单查内部错误

      不含任何业务变更，与 0.2.1 zip 字节差异仅 manifest version 字段。

## [ext-v0.2.1] - 2026-05-23

### Bug Fixes

- **ci**: Edge 商店发布从 Location 头提取 OperationID
- 微软 Add-ons API 在 202 响应的 Location 头返回 OperationID（不在 body）- 之前用 grep -oP body 抓 "id" 字段始终为空，env 变量 $operation_id 是空字符串 - 状态轮询 URL 拼成 /operations/ 拿不到合法响应，20 次循环全部 Unknown - 但 if/elif 没有 else 分支，循环跑完后步骤继续执行 - 最终 publish 调用看似 202 成功，实际微软那边没有可发布的 draft，submission stuck - 表现：CI 全绿但商店仍是旧版本（0.1.0）

      修复：
      - 改用 curl -D 把 headers 写到独立文件，从 Location 行提取 OperationID
      - 上传/发布两步均用大写 $UPLOAD_OPERATION_ID / $PUBLISH_OPERATION_ID 通过 GITHUB_ENV 传递
      - 30 次轮询结束仍未 Succeeded 必须 fail（不再静默继续）
      - 新增 publish 后的状态轮询，确认 submission 真正进入审核
      - 全步骤 set -euo pipefail，header 与 body 完整打印便于排障

      参考：
      https://learn.microsoft.com/en-us/microsoft-edge/extensions-chromium/publish/api/using-addons-api

- **extension**: 修复 SpringSunday Cookie 检测使用 SPRINGID
- SSD（springsunday.net）已迁移到 PHP session 鉴权 - session_name=SPRINGID 是站点唯一鉴权 cookie - 不再下发传统 NexusPHP 的 c_secure_uid / c_secure_pass / c_secure_tracker_ssl 三件套 - 插件之前硬编码要求三件套，导致已登录用户被判定为 missing - 表现：扩展弹窗显示"❌ Cookie 缺失"，无法同步到 pt-tools

      修复：
      - KNOWN_SITES 中 SpringSunday 的 cookieNames 从三件套改为 [SPRINGID]
      - 版本 0.2.0 → 0.2.1（package.json + src/manifest.ts）

### Dependencies (Go)

- **go**: Bump golang.org/x/net 0.53.0 -> 0.55.0 修复 5 个 HTML 解析 CVE
  govulncheck 报告 site/v2/nexusphp_driver.go 通过 goquery.NewDocumentFromReader
  触发 golang.org/x/net/html 的 5 个漏洞：

      - GO-2026-5028 解析任意 HTML 时的 DoS
      - GO-2026-5027 foreign content 中元素处理错误
      - GO-2026-5025 foreign content 中命名空间元素处理错误
      - 另 2 个 x/net/html 同源 advisory

      修复仅升级到 v0.55.0；go mod tidy 顺手把已被 web 子包直接导入的
      RomiChan/websocket 与 tidwall/gjson 从 indirect 提到 direct（不影响构建）。

      go.mod 自带 vendor 目录非 git 跟踪，本次只更新 go.mod / go.sum。

### Styling

- **changelog**: Oxfmt 自动格式化历史 v0.24.0 条目
  CI 的 Format Check 因 oxfmt 输出与仓库版本漂移而失败。漂移点是 v0.24.0
  （OpenCD/PTT 适配）一个嵌套列表的 markdown 转义：oxfmt 把多层 "_" / "*"
  归一化为反斜杠转义。仅文档格式调整，不改任何内容。

## [0.32.1] - 2026-05-22

### Bug Fixes

- **scheduler**: 修复部分种子免费期结束后未自动暂停
- updateAllMonitoredProgress / updateAllPushedTasksProgress 不再仅凭
  progress=1.0 标记 is_completed；新增 isTorrentTrulyCompleted 同时校验
  下载器状态（仅 Seeding/Queued 视为完成），避免 pausedDL/missingFiles/
  checkingResumeData 等噪音状态被误判，导致种子被永久排除出免费期监控。- 移除完成路径上的 CancelTorrent，让定时器继续生效，便于后续真实状态
  确认。- periodicCheck 在处理已过期种子之外，新增 rescheduleMissingFutureTorrents
  补预约：扫描 free_end_time>now 但不在 pendingTasks 中的种子并重新调度，
  覆盖初始 Schedule 漏调用 / 进程重启丢失定时器的场景。- ScheduleTorrent 在跳过调度时输出 Debug 日志（缺 FreeEndTime 或
  DownloaderTaskID 各自独立提示），成功调度时升级到 Info 级别，便于
  运维 grep "跳过调度" 诊断。- 测试：新增 4 组真实路径回归——pausedDL/stoppedDL/error/missingFiles/
  checkingResumeData 在 progress=1.0 不应被标记完成；
  uploading/stalledUP/forcedUP 应被标记完成；
  periodicCheck 必须补预约错过初始 Schedule 的未来过期种子；
  ScheduleTorrent 在缺前置条件时不进入 pendingTasks。- 更新 mock qBit 服务器：progress=1.0 时返回 uploading/stalledUP，
  贴合真实 qBit 语义。

### Build

- **release**: 公告流程支持自定义 release-notes 文件并隐藏依赖噪音
- telegram-release-announce.yml 在读取 release.body 之前先尝试加载
  .github/release-notes/<tag>.md（带或不带 v 前缀均可）；存在则覆盖
  release.body 作为 TG 公告输入。修复 v0.32.0 公告被 release-please
  squash 进来的 6 个 dependabot PR body 污染、commit body 被截断的问题。- release-please-config.json 增加 changelog-sections，将 chore / docs /
  style / refactor / test / build / ci / deps / deps(go) / deps(pnpm)
  全部 hidden=true，仅在公告与 release body 中保留 feat / fix / perf /
  revert，避免 dependabot 升级污染 release notes。CHANGELOG.md 仍由
  git-cliff 单独完整生成。- 新增 .github/release-notes/README.md 说明覆盖文件命名与发版流程，
  以及预置 v0.32.1.md 作为本次发版的精简公告（≤ 400 字）。

### Documentation

- **release-notes**: 合并 v0.32.0 公告至 v0.32.1，统一对外发布
  v0.32.0 的 TG 公告由于 release-please 自动 body 被 dependabot 6 个 deps PR 污染、commit body 被截断，未能符合精简要求。本次发版的 TG 公告改为合并版，覆盖两次 release 的所有用户可见改动：

      - 磁盘保护并发 race + 日志拆分（Issue #299）
      - 5 站点 UserInfo 字段同步（Issue #332）
      - GTKPW Cloudflare RSS UA
      - 哈希计算失败提示
      - 自动暂停误标完成 (v0.32.1 新修)

      字数 ≈ 365 中文字符，符合 ≤400 限制；通过 .github/release-notes/v0.32.1.md 走新引入的 TG 公告覆盖路径。

## [0.32.0] - 2026-05-22

### Bug Fixes

- **core**: 修复磁盘保护 race、站点字段同步、RSS Cloudflare 与下载器 URL 等用户反馈问题
- 磁盘保护 (Issue #299 race 修复) - 推送成功后保留预留，由 cleanup_monitor 周期 Reset 归还，避免 qBit 可见性窗口内并发 worker 重复借用空间 - cleanup_monitor.runOnce 的 Reset 包入 PushMutex，避免与 worker 临界区交错 - DB 缺失 TorrentSize 时回退到 ComputeTorrentSize 解析种子文件 - 日志拆分输出 qBit可用 / 下载中待占用 / 本进程预留 / 有效空间，解释空间不足原因 - 手动添加 API 加入磁盘保护，magnet/URL 在保护启用时拒绝放行 - 默认全局配置启用 CleanupDiskProtect 与 50GB 保底 - Transmission GetDiskSpace 改为 fail-closed - 新增 TestDiskProtect_RealRSSPath_SuccessKeepsReservation 端到端 race 回归

      - 站点字段同步 (Issue #332)
       - 基于 issue 用户上传的真实 DOM 重写 nicept/gtkpw/gamegamept 的 trueUploaded/trueDownloaded 选择器，从 传输/傳送 row 内 实际上传量/實際上傳量 strong 标签提取
       - 撤回 seedingSize 显式选择器，恢复 driver 自动 FetchSeedingStatus ajax 兜底
       - bonusPerHour 改用 #outer / #info_block 容器 + 紧凑正则，避免误匹配
       - pttime 时魔从 userdetails.php 内联 (xx魔力/小时) 解析，无需 mybonus.php
       - mteam 增加 trueUploaded/trueDownloaded JSON 字段映射
       - 各站 fixture 测试更新为真实 DOM 形态

      - 种子下载与同步稳定性
       - 下载响应先校验为合法 torrent 再落盘，错误信息附带 status/size/preview
       - mTorrent 详情接口增加 1.2s 本站频控与业务错误码识别
       - UserInfoService 拒绝空用户名，保存使用独立 10s 超时

      - RSS 抓取
       - fetchRSSFeed 改用浏览器 UA + 30s 超时，修复 Cloudflare-fronted 站点 (gtkpw) TLS reset

      - 下载器配置
       - qbit/transmission URL 自动补全 http:// 前缀，拒绝非 http(s)/带 userinfo/带 fragment 的输入

      - 推送日志降噪
       - 推送目标下载器未启用时改为 Warn，提示用户切换或启用，避免 Error 刷屏

### Dependencies (Frontend)

- **pnpm**: Bump oxlint from 1.64.0 to 1.65.0 in /web/frontend ([#343](https://github.com/sunerpy/pt-tools/issues/343)) ([#343](https://github.com/sunerpy/pt-tools/pull/343))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.64.0 to 1.65.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.65.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.65.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-tsc from 3.2.8 to 3.3.0 in /web/frontend ([#346](https://github.com/sunerpy/pt-tools/issues/346)) ([#346](https://github.com/sunerpy/pt-tools/pull/346))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.2.8 to 3.3.0. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.3.0/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.3.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vite from 8.0.12 to 8.0.13 in /web/frontend ([#347](https://github.com/sunerpy/pt-tools/issues/347)) ([#347](https://github.com/sunerpy/pt-tools/pull/347))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.12 to 8.0.13. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.13/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.13
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-router from 5.0.6 to 5.0.7 in /web/frontend ([#344](https://github.com/sunerpy/pt-tools/issues/344)) ([#344](https://github.com/sunerpy/pt-tools/pull/344))
  Bumps [vue-router](https://github.com/vuejs/router) from 5.0.6 to 5.0.7. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v5.0.6...v5.0.7)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.0.7
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @vitejs/plugin-vue from 6.0.6 to 6.0.7 in /web/frontend ([#348](https://github.com/sunerpy/pt-tools/issues/348)) ([#348](https://github.com/sunerpy/pt-tools/pull/348))
  Bumps [@vitejs/plugin-vue](https://github.com/vitejs/vite-plugin-vue/tree/HEAD/packages/plugin-vue) from 6.0.6 to 6.0.7. - [Release notes](https://github.com/vitejs/vite-plugin-vue/releases) - [Changelog](https://github.com/vitejs/vite-plugin-vue/blob/main/packages/plugin-vue/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite-plugin-vue/commits/plugin-vue@6.0.7/packages/plugin-vue)

      ---
      updated-dependencies:
      - dependency-name: "@vitejs/plugin-vue"
       dependency-version: 6.0.7
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.49.0 to 0.50.0 in /web/frontend ([#349](https://github.com/sunerpy/pt-tools/issues/349)) ([#349](https://github.com/sunerpy/pt-tools/pull/349))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.49.0 to 0.50.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.50.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.50.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @types/node from 25.6.0 to 25.9.0 in /web/frontend ([#350](https://github.com/sunerpy/pt-tools/issues/350)) ([#350](https://github.com/sunerpy/pt-tools/pull/350))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.6.0 to 25.9.0. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.9.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

### Features

- **ui**: 优化侧栏菜单激活逻辑，支持详情页与子路由映射
- 新增 routeNameToMenuIndex 映射表，解决路由 name 与菜单 index 不一致问题 - 改进 activeMenu 计算逻辑，避免首屏闪烁并正确匹配子菜单项

## [0.31.3] - 2026-05-17

### Bug Fixes

- **chatops**: 5 个用户反馈 bug + 表单/权限/UX 改进 (v0.31.3) ([#341](https://github.com/sunerpy/pt-tools/issues/341)) ([#341](https://github.com/sunerpy/pt-tools/pull/341))

* fix(chatops/telegram): allowed_users 用户可以使用非管理员命令

      之前 Telegram adapter 在 permitted() 里硬性要求"任何斜杠命令必须 admin"，
      导致 allowed_users 的普通用户连 /help / /version 这种纯查询都被回复
      "只有管理员才有权限执行此命令。"，与设计意图不符，且与 QQ adapter 行为不
      一致 (QQ 同时接受 admin + allowed 进入命令链)。

      修复：

      - adapter 层只检查白名单（admin OR allowed），任意名单内用户都能进入命令链
      - 命令级别的 AdminOnly 检查由 MessageChain.Process 在 binding.PtAdmin 上
       细粒度执行，回复 "需管理员权限"（已存在的逻辑）
      - AdminOnly 标记的 4 个命令仍然限管理员: /unbind /delete /pause /resume
      - 其余 7 个命令（/help /status /version /tasks /sites /torrents /bind）
       对所有白名单用户开放
      - 删除 adminOnlyMessage 常量，permitted/denyReason/replyDenied 移除
       isCommand 参数

      文档同步：chatops-telegram.md 字段语义说明表更新 allowed_users 权限范围。

      测试：新增 TestPermitted_AdmitsBothListsForAllMessages、
      TestPermitted_EmptyLists、TestDenyReason_AlwaysNotInWhitelist；
      将 TestTelegramAdapter_PermissionGate_NonAdminCommand 改写为
      TestTelegramAdapter_PermissionGate_AllowedUserCanSendCommands 验证新语义。

      * fix(web): API 路径 auth 失败时返 401 JSON 而非 302 重定向，扩展同步 Cookie 不再误报 405

      之前 auth middleware 对未登录请求一律 302 跳 /login，浏览器扩展 fetch
      默认 follow 重定向 → GET /login → /login 仅接受 POST → 405 Method Not
      Allowed。用户看到 "HTTP 405" 完全不知道是 session 问题。

      - web/server.go: auth middleware 检测 r.URL.Path 前缀 /api/，API 请求返
       401 + JSON {error:"unauthorized", message:"..."}；SPA 路径保持 302
       让浏览器用户透明跳转到 /login
      - tools/browser-extension/src/modules/sync/api-client.ts: fetch 加
       redirect:"manual"，对 401/opaqueredirect 显式抛 "未登录或会话已过期"
       错误，让用户知道要先在扩展里登录 pt-tools；getSites/ping 同步加固
      - web/server_test.go: 新增 TestAuth_APIPathReturns401_NotRedirect 与
       TestAuth_SPAPathReturns302_StillRedirects 双向覆盖

      * fix(chatops/chain): 非命令消息回复 /help 提示，不再 silent drop

      之前用户发非 / 开头的普通文本（"你好" 等）被 silent ignore，没回复，
      用户以为 bot 挂了。改为：
      - 回复："🤖 我只识别命令消息（以 / 开头）。\n\n发送 /help 查看支持的命令清单。"
      - audit result 由 user_message_ignored 改为 user_message_hinted 区分

      unknown-command 分支（/ 开头但命令不存在）的"命令未知，发送 /help 查看"
      逻辑保持不变。测试更新：
      - TestProcess_FreeText_Bound_Ignored 改名为 TestProcess_FreeText_Bound_RepliesWithHelpHint
      - 现在验证回复包含 /help 和命令消息相关内容

      * fix(chatops/web): Telegram 表单 admin_users/allowed_users/default_chat_id 双向绑定

      - textarea 直接 v-model 到 conf.admin_users（[]int64），数组在 input 显示
       为空或乱码；保存时把 textarea 字符串当数组发，后端解析失败导致编辑保存
       不生效
      - 引入 tgForm 独立 reactive 持有 *_text 字段：加载时数组 → 逗号分隔文本，
       保存时文本 → 数字数组（parseUserIdList 容错空白和非数字）
      - default_chat_id 同理：number 显示为字符串，保存时含字母（@username）
       保留字符串供 Telegram 公开频道使用，纯数字回转 number
      - unpackNotificationResponse 此前仅 QQ 数组字段透传，Telegram []int64 与
       数字 default_chat_id 被静默丢弃；扩充 arrayFields/numericFields 使
       Telegram 配置完整流到表单
      - QQ 既有 helper 重命名为通用 userIdListToText/parseUserIdList，TG/QQ 共用
      - 提示文本明确格式（含示例）与权限范围

      * fix(chatops/web): Telegram 表单 v-model 绑定到 tgForm 而不是 conf

      01bb4f0 子 agent 把 *_text 字段写在 tgForm reactive 里，但 template
      v-model 写成 (conf as any).admin_users_text — conf 上没这字段，强转
      读到 undefined，textarea 永远空白。

      3 处 v-model 改为 tgForm.{admin_users,allowed_users,default_chat_id}_text，
      与 loadDetail / saveCredentials 中的 tgForm.* 引用对齐。

      * chore: oxfmt 同步 CHANGELOG.md / chatops-telegram.md / api-client.ts

## [0.31.2] - 2026-05-16

### Bug Fixes

- **chatops**: 修复 4 个通知通道 bug + 配置热重载 (v0.31.2) ([#340](https://github.com/sunerpy/pt-tools/issues/340)) ([#340](https://github.com/sunerpy/pt-tools/pull/340))

* fix(chatops/notify): 测试消息不再走 outbox fallback，失败直接报错给前端

      之前 TestConf → Push → manager.Send 超时/失败时 fallback 到 Enqueue（写
      notification_outbox 等异步重试），返回 nil 给 handler，前端 toast 显示
      "测试消息发送成功"——但消息其实没送达，用户被误导。

      测试消息的语义是"立即验证通道工作"，与业务通知（应当 fallback retry）
      不同。新增 PushSync：仅同步 manager.Send + 5s 超时，错误原样返回，**不写
      outbox**。TestConf 改用 PushSync。

      前端 NotificationDetail.vue 收到错误后展示明确失败 toast 含原因；后端
      testNotification handler 在错误响应里给出操作提示（检查网络 / proxy_url /
      NapCat WS）。

      业务通知（free-end / 上新 RSS / chatops 命令回复等）继续走原 Push（含
      outbox fallback），不受影响。

      * fix(chatops/notify): UpdateConf 合并配置而非整体覆盖，避免编辑时丢失字段

      之前 UpdateConf 把前端发的 partial config_json 整体加密覆盖到 DB，结果用户
      在 Web UI 编辑某一项时（比如只填 proxy_url），其他原有字段（admin_users /
      default_chat_id 等）全部丢失。

      新行为：UpdateConf 接到 config_json 时先解密 DB 现有值，json.Unmarshal 成
      map，与 partial 新值 merge（新值覆盖、缺失键保留），再加密回写。

      前端 loadDetail 同步修复：把 GET 返回的 config_json 对象 flatten 到表单
      绑定的 conf 上，避免编辑表单 v-model 显示为空。

      单测覆盖 partial update 不丢字段、partial 同 key 覆盖两个场景。

      * feat(chatops/notify): 通道配置变更后自动热重载，无需重启服务

      之前 UpdateConf / CreateConf / DeleteConf 修改 DB 后，运行中的通道实例
      继续使用启动时的旧配置（如 proxy_url、bot_token），用户必须手动重启服务
      才能让新配置生效。

      - NotificationService 在 Create/Update/DeleteConf 成功后 publish
       events.ConfigChanged{Source: "notification"}
      - cmd/web.go 在 bootstrapChatOps 后启动订阅 goroutine，收到该事件时
       重建 bs.channels：先逐个 Close 旧实例（带 chatopsShutdownPerStep
       超时），再调 initEnabledChannels 重新加载所有 enabled=true 的 conf
       并 Init，最后重新注册 RSS callback action handler 与 liveManager
      - 全量重建匹配 core/config_store.go 现有模式，避免逐通道 dirty 状态
       追踪；通道 Init 是轻量操作（TG 仅打开新 HTTPS client）
      - internal/app/notification_service_test.go 新增 4 个测试覆盖
       Create/Update/Delete 触发事件、空 UpdateConf 不触发事件

      实测：编辑 telegram conf 的 proxy_url 后 1ms 内通道重建完成，下一次
      SendMessage 自动通过新代理发送，无需重启进程。

      * fix(chatops/telegram): default_chat_id / admin_users 容错 string 与 int 混合输入

      之前 Config 用强类型 int64 / []int64，用户在 Web UI 表单填字符串
      （@channelusername、加引号的数字 "8576996727"、混合数组等）会让整个
      channel init 失败：

       ChatOps 通道初始化失败 conf_id=1 type=telegram: telegram: 解析
       config_json 失败: json: cannot unmarshal string into Go struct field
       Config.default_chat_id of type int64

      按 Telegram Bot API 官方语义，chat_id 同时支持 Integer 与 String
      (@channelusername)。改 Config 字段为 json.RawMessage，访问通过 helper
      （DefaultChatIDInt / DefaultChatIDUsername / AdminUsersList /
      AllowedUsersList）做容错解析：

      - 数字 → ID
      - 加引号的数字字符串 → 解析为 ID
      - @ 前缀字符串 → Username（@ 缺失自动补）
      - 混合数组中坏条目跳过、不再 abort init

      resolveChatID 返回 telego.ChatID 而非 int64，让 username 形式也能正常发
      （频道公告等用例需要）。inbound.go 鉴权改用 cfg.AdminUsersList() /
      cfg.AllowedUsersList()。

      新增单测覆盖 int / 加引号 int / @username / mixed array / bad entry 五种
      输入。

      * fix(test): rss_retry_worker_test 协调 mockNow 与 row CreatedAt 避免时区差异 fail

      之前测试用 real time.Now() 创建 row 但用 mock 2026-05-16 12:00 UTC 作为 worker now，
      两者时差导致 query 'next_retry_at <= mock_now' 在 CI（UTC）和某些时区本地都找不到
      row (past = real_now - 1min > mock_now)。

      改用一致 mockNow 作为整个测试的时间基准：row.CreatedAt / past / w.now() 全部锚定
      mockNow，确保 query 总能命中。

## [ext-v0.2.0] - 2026-05-16

### Bug Fixes

- **ci/extension-publish**: 通过 env 注入 secrets 防止 $ 字符被 shell 展开 ([#336](https://github.com/sunerpy/pt-tools/issues/336)) ([#336](https://github.com/sunerpy/pt-tools/pull/336))
含 $ 字符的 EDGE_API_KEY 在 ${{ secrets.EDGE_API_KEY }} 模板展开后直接进入
      shell 命令字符串，bash 把 $BzUHf30Hi8G3N 当作变量替换为空，导致 API 鉴权
  401。改为通过 env: 注入 + shell 用 "$VAR" 引用，避免任何展开。

### Miscellaneous

- **extension**: 版本 0.1.0 → 0.2.0 准备首次 Edge 商店 API 发布 ([#335](https://github.com/sunerpy/pt-tools/issues/335)) ([#335](https://github.com/sunerpy/pt-tools/pull/335))

* chore(extension): 版本 0.1.0 → 0.2.0 准备首次 Edge 商店 API 发布

      * chore: oxfmt 同步 CHANGELOG.md (release-please 提交后)

## [0.31.1] - 2026-05-16

### Bug Fixes

- 修复 v0.31.0 发版公告链路 + 添加 CRX 构建 (v0.31.1) ([#333](https://github.com/sunerpy/pt-tools/issues/333)) ([#333](https://github.com/sunerpy/pt-tools/pull/333))

* docs(chatops): 移除不存在的占位截图引用

      botfather-create-bot.png / telegram-getupdates.png / napcat-* 系列 5 张
      图实际未捕获（属于用户侧 QQ / TG 客户端或 NapCat 容器 WebUI），文档里
      "请自行截图"的占位 UX 较差。改为：
      - 删除 ![...](path.png) 占位与对应"截图位置..."blockquote
      - 关键步骤补一行简洁文字提示（仅 getUpdates 那处加 from.id/chat.id 提示）
      - 周围编号步骤已充分描述操作，无需额外说明

      不影响已存在的 chatops-*.png（telegram-detail / bindings-* / notifications-list /
      qq-detail / add-channel-dialog / audit-stats / rss-notifications）。

      * fix(ci/tg-release): workflow 缺少 actions/checkout 导致脚本路径找不到

      * fix(ci/tg-release): 修复多 H2 / 缩进 bullet / PR 链接重复导致公告内容丢失

      v0.31.0 公告（msg_id 170）只显示了"…还有 3 项已省略"，关键内容全没。
      排查发现三个独立 bug：

      1. 缩进代码块启发式（4+ 空格 → 包成 code span）误把 release-please /
       git-cliff 的缩进 bullet 转成超长代码行，触发后续截断。删除该启发式。
      2. release body 多个 H2（`## What's Changed` 后跟 `## [0.31.0] - YYYY-MM-DD`），
       后者被渲染成"📌 [0.31.0] - ..."噪音。新增 _VERSION_TAG_H2 正则跳过版本
       标签 H2。
      3. release body 含重复的 PR 链接（[#330](issues) + [#330](pull) 两个），
       _preprocess_body 添加去重 regex。

      附加增强：
      - 缩进 bullet 三级渲染：0-1 空格 → •，2-5 → ◦，6+ → ▸
      - 缩进 bullet 不再继承 conventional commits emoji（顶层独占）
      - 智能截断：先丢 ▸ 层，再丢 ◦ 层，最后才硬截断 • 边界
      - 字节预算改为字符预算（TG 限制是 4096 UTF-16 chars 而非字节），
       中文场景下避免误判 over-budget
      - 剥离 release-please 追加的 Installation/Docker Images 等冗余章节

      实测：v0.31.0 真实 body 渲染后 3411 chars / 4704 bytes，无截断，
      40 个嵌套 bullet 全部可见，msg_id 172 已成功发送并 pin。

      * feat(ci/release): 每次 release 额外签名构建 .crx 浏览器扩展产物

      附在 release 资产里供用户直接安装到 Chrome（无需 unpacked 模式）。

      - release-please.yml: 在 zip 构建后追加 crx 构建（用 pnpm dlx crx + 解码
       CRX_PRIVATE_KEY 私钥）；签名后上传至 release assets，构建步骤受 secret
       存在性 guard 保护，缺失时安静 skip
      - release-please.yml: RELEASE_NOTES 模板增加 Browser Extension 区块，
       列出 zip / crx 两种下载格式
      - README-secrets.md: 文档化 CRX_PRIVATE_KEY 一次性设置流程（openssl 生成
       + base64 编码 + 妥善保管）
      - README.md: 浏览器扩展安装小节补充 .crx 直装说明

      注意：私钥必须 across releases 稳定，否则用户失去 auto-update 路径。

      * chore: oxfmt 同步 .github/README-secrets.md / CHANGELOG.md / docs/guide/chatops-telegram.md

## [0.31.0] - 2026-05-16

### Features

- ChatOps 机器人 + RSS 上新通知子系统 (v0.31.0) ([#330](https://github.com/sunerpy/pt-tools/issues/330)) ([#330](https://github.com/sunerpy/pt-tools/pull/330))

* feat(events): 扩展事件总线添加 Payload 字段以支持结构化负载

      * feat(crypto): 添加 AES-GCM 加密与 bind code 生成器

      - 新增 internal/crypto/aes_gcm.go：AES-256-GCM 对称加密
       - Encrypt/Decrypt round-trip，防篡改检测
       - 支持环境变量 PT_TOOLS_SECRET_KEY（base64 32 字节）
       - 无 env 时自动生成 ~/.pt-tools/secret.key（0600 权限）

      - 新增 internal/chatops/bindcode.go：8 字符无歧义绑定码生成器
       - 字符集：23456789ABCDEFGHJKMNPQRSTUVWXYZ（31 字符，排除 0/O/1/l/I）
       - 使用 crypto/rand + rejection sampling（无模偏差）
       - 2^40 ≈ 10^12 熵，足以满足 5 分钟 TTL 场景

      - 全部单测 TDD 流程：RED → GREEN → REFACTOR
      - 测试覆盖：round-trip、篡改检测、secret 文件生成、长度、唯一性、字符集约束

      * feat(scheduler): 暴露 ListJobs() 公开方法供 ChatOps 查询

      - 新增 JobStatus 类型导出（SiteName、RSSName、Running、StartedAt）
      - 实现 Manager.ListJobs() 返回当前运行中的所有 jobs
      - 为 job 结构体添加 startedAt 字段记录启动时间
      - 单测覆盖空状态、单job、并发安全场景（-race）

      * feat(models): 新增 ChatOps 五张表(notification_conf 等)，支持 additive 迁移

      - 新增 NotificationConf / ChannelBinding / ActionAudit / BotToken / NotificationOutbox 5 个 GORM model
      - 每个 model 实现 TableName() 强制单数表名
      - ChannelBinding 复合索引 (notification_conf_id, channel_user_id)
      - ActionAudit 复合索引 (notification_conf_id, channel_user_id, created_at DESC)
      - NotificationOutbox 复合索引 (status, next_retry_at) 用于 outbox worker 扫描
      - AutoMigrate 列表追加 5 个新类型，不 bump CurrentSchemaVersion
      - 单测覆盖 AutoMigrate / TableName / RoundTrip / 三类索引存在性 / Outbox 四态

      * feat(events): 添加 ChatOps 类型化事件常量与 payload 结构体

      - 定义 11 个 EventType 常量（torrent.added/completed/failed、free.ending_soon、free.ended、disk.low、cleanup.triggered、site.login_expired、site.scraped_daily、notification.delivered、notification.failed）
      - 为每个事件提供对应的 typed payload struct，使用 snake_case JSON tag
      - 配合 T1 的 PublishWithPayload 使用，为 chatops/MCP 提供机器可读的事件 schema
      - 不修改任何现有事件常量与发布站点，纯追加

      * feat(web): 添加 bearer token 鉴权中间件支持 bot 与 MCP 调用

      * feat(app): 引入 Application Service 层骨架(torrent/notification/binding/audit/task/site)

      - 新增 internal/app 包，封装 6 个应用服务（T10-T14）：
       - TorrentService：基于 downloader.DownloaderManager 的种子分页/暂停/恢复/删除
       - NotificationService：notification_conf CRUD + Push（同步 5s 超时回退 outbox）
       - BindingService：bind_code 签发/消费/吊销 + max 3 active cap + 并发安全
       - AuditService：action_audit 写入 + 递归 redact 敏感字段 + 90d/500k 清理
       - TaskService：封装 scheduler.Manager.ListJobs（Start/Stop 待 T32 接线）
       - SiteService：基于 ConfigStore + UserInfoRepo 的站点列表与用户信息

      - 测试：38 个单测全绿（含 -race），覆盖加密落库/race/redact/分页/接口契约
      - 接口边界：通过 mock-friendly 接口（NotifyManager/JobLister/UserInfoSource 等）
       与底层 manager/store 解耦，便于上层 chatops 命令与 web API 编程对接

## [0.30.1] - 2026-05-14

### Bug Fixes

- **web**: 修正 favicon 全站刷新行为并增加已支持站点视图
  修复用户反馈的"只配置了 2 个站点但日志显示刷新全部 40+ 站点"的问题。

      后端：
      - web/api_favicon.go: refreshExpiredFavicons 改为只迭代 SiteSetting
       中已启用 (Enabled=true) 的站点，新增 loadEnabledSiteIDsLower 辅助
      - web/api_favicon.go: apiFavicon 单图标 GET 支持 ?nofetch=1 query，
       避免"已支持站点"页面对未启用站点触发外部抓取
      - web/api_favicon.go: apiFaviconList 同样按启用状态过滤
      - web/api_site.go: 新增 GET /api/sites/definitions handler 暴露
       SiteDefinitionRegistry 的精简 DTO（id/name/aka/schema/urls/
       faviconUrl/authMethod/hrEnabled/unavailable*）
      - web/server.go: 注册 /api/sites/definitions 路由

      前端：
      - views/SupportedSites.vue: 新增"已支持站点"页面，卡片网格 + 搜索 +
       按 Schema 筛选 + 不可用状态徽章；favicon 用 noFetch=true 避免
       对未启用站点发起后端抓取
      - components/SiteAvatar.vue: 新增 noFetch prop，对应后端 ?nofetch=1
      - router/index.ts: 新增 /supported-sites 路由
      - App.vue: 侧栏菜单"站点与RSS"下方新增"已支持站点"入口
      - views/UserInfoDashboard.vue: 站点统计卡片操作区新增"已支持站点" CTA
      - api/index.ts: 新增 SupportedSiteDefinition 类型 + sitesApi.listDefinitions()

## [0.30.0] - 2026-05-14

### Features

- **sites**: 新增 2 个 NexusPHP 站点适配
  新增站点（均为 NexusPHP + Cookie 鉴权）：

      - GTKPW (pt.gtkpw.xyz / pt.gtk.pw / pt.gtk.xyz / t.myaltbox.com) — Issue #323
      - NicePT (好趣, www.nicept.net, 繁体界面) — Issue #321

      每站包含完整定义 + fixture 测试（搜索 / 详情 / 用户信息 + 无密钥校验）：

      - GTKPW: 4 个镜像域名同时注册，标准简体 NexusPHP 选择器
      - NicePT: 繁体优先选择器（傳送 / 上傳量 / 下載量 / 等級 / 用戶ID / 加入日期）
       + 简体 fallback；HasHR 解析；基本資訊 / 基本信息 size 解析；带 H&R 标志

      浏览器扩展 KNOWN_SITES + pt-sites.ts 同步更新（新增 pt.gtk.xyz、t.myaltbox.com）。
      docs/sites.md 已适配站点数从 39 → 41，NexusPHP 系列从 35 → 37。

### Styling

- **changelog**: 应用 oxfmt 格式化

## [0.29.0] - 2026-05-14

### Dependencies (Frontend)

- **pnpm**: Bump oxfmt from 0.47.0 to 0.49.0 in /web/frontend ([#311](https://github.com/sunerpy/pt-tools/issues/311)) ([#311](https://github.com/sunerpy/pt-tools/pull/311))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.47.0 to 0.49.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.49.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.49.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vitest from 4.1.5 to 4.1.6 in /web/frontend ([#312](https://github.com/sunerpy/pt-tools/issues/312)) ([#312](https://github.com/sunerpy/pt-tools/pull/312))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.5 to 4.1.6. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.6/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.6
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue from 3.5.33 to 3.5.34 in /web/frontend ([#314](https://github.com/sunerpy/pt-tools/issues/314)) ([#314](https://github.com/sunerpy/pt-tools/pull/314))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.33 to 3.5.34. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.33...v3.5.34)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.34
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vite from 8.0.10 to 8.0.12 in /web/frontend ([#313](https://github.com/sunerpy/pt-tools/issues/313)) ([#313](https://github.com/sunerpy/pt-tools/pull/313))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.10 to 8.0.12. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.12/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.12
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump element-plus from 2.13.7 to 2.14.0 in /web/frontend ([#315](https://github.com/sunerpy/pt-tools/issues/315)) ([#315](https://github.com/sunerpy/pt-tools/pull/315))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.13.7 to 2.14.0. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.13.7...2.14.0)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.14.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxlint from 1.62.0 to 1.64.0 in /web/frontend ([#317](https://github.com/sunerpy/pt-tools/issues/317)) ([#317](https://github.com/sunerpy/pt-tools/pull/317))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.62.0 to 1.64.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.64.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.64.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/sys from 0.43.0 to 0.44.0 ([#309](https://github.com/sunerpy/pt-tools/issues/309)) ([#309](https://github.com/sunerpy/pt-tools/pull/309))
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.43.0 to 0.44.0. - [Commits](https://github.com/golang/sys/compare/v0.43.0...v0.44.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.44.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/text from 0.36.0 to 0.37.0 ([#310](https://github.com/sunerpy/pt-tools/issues/310)) ([#310](https://github.com/sunerpy/pt-tools/pull/310))
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.36.0 to 0.37.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.36.0...v0.37.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.37.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **sites**: 新增 3 个 NexusPHP 站点适配
  新增站点（均为 NexusPHP + Cookie 鉴权）：

      - DuckBoobee (鸭鸭, duckboobee.org) — Issue #319
      - LongPT (龙PT, longpt.org) — Issue #318
      - HDVideo (HD视频, hdvideo.top) — Issue #307

      每站包含完整定义 + fixture 测试（搜索 / 详情 / 用户信息 + 无密钥校验），
      浏览器扩展 KNOWN_SITES 同步更新（pt-sites.ts 域名已提前存在）。

      docs/sites.md 已适配站点数从 36 → 39，NexusPHP 系列从 32 → 35。

### Styling

- **changelog**: 应用 oxfmt 格式化

## [0.28.1] - 2026-05-10

### Bug Fixes

- **push**: 修复磁盘保护漏洞 - 推送前考虑种子大小、待下载累计与并发预留 (Issue #299) ([#304](https://github.com/sunerpy/pt-tools/issues/304)) ([#304](https://github.com/sunerpy/pt-tools/pull/304))

* fix(push): 修复磁盘保护漏洞 - 推送前考虑种子大小、待下载累计与并发预留 (Issue #299)

      根因诊断 —— 旧实现 freeGB < threshold 存在三个 race：
      1. 不扣除即将推送种子自身大小（连推 5 个 100GB 种子时各自看到相同 freeGB）
      2. qBit 默认 preallocate_all=false，新推送种子直到下载完成才反映在
       free_space_on_disk —— 多 RSS worker 并发推送基于过时数据通过检查
      3. GetClientFreeSpace 失败时 fail-open（"继续推送"）

      修复策略 = 三层减法 + 全局互斥锁：
       effective_free = client_free - in_flight_pending - pre_reserved
       gate = effective_free - thisTorrentSize >= threshold

      代码变更：
      - internal/disk_budget.go: 修复 Release 的 Add+CAS race（用 CompareAndSwap 循环
       保证不下溢）；新增 PushMutex() 全局互斥锁；新增 EffectiveFreeBytes 字节版本；
       Reset 用 GetSloggerSafe 避免单测 panic
      - internal/common.go: 推送前 PushMutex 上锁 → 查询 free + pending → 减 reserved
       → 减种子大小 → 比较阈值；通过则 Reserve；失败 Release；fail-closed 行为
      - internal/push.go: 同上同步策略；从 .torrent 元数据用 ComputeTorrentSize 推算
       种子内容大小
      - thirdpart/downloader/interface.go: Downloader 接口新增 GetIncompletePendingBytes；
       Torrent struct 新增 AmountLeft 字段
      - thirdpart/downloader/qbit/qbit_impl.go: 实现 GetIncompletePendingBytes 聚合
       10 种 active 状态的 amount_left；新增 ComputeTorrentSize 解析 .torrent 内容大小
      - thirdpart/downloader/transmission/transmission_impl.go: 实现同名方法聚合
       status ∈ {0,1,2,3,4} 的 leftUntilDone；GetAllTorrents 加 leftUntilDone 字段
      - mocks/downloader_mock.go + manager_test.go: 同步新接口方法

      测试覆盖（全部 race-free 通过）：
      - internal/disk_budget_test.go: 12 个测试覆盖 Reserve/Release/Reset/EffectiveFree
       / 全局单例 / PushMutex 串行化 / 高并发计数收敛 / RaceConditionGate 业务剧本
      - internal/disk_protect_test.go: 7 个测试覆盖
       RejectsWhenSizeExceedsEffectiveFree / AllowsWhenSizeFits /
       PendingDownloadsSubtracted / ReleaseOnPushFailure / FailClosedOnFreeSpaceError /
       PendingErrorTreatedAsZero / ConcurrentPushesSerializeAndReject
      - thirdpart/downloader/qbit/qbit_disk_protect_test.go: 8 个测试覆盖
       ComputeTorrentSize 单/多文件/空/非法 + GetIncompletePendingBytes 聚合规则

      * test(disk-protect): 修复 lint 问题（empty critical section + unnecessary conversions）

      - disk_budget_test.go: PushMutex 测试加占位以避免 SA2001 误判
      - disk_protect_test.go: 移除冗余的 int64() 转换（gb / free / pending 已是 int64）

## [0.28.0] - 2026-05-10

### Features

- **sites**: 新增 5 个 NexusPHP 站点适配 ([#303](https://github.com/sunerpy/pt-tools/issues/303)) ([#303](https://github.com/sunerpy/pt-tools/pull/303))

* feat(sites): 新增 5 个 NexusPHP 站点适配

      新增站点（均为 NexusPHP + Cookie 鉴权）：

      - CrabPT (蟹黄堡, crabpt.vip) — Issue #302
      - GameGamePT (GGPT, gamegamept.com) — Issue #301
      - Dubhe (天枢, dubhe.site) — Issue #300
      - PTCafe (咖啡, ptcafe.club) — Issue #296
      - CyanBug (大青虫, cyanbug.net) — Issue #295

      每站包含完整定义 + fixture 测试（搜索 / 详情 / 用户信息 + 无密钥校验），
      浏览器扩展 KNOWN_SITES 同步更新（pt-sites.ts 域名已提前存在）。

      docs/sites.md 已适配站点数从 31 → 36，NexusPHP 系列从 27 → 32。

      * chore(deps): 升级 Go 1.26.2 → 1.26.3 修复 stdlib 漏洞

      govulncheck 报告 Go 1.26.2 stdlib 4 个漏洞，1.26.3 已修复。

      - go.mod: go 1.26.2 → 1.26.3
      - Makefile: BUILD_IMAGE golang:1.26.2 → 1.26.3
      - Dockerfile: ARG BUILD_IMAGE 默认值同步

      CI go-security 在 1.26.2 下 fail（此为 v0.28.0-beta.1 之外的新发现），
      CHANGELOG 历史记录 (1.26.1→1.26.2 的迁移说明) 不动。

## [0.28.0-beta.1] - 2026-05-06

### Bug Fixes

- **qbit**: 兼容 qBittorrent v5.2.0+ 接口变更
  解决用户升级 qBit 到 5.2.0 后看到「下载器状态 204」的问题。qBit v5.2.0 的
  PR #21349 (https://github.com/qbittorrent/qBittorrent/pull/21349) 将大量
  无响应体的 endpoint 从 200 改为 204，且 /api/v2/torrents/add 改用新的
  JSON 响应格式（含 202 pending/409 duplicate 等新状态码），pt-tools 原有
  ~18 处 resp.StatusCode != http.StatusOK 严格检查会把 204 误判为失败。

      实现方案：版本探测 + 分支处理，完全兼容旧版 qBit (4.x/5.0/5.1)

      1) QbitClient 新增 appVersion/isV520Plus/versionMu 字段，登录成功后调
       /api/v2/app/version 探测版本，semver 比较 >=5.2.0 设置 isV520Plus。
       探测失败（网络错误/500/非法版本串）静默回退 legacy 模式，WARN 日志提示。

      2) AuthenticateWithContext 破解循环依赖：登录阶段版本未知，同时接受
       200 和 204。200 仅将 body == Fails. 视为凭证错误（容忍新版可能的空 body
       或非 Ok. 响应），204 直接当成功；认证成功后再做版本探测。401/403
       继续走 wrapStatusCodeError 原有映射。

      3) 新增 isSuccessStatus(code) helper：5.2.0+ 接受 2xx，旧版仅 200。
       替换所有非 Authenticate 路径的严格检查（20+ 处），保留 404 回退
       (pause/resume legacy 端点) 与 403 重新认证重试。

      4) AddTorrentEx / AddTorrentFileEx 新增 5.2.0+ 分支：
       - 200/202/204: 尝试解析新 JSON {success_count, pending_count,
       failure_count, added_torrent_ids}，解析失败回退 Ok./Fails. 字符串
       - 409 Conflict: 返回 Success=false，消息「种子已存在或添加失败」
       legacy 分支保持原有 200 + Ok. 字符串解析逻辑。

      5) parseQBitVersion(raw) 辅助函数，正则容错解析 v5.2.0/5.2.0/v5.2.0-rc1/
       qBittorrent v5.2.0 等格式。

      测试覆盖（新增 11 test + 11 sub-test，全部 PASS）：
      - TestAuthenticate_200LegacyOkBody/200FailsBody/204LoginSuccess/401InvalidCreds
      - TestDetectVersion_520Plus/Legacy/Fallback
      - TestParseQBitVersion (9 sub-cases)
      - TestIsSuccessStatus (2 sub-cases)
      - TestAddTorrentFileEx_202PendingJSON/409Duplicate

      验证：
      - go test ./... 21 个包全通过，qbit 包覆盖率 33.6%
      - make fmt + make lint-go 0 issues
      - 不变动：interface.go、transmission、http_doer.go、manager.go

      对旧版 qBit (4.x/5.0/5.1) 完全无副作用：版本探测识别为 legacy 时，
      isSuccessStatus 只接受 200，行为与修改前一致。对 qBit 5.2.0+ 用户，
      登录、pause/resume、add 等操作不再被 204 误判为失败。

### CI/CD

- 新增预发版发布工作流 (beta/rc/alpha)
  新增独立的预发版发布通道，支持在正式版之前发布 beta/rc/alpha 进行
  真实环境测试，测试通过后再合入正式版。

      变更内容：

      1. 新增 .github/workflows/release-prerelease.yml
       - 触发条件：push tag 匹配 v*-beta.N / v*-rc.N / v*-alpha.N
       - 触发时自动从 tag 中解析 channel（beta/rc/alpha）
       - 构建跨平台二进制 (linux/windows × amd64/arm64)
       - 构建 Docker 镜像并推送 :<version> + :<channel>（不动 :latest）
       - 发布 GitHub Release 带 prerelease=true 标志
       - 打包浏览器扩展 zip 一并发布
       - Release notes 头部警示「不建议生产环境使用」

      2. 修改 .github/workflows/release-assets.yml
       - tag 过滤器从 v* 收窄为 v[0-9]+.[0-9]+.[0-9]+
       - 防止预发版误触发两个 workflow 重复发布
       - 与 release-prerelease.yml 正则完全互斥

      3. 新增 make build-prerelease-docker TAG=... CHANNEL=... target
       - 与 build-remote-docker 的区别：不打 :latest，改打 :<channel>
       - 参数校验：TAG/CHANNEL 缺失时给出用法提示并 exit 1

      4. 修复 web/server.go 函数间缺失空行（gofumpt 历史遗留格式问题）

      使用方法：
       git tag v0.28.0-beta.1 <commit>
       git push origin v0.28.0-beta.1
       # 自动触发 release-prerelease.yml，发布预发版
       # 用户可通过 docker pull sunerpy/pt-tools:beta 测试
       # 测试通过后，走现有 release-please PR 发正式版 v0.28.0

      防呆设计：
      - 两个 workflow 的 tag 正则严格互斥
      - Makefile 参数校验防止误调用
      - channel 解析失败时 workflow 立即 exit 1

      验证：
      - YAML 语法合法
      - Tag 正则覆盖测试：v0.28.0-beta.1/rc.2/alpha.5 通过，v0.28.0 和 v1.2.3-dev 拒绝
      - Makefile dry-run 只打 :<version> + :<channel> 两个 tag，无 :latest
      - make fmt + make lint-go 0 issues

### Dependencies (Frontend)

- **pnpm**: Bump @vueuse/core from 14.2.1 to 14.3.0 in /web/frontend ([#286](https://github.com/sunerpy/pt-tools/issues/286)) ([#286](https://github.com/sunerpy/pt-tools/pull/286))
  Bumps [@vueuse/core](https://github.com/vueuse/vueuse/tree/HEAD/packages/core) from 14.2.1 to 14.3.0. - [Release notes](https://github.com/vueuse/vueuse/releases) - [Commits](https://github.com/vueuse/vueuse/commits/v14.3.0/packages/core)

      ---
      updated-dependencies:
      - dependency-name: "@vueuse/core"
       dependency-version: 14.3.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-tsc from 3.2.7 to 3.2.8 in /web/frontend ([#289](https://github.com/sunerpy/pt-tools/issues/289)) ([#289](https://github.com/sunerpy/pt-tools/pull/289))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.2.7 to 3.2.8. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.2.8/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.2.8
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump dompurify from 3.4.1 to 3.4.2 in /web/frontend ([#287](https://github.com/sunerpy/pt-tools/issues/287)) ([#287](https://github.com/sunerpy/pt-tools/pull/287))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.1 to 3.4.2. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.1...3.4.2)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump go.uber.org/zap from 1.27.1 to 1.28.0 ([#285](https://github.com/sunerpy/pt-tools/issues/285)) ([#285](https://github.com/sunerpy/pt-tools/pull/285))
  Bumps [go.uber.org/zap](https://github.com/uber-go/zap) from 1.27.1 to 1.28.0. - [Release notes](https://github.com/uber-go/zap/releases) - [Changelog](https://github.com/uber-go/zap/blob/master/CHANGELOG.md) - [Commits](https://github.com/uber-go/zap/compare/v1.27.1...v1.28.0)

      ---
      updated-dependencies:
      - dependency-name: go.uber.org/zap
       dependency-version: 1.28.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **version**: 预发版识别与 UI 突出显示
  用户在版本更新检测和自升级流程中需要直观区分预发版（beta/rc/alpha）与
  正式版，并在升级到预发版前给出明确警示，避免误升级到测试版本。

      实现方案：后端识别 + 前端 delta-ui 风格的多维度视觉差异化。

      后端变更 (version/checker.go + web/api_version.go):

      1) ReleaseInfo DTO 新增 Prerelease / PrereleaseLabel 字段，透传 GitHub API
       的 prerelease 标记和从 tag 解析出的通道名 (beta/rc/alpha)。
      2) 新增 extractPrereleaseLabel 辅助：从 semver 预发版段解析通道名，
       白名单只认 beta/rc/alpha 三类，dev/snapshot 等非标准标签返回空。
      3) filterNewReleases 增加 includePrerelease 参数：默认 false 保持向后
       兼容；双重信号识别预发版 (r.Prerelease || tag 后缀)，防止发版时
       漏勾 GitHub prerelease 勾选导致的漏判。
      4) CheckOptions 增加 IncludePrerelease；缓存 key 同时考虑此字段，
       避免用户切换开关时拿到过期缓存。
      5) /api/version/check 接受新查询参数 include_prerelease=true。

      前端变更 (Vue 3 + Element Plus):

      1) TS 类型 ReleaseInfo 同步添加 prerelease / prerelease_label 字段；
       versionApi.checkUpdate 接受 includePrerelease 选项。
      2) Pinia store 新增 showPrerelease 开关 (localStorage 持久化) +
       hasPrereleaseUpdate / onlyPrereleaseUpdates computed + setShowPrerelease
       action (切换后自动强制刷新)。
      3) VersionChecker.vue 多维度视觉差异化：
       - 右上角按钮：仅预发版更新时按钮色改为 warning，红点改用 danger 色
       - 弹层顶部新增「含预发版」开关 + 悬浮帮助提示
       - 更新列表头部 tag 区分「仅发现预发版」/「发现新版本（含预发版）」/「发现新版本」
       - 存在预发版时显示 el-alert 警示「非必要请等待正式版」
       - 预发版卡片整体用 warning 色边框/背景 + 顶部 3px 渐变条
       - 版本号徽章在预发版使用 warning 色
       - 版本号旁新增大写通道徽章 BETA/RC/ALPHA
       - 升级按钮对预发版文案改为「升级到预发版」并使用 warning 色
       - 点击预发版升级先弹 ElMessageBox 确认对话框，文案强调测试风险
      4) 样式参考 delta-ui 设计语言：pill 徽章、柔和层叠阴影、color-mix 混色、
       顶部渐变强调条，保持与现有 pt-tools 设计 token (pt-color-warning) 一致。

      测试覆盖 (5 个新增用例全部通过):
      - TestFilterNewReleases_IncludePrerelease: 开关语义 + 字段填充 + 排序
      - TestFilterNewReleases_TagSuffixDetection: 漏勾 prerelease 时的 tag 后缀识别
      - TestExtractPrereleaseLabel: 9 个输入覆盖白名单 + 大小写 + dot 分段

### Styling

- 应用 gofumpt v0.10.0 列对齐格式化
  CI 执行 go install mvdan.cc/gofumpt@latest 拉到 v0.10.0，而本地之前是 v0.9.2，
  新版会对相邻的单行方法签名做列对齐。整理 17 个文件的格式差异。

      仅格式变动，无逻辑改动。

## [0.27.0] - 2026-05-02

### Features

- **site**: 新增 Farmm (pt.0ff.cc) 站点适配
  实现 Issue #279 站点请求。Farmm 是 CHD/scenetorrents 模板衍生的 NexusPHP
  站点，需处理两个非标准结构：

      1. 详情页 size 内联于「基本信息」行
       标准 NexusPHP 详情页有独立的 td.rowhead:contains("大小") 行，此站点将
       size 与类型/地区/分辨率等字段全部塞进「基本信息」cell 内，用 <b> 标签
       分隔。SizeRegex 从该 cell 文本中抽取数值与单位。

      2. 用户详情页「传输」行 HDSky 风格
       分享率/上传量/下载量三个字段打包在同一 td.rowfollow 中。选择器用正则
       提取每个字段，关键点：用 (?:^|[^实]) 前缀锚定 上传量，避免误匹配
       实际上传量（此坑在 hdsky.go 也有同样处理）。

      其他字段：
      - 9 列搜索表格（无隐藏列），td:nth-child(1..9) 分别对应类型/标题/评论数/
       时间/大小/种子数/下载数/完成数/发布者
      - 详情页 discount 在 h1#top 的 font.free/twoupfree/halfdown 结构内，
       无 domTT tooltip 所以无法获取 end_time
      - 此站点无 H&R 标记（列表页和详情页均无 hitandrun/hit_run.gif）
      - 浏览器扩展域名 pt.0ff.cc 已在 pt-sites.ts（无需修改）
      - constants.ts KNOWN_SITES 新增 pt0ffcc 条目
      - docs/sites.md 已适配站点从 30 增至 31（NexusPHP 系列 27 个）

      测试（全部通过）：
      - Search: 2 行 fixture，验证 id/title/discount/seeders/leechers/snatched
      - Detail: FREE discount、9.07 GB size、noHR
      - UserInfo: IndexPage（登录用户 info_block 的 seeding/leeching）+
       UserdetailsPage（被查看用户的 name/level）+ 4 个 regex 驱动字段
       必定非空（防止 上传量/实际上传量 混淆）
      - 全量回归: go test ./... 21 个包全通过，make lint 0 issues，
       vue-tsc 0 errors，extension 一致性检查通过 (31 个站点)

## [0.26.1] - 2026-05-02

### Bug Fixes

- **ci**: 修复站点请求 Issue 附件检查遗漏 comment 场景

## [0.26.0] - 2026-04-30

### Features

- **downloader**: 支持按站点配置种子上传/下载限速
  实现 issue #276：为每个 PT 站点配置独立的种子上传和下载速度限制，
  推送种子到下载器时自动应用。

      设计：
      - 上传和下载限速完全对称（用户可以分别配置或只配一项）
      - qBittorrent: 在 /api/v2/torrents/add 时通过 upLimit/dlLimit 原子设置
       （qBit 4.1+ 原生支持）
      - Transmission: torrent-add 不支持 limit 字段，实现 add-paused →
       torrent-set → torrent-start 的 3 步流程；若用户原本要求 paused
       则跳过最后一步
      - 全局 DownloadSpeedLimit 不受影响（它是 pt-tools 内部计算 "能否在免费期
       内下完" 的参数，与本次 per-torrent 限速语义正交）

      实现：
      - models.SiteSetting + SiteConfig: 新增 UploadLimitKBs + DownloadLimitKBs 字段
      - downloader.AddTorrentOptions:
       * 新增 UploadSpeedLimitKBs + DownloadSpeedLimitKBs（KB/s，更细粒度）
       * 原 UploadSpeedLimitMB 标记为 Deprecated 但保留向后兼容
       * 新增 EffectiveUploadLimitBytes() / EffectiveDownloadLimitBytes() 辅助方法
       统一返回 bytes/s，KBs 字段优先于 MB
      - qbit.AddTorrentFileEx: 改用 EffectiveXxxLimitBytes，同时支持 upLimit 和 dlLimit
      - transmission.AddTorrentFileEx: 限速时自动 paused → set → start
      - internal/push.go: 新增 applySiteSpeedLimits() 从 SiteSetting 查询并填入 opts
      - core/config_store.go: 三处 SiteConfig 构造 + UpsertSiteWithRSS 持久化新字段
      - web/server.go: SiteConfigResponse 新增两个字段
      - 前端: SiteConfig 类型 + SiteDetail.vue 新增两个 el-input-number

      测试（全部通过，覆盖所有关键场景）：
      - thirdpart/downloader/speed_limit_test.go (2 testcase)：
       * EffectiveUploadLimitBytes 优先级链（KBs > MB）+ 单位换算
       * EffectiveDownloadLimitBytes 单位换算
      - thirdpart/downloader/qbit/qbit_speed_limit_test.go (8 testcase)：
       * UploadLimitKBs / DownloadLimitKBs / 双限速同时设置
       * 零值不发字段（向后兼容）
       * 负值忽略
       * 遗留 MB 字段向后兼容
       * KBs 优先于 MB
       * 其他字段不受影响（回归守卫）
      - thirdpart/downloader/transmission/transmission_speed_limit_test.go (8 testcase)：
       * 无限速：单次 torrent-add 调用
       * AutoStart + 限速：完整 add→set→start 三步链路 + 正确 KB/s 单位
       * 用户明确要求 paused：不调用 torrent-start
       * 下载限速 / 双限速 / MB 字段兼容 / 调用顺序 / 负值
      - internal/push_speed_limit_test.go (7 testcase)：
       * 站点配置正确读取并传递
       * 零值站点正确传递
       * 未知站点 / 空 siteID / nil opts / nil DB 全部安全 no-op
       * 站点配置更新立即生效（无缓存）

      全量测试：go test ./... 21 个包全通过，lint 0 warnings，vue-tsc 0 errors。

      兼容性：GORM AutoMigrate 自动添加新列，所有新字段零值默认，升级后旧
      行为不变；遗留 UploadSpeedLimitMB 字段继续生效。

## [0.25.1] - 2026-04-29

### Bug Fixes

- **filter**: 修复关联过滤规则后仍自动下载非匹配免费种子的问题
  用户反馈："虽然设置了过滤规则，但实际上还是只要免费的就下载，感觉还是 free 和
  filter 是 or 的关系，不是 and 的关系"。

      根因：auto_free 模式下，即使 RSS 关联了过滤规则，若种子未匹配规则，仍会走免费通道
      兜底下载。此 OR 语义违反"设置过滤规则 = 精准下载"的用户直觉。

      修复（Plan A 智能模式语义）：
      - auto_free + RSS 关联了规则 → 免费通道自动关闭，仅下载匹配规则的种子（精准模式）
      - auto_free + RSS 无关联规则 → 免费通道开启，自动下载免费种子（保留 v0.25 行为）
      - filter_only / free_only → 保持原语义不变

      实现：
      - filter.Service 新增 hasAssociatedRules 内部方法，判断 RSS 是否关联任何规则
      - Decide 决策树新增"免费通道门控"：有规则时禁用免费通道兜底
      - buildDecisionReason 增加 hasRules 参数，跳过原因说明为 RSS 关联规则的精准模式
      - evaluateTestDecision（规则测试 UI）同步新语义，测试中总是视为"有规则"

      测试：
      - 新增 TestDecide_PlanA_UserReportedBug 永久回归守卫，确保问题不再出现
      - 新增 TestDecide_AutoFreeMode_NoRules_KeepsFreeChannel 守护无规则的旧行为
      - 更新 TestDecide_AutoFreeMode_CombinedChannels 预期：非匹配免费 → 拒绝
      - 重命名 *_FallsBackToFreeChannel 为 *_RejectsUnderPlanA，反映新预期

      UI 更新：
      - 过滤规则页警告条：明确"关联规则 = 精准下载，不再附带自动下免费"
      - 全局设置：auto_free 更名为"智能模式"，增加 v0.26.0 行为变更提示
      - 站点详情 RSS 编辑：下载模式标签同步更新并解释智能模式行为

## [0.25.0] - 2026-04-29

### Features

- **filter**: 新增 FilterMode 与过滤规则大小约束，修复全局大小被绕过问题
  修复全局 TorrentSizeGB 被过滤规则绕过的 bug：过去 shouldDownload = filter || free 是 OR 逻辑，
  只要规则命中就会绕过全局大小限制。现在全局大小是所有通道的硬上限。

      - FilterRule 新增 MinSizeGB/MaxSizeGB 字段，规则可进一步收紧大小范围（不能突破全局上限）
      - 新增 FilterMode (auto_free/filter_only/free_only)，支持 3 种下载策略：
       * auto_free（默认）: 免费通道 + 过滤规则通道，兼容旧行为
       * filter_only: 仅匹配过滤规则的种子才下载
       * free_only: 仅免费种子自动下载，忽略过滤规则
      - FilterMode 支持 RSS 级别覆盖全局默认（GetEffectiveFilterMode 实现 RSS > Global > Default 优先级）
      - filter.Service 新增 Decide/DecideWithoutRules 方法，统一决策树：
       全局大小硬上限 → 过滤规则通道 → 免费通道
      - internal/common.go 两条 RSS 工作路径（Unified + legacy）统一改用 Decide
      - 规则测试 UI 新增完整决策模拟：种子大小/免费状态/全局上限/模式，输出 决策结果/原因/下载通道
      - 全局设置增加"默认下载模式"单选组
      - RSS 订阅编辑增加"下载模式"选择器（空值=跟随全局）
      - 新增测试 internal/filter/decide_test.go 覆盖 30+ 场景（含 bug 回归守卫）
      - 新增测试 models/filter_rule_size_test.go 覆盖 MatchesSize 边界和 FilterMode 优先级
      - TorrentMetadata 接口新增 GetSizeBytes 方法供 Decide 获取种子大小

## [0.24.0] - 2026-04-29

### Features

- **site**: 新增 OpenCD 和 PTT 站点适配
- 新增 site/v2/definitions/opencd.go 适配 open.cd (繁体 NexusPHP) * 使用 div.title + td.rowtitle 替代标准 h1 + td.rowhead * 支持 plugin_details.php 链接格式 * 完整 UserInfo / Search / DetailParser 配置 + fixture 测试 - 新增 site/v2/definitions/pttime.go 适配 www.pttime.org (PTT-NP 分支) * 处理 font.promotion 替代 img.pro_* 的非标准折扣标记 * span.category 替代 img[alt] 的分类标记 * 处理 info_block 隐藏列的 nth-child 索引偏移 * 处理 "上传:" / "下载:" 无 "量" 后缀的 userinfo 标签 * 完整 fixture 测试覆盖 Search/Detail/UserInfo - 浏览器扩展 constants.ts 注册 opencd 和 pttime 至 KNOWN_SITES - docs/sites.md 更新适配站点列表至 30 个 - Closes #233 #250

## [0.23.0] - 2026-04-29

### Dependencies (Frontend)

- **pnpm**: Bump oxfmt from 0.43.0 to 0.45.0 in /web/frontend ([#243](https://github.com/sunerpy/pt-tools/issues/243)) ([#243](https://github.com/sunerpy/pt-tools/pull/243))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.43.0 to 0.45.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.45.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.45.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue from 3.5.31 to 3.5.32 in /web/frontend ([#244](https://github.com/sunerpy/pt-tools/issues/244)) ([#244](https://github.com/sunerpy/pt-tools/pull/244))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.31 to 3.5.32. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.31...v3.5.32)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.32
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vite from 8.0.5 to 8.0.8 in /web/frontend ([#245](https://github.com/sunerpy/pt-tools/issues/245)) ([#245](https://github.com/sunerpy/pt-tools/pull/245))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.5 to 8.0.8. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.8/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.8
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @vitejs/plugin-vue from 6.0.5 to 6.0.6 in /web/frontend ([#246](https://github.com/sunerpy/pt-tools/issues/246)) ([#246](https://github.com/sunerpy/pt-tools/pull/246))
  Bumps [@vitejs/plugin-vue](https://github.com/vitejs/vite-plugin-vue/tree/HEAD/packages/plugin-vue) from 6.0.5 to 6.0.6. - [Release notes](https://github.com/vitejs/vite-plugin-vue/releases) - [Changelog](https://github.com/vitejs/vite-plugin-vue/blob/main/packages/plugin-vue/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite-plugin-vue/commits/plugin-vue@6.0.6/packages/plugin-vue)

      ---
      updated-dependencies:
      - dependency-name: "@vitejs/plugin-vue"
       dependency-version: 6.0.6
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump element-plus from 2.13.6 to 2.13.7 in /web/frontend ([#247](https://github.com/sunerpy/pt-tools/issues/247)) ([#247](https://github.com/sunerpy/pt-tools/pull/247))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.13.6 to 2.13.7. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.13.6...2.13.7)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.13.7
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.58.0 to 1.60.0 in /web/frontend ([#248](https://github.com/sunerpy/pt-tools/issues/248)) ([#248](https://github.com/sunerpy/pt-tools/pull/248))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.58.0 to 1.60.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.60.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.60.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @types/node from 25.5.2 to 25.6.0 in /web/frontend ([#249](https://github.com/sunerpy/pt-tools/issues/249)) ([#249](https://github.com/sunerpy/pt-tools/pull/249))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.5.2 to 25.6.0. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.6.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump typescript from 6.0.2 to 6.0.3 in /web/frontend ([#251](https://github.com/sunerpy/pt-tools/issues/251)) ([#251](https://github.com/sunerpy/pt-tools/pull/251))
  Bumps [typescript](https://github.com/microsoft/TypeScript) from 6.0.2 to 6.0.3. - [Release notes](https://github.com/microsoft/TypeScript/releases) - [Commits](https://github.com/microsoft/TypeScript/compare/v6.0.2...v6.0.3)

      ---
      updated-dependencies:
      - dependency-name: typescript
       dependency-version: 6.0.3
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.60.0 to 1.61.0 in /web/frontend ([#253](https://github.com/sunerpy/pt-tools/issues/253)) ([#253](https://github.com/sunerpy/pt-tools/pull/253))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.60.0 to 1.61.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.61.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.61.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump dompurify from 3.3.3 to 3.4.0 in /web/frontend ([#256](https://github.com/sunerpy/pt-tools/issues/256)) ([#256](https://github.com/sunerpy/pt-tools/pull/256))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.3.3 to 3.4.0. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.3.3...3.4.0)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vitest from 4.1.2 to 4.1.4 in /web/frontend ([#257](https://github.com/sunerpy/pt-tools/issues/257)) ([#257](https://github.com/sunerpy/pt-tools/pull/257))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.2 to 4.1.4. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.4/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.4
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-tsc from 3.2.6 to 3.2.7 in /web/frontend ([#254](https://github.com/sunerpy/pt-tools/issues/254)) ([#254](https://github.com/sunerpy/pt-tools/pull/254))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.2.6 to 3.2.7. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.2.7/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.2.7
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vite from 8.0.8 to 8.0.9 in /web/frontend ([#252](https://github.com/sunerpy/pt-tools/issues/252)) ([#252](https://github.com/sunerpy/pt-tools/pull/252))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.8 to 8.0.9. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.9/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.9
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.45.0 to 0.46.0 in /web/frontend ([#255](https://github.com/sunerpy/pt-tools/issues/255)) ([#255](https://github.com/sunerpy/pt-tools/pull/255))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.45.0 to 0.46.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.46.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.46.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxlint from 1.61.0 to 1.62.0 in /web/frontend ([#261](https://github.com/sunerpy/pt-tools/issues/261)) ([#261](https://github.com/sunerpy/pt-tools/pull/261))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.61.0 to 1.62.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.62.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.62.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump dompurify from 3.4.0 to 3.4.1 in /web/frontend ([#262](https://github.com/sunerpy/pt-tools/issues/262)) ([#262](https://github.com/sunerpy/pt-tools/pull/262))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.4.0 to 3.4.1. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.4.0...3.4.1)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.4.1
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue from 3.5.32 to 3.5.33 in /web/frontend ([#264](https://github.com/sunerpy/pt-tools/issues/264)) ([#264](https://github.com/sunerpy/pt-tools/pull/264))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.32 to 3.5.33. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.32...v3.5.33)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.33
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vitest from 4.1.4 to 4.1.5 in /web/frontend ([#266](https://github.com/sunerpy/pt-tools/issues/266)) ([#266](https://github.com/sunerpy/pt-tools/pull/266))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.4 to 4.1.5. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.5/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.5
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.46.0 to 0.47.0 in /web/frontend ([#263](https://github.com/sunerpy/pt-tools/issues/263)) ([#263](https://github.com/sunerpy/pt-tools/pull/263))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.46.0 to 0.47.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.47.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.47.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-router from 5.0.4 to 5.0.6 in /web/frontend ([#265](https://github.com/sunerpy/pt-tools/issues/265)) ([#265](https://github.com/sunerpy/pt-tools/pull/265))
  Bumps [vue-router](https://github.com/vuejs/router) from 5.0.4 to 5.0.6. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v5.0.4...v5.0.6)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.0.6
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vite from 8.0.9 to 8.0.10 in /web/frontend ([#267](https://github.com/sunerpy/pt-tools/issues/267)) ([#267](https://github.com/sunerpy/pt-tools/pull/267))
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 8.0.9 to 8.0.10. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.10/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.10
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/text from 0.35.0 to 0.36.0 ([#241](https://github.com/sunerpy/pt-tools/issues/241)) ([#241](https://github.com/sunerpy/pt-tools/pull/241))
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.35.0 to 0.36.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.35.0...v0.36.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.36.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/sys from 0.42.0 to 0.43.0 ([#242](https://github.com/sunerpy/pt-tools/issues/242)) ([#242](https://github.com/sunerpy/pt-tools/pull/242))
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.42.0 to 0.43.0. - [Commits](https://github.com/golang/sys/compare/v0.42.0...v0.43.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.43.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **scheduler**: 新增做种竞争度监控功能
- 新增 PeerRatioMonitor 监控做种中种子的 S/L 比值 - 通过 Tracker API 获取 Swarm 级别的做种/下载用户数 - 超过阈值时自动暂停或删除（可配置），避免无效做种占用资源 - 仅管理 DB 内已追踪的种子，遵循 scope isolation 原则 - cleanup_monitor 增加互斥检查，避免对已暂停种子重复处理 - TorrentInfo 新增 seeders/leechers 字段持久化 Tracker 数据 - AutoCleanup 前端新增配置卡片：启用开关、S/L 阈值、检查间隔、删除/暂停模式 - 更新 docs/sites.md 已适配站点列表至 28 个

## [0.22.4] - 2026-04-11

### Bug Fixes

- **ci**: 修复 stale issue 自动关闭缺少7天宽限期和用户回复检测
- 关闭前检查 stale-close 警告是否已过 CLOSE_GRACE_DAYS(7天) - 警告发出后如有非 Bot 用户回复则跳过关闭
- **api**: 修复下载器目录接口返回格式与前端不匹配
- all-directories 接口返回数组而非映射导致前端无法按下载器ID索引目录 - 改为返回 map[downloaderID][]DownloaderDirectoryResponse - 修复所有站点推送种子和RSS订阅配置时选择不了下载目录的问题

## [0.22.3] - 2026-04-08

### Bug Fixes

- **build**: 同步 Makefile Go 镜像版本至 1.26.2
- Makefile BUILD_IMAGE 从 golang:1.26.1 升级至 golang:1.26.2 - 此为 Docker 构建失败的根因：Makefile 通过 --build-arg 覆盖了 Dockerfile 的默认值

## [0.22.2] - 2026-04-08

### Bug Fixes

- **docker**: 同步 Dockerfile Go 版本至 1.26.2
- BUILD_IMAGE 从 golang:1.26.1 升级至 golang:1.26.2 - 与 go.mod 版本保持一致，修复 Docker 构建失败

### CI/CD

- Bump actions/upload-artifact from 6 to 7 ([#144](https://github.com/sunerpy/pt-tools/issues/144)) ([#144](https://github.com/sunerpy/pt-tools/pull/144))
  Bumps [actions/upload-artifact](https://github.com/actions/upload-artifact) from 6 to 7. - [Release notes](https://github.com/actions/upload-artifact/releases) - [Commits](https://github.com/actions/upload-artifact/compare/v6...v7)

      ---
      updated-dependencies:
      - dependency-name: actions/upload-artifact
       dependency-version: '7'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/github-script from 7 to 8 ([#142](https://github.com/sunerpy/pt-tools/issues/142)) ([#142](https://github.com/sunerpy/pt-tools/pull/142))
  Bumps [actions/github-script](https://github.com/actions/github-script) from 7 to 8. - [Release notes](https://github.com/actions/github-script/releases) - [Commits](https://github.com/actions/github-script/compare/v7...v8)

      ---
      updated-dependencies:
      - dependency-name: actions/github-script
       dependency-version: '8'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

## [0.22.1] - 2026-04-08

### Bug Fixes

- **deps**: 升级 Go 至 1.26.2 修复 crypto/x509 漏洞 (GO-2026-4947)
- go.mod 升级 1.26.1 → 1.26.2 - 恢复 ci.yml 中 govulncheck 的阻断逻辑

### CI/CD

- Bump actions/download-artifact from 7 to 8
  Bumps [actions/download-artifact](https://github.com/actions/download-artifact) from 7 to 8. - [Release notes](https://github.com/actions/download-artifact/releases) - [Commits](https://github.com/actions/download-artifact/compare/v7...v8)

      ---
      updated-dependencies:
      - dependency-name: actions/download-artifact
       dependency-version: '8'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- **security**: Govulncheck 使用 stable 版本 Go 运行
- go-security job 从 go-version-file 切换为 go-version: stable - 确保 govulncheck 始终使用最新 patch 版修复标准库漏洞
- **security**: 将 govulncheck 降级为非阻断警告
- 标准库 crypto/x509 漏洞 (GO-2026-4947) 需等待 Go 1.26.2 修复 - govulncheck 设为 continue-on-error 避免阻断 CI - ci-success 中 go-security 失败改为 warning 而非 hard fail

### Dependencies (Frontend)

- **pnpm**: Bump vite from 7.3.1 to 8.0.5 in /web/frontend
  Bumps [vite](https://github.com/vitejs/vite/tree/HEAD/packages/vite) from 7.3.1 to 8.0.5. - [Release notes](https://github.com/vitejs/vite/releases) - [Changelog](https://github.com/vitejs/vite/blob/main/packages/vite/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite/commits/v8.0.5/packages/vite)

      ---
      updated-dependencies:
      - dependency-name: vite
       dependency-version: 8.0.5
       dependency-type: direct:development
       update-type: version-update:semver-major
      ...

- **pnpm**: 升级 typescript 至 6.0.2 并适配废弃选项
- 升级 typescript 5.9.3 → 6.0.2 - tsconfig.app.json 增加 ignoreDeprecations: "6.0" 适配 baseUrl 废弃警告

## [0.22.0] - 2026-04-07

### CI/CD

- **workflow**: 增加新站点请求缺失附件自动关闭工作流
- 每日扫描未上传 ZIP 附件的站点请求 Issue - 提醒超过 14 天未补充附件时发送 7 天倒计时警告 - 警告后仍无附件则自动关闭并标记 stale-closed

### Dependencies (Frontend)

- **pnpm**: Bump @vitejs/plugin-vue from 6.0.4 to 6.0.5 in /web/frontend ([#185](https://github.com/sunerpy/pt-tools/issues/185)) ([#185](https://github.com/sunerpy/pt-tools/pull/185))
  Bumps [@vitejs/plugin-vue](https://github.com/vitejs/vite-plugin-vue/tree/HEAD/packages/plugin-vue) from 6.0.4 to 6.0.5. - [Release notes](https://github.com/vitejs/vite-plugin-vue/releases) - [Changelog](https://github.com/vitejs/vite-plugin-vue/blob/main/packages/plugin-vue/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite-plugin-vue/commits/plugin-vue@6.0.5/packages/plugin-vue)

      ---
      updated-dependencies:
      - dependency-name: "@vitejs/plugin-vue"
       dependency-version: 6.0.5
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.36.0 to 0.41.0 in /web/frontend ([#188](https://github.com/sunerpy/pt-tools/issues/188)) ([#188](https://github.com/sunerpy/pt-tools/pull/188))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.36.0 to 0.41.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.41.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.41.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump dompurify from 3.3.2 to 3.3.3 in /web/frontend ([#189](https://github.com/sunerpy/pt-tools/issues/189)) ([#189](https://github.com/sunerpy/pt-tools/pull/189))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.3.2 to 3.3.3. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.3.2...3.3.3)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.3.3
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @types/node from 25.4.0 to 25.5.0 in /web/frontend ([#187](https://github.com/sunerpy/pt-tools/issues/187)) ([#187](https://github.com/sunerpy/pt-tools/pull/187))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.4.0 to 25.5.0. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.5.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vitest from 4.0.18 to 4.1.0 in /web/frontend ([#190](https://github.com/sunerpy/pt-tools/issues/190)) ([#190](https://github.com/sunerpy/pt-tools/pull/190))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.0.18 to 4.1.0. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.0/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump sass from 1.97.3 to 1.98.0 in /web/frontend ([#191](https://github.com/sunerpy/pt-tools/issues/191)) ([#191](https://github.com/sunerpy/pt-tools/pull/191))
  Bumps [sass](https://github.com/sass/dart-sass) from 1.97.3 to 1.98.0. - [Release notes](https://github.com/sass/dart-sass/releases) - [Changelog](https://github.com/sass/dart-sass/blob/main/CHANGELOG.md) - [Commits](https://github.com/sass/dart-sass/compare/1.97.3...1.98.0)

      ---
      updated-dependencies:
      - dependency-name: sass
       dependency-version: 1.98.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxlint from 1.51.0 to 1.56.0 in /web/frontend ([#192](https://github.com/sunerpy/pt-tools/issues/192)) ([#192](https://github.com/sunerpy/pt-tools/pull/192))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.51.0 to 1.56.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.56.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.56.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump element-plus from 2.13.5 to 2.13.6 in /web/frontend ([#198](https://github.com/sunerpy/pt-tools/issues/198)) ([#198](https://github.com/sunerpy/pt-tools/pull/198))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.13.5 to 2.13.6. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.13.5...2.13.6)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.13.6
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vitest from 4.1.0 to 4.1.1 in /web/frontend ([#200](https://github.com/sunerpy/pt-tools/issues/200)) ([#200](https://github.com/sunerpy/pt-tools/pull/200))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.0 to 4.1.1. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.1/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.1
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-router from 5.0.3 to 5.0.4 in /web/frontend ([#201](https://github.com/sunerpy/pt-tools/issues/201)) ([#201](https://github.com/sunerpy/pt-tools/pull/201))
  Bumps [vue-router](https://github.com/vuejs/router) from 5.0.3 to 5.0.4. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v5.0.3...v5.0.4)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.0.4
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump marked from 17.0.4 to 17.0.5 in /web/frontend ([#202](https://github.com/sunerpy/pt-tools/issues/202)) ([#202](https://github.com/sunerpy/pt-tools/pull/202))
  Bumps [marked](https://github.com/markedjs/marked) from 17.0.4 to 17.0.5. - [Release notes](https://github.com/markedjs/marked/releases) - [Commits](https://github.com/markedjs/marked/compare/v17.0.4...v17.0.5)

      ---
      updated-dependencies:
      - dependency-name: marked
       dependency-version: 17.0.5
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-tsc from 3.2.5 to 3.2.6 in /web/frontend ([#203](https://github.com/sunerpy/pt-tools/issues/203)) ([#203](https://github.com/sunerpy/pt-tools/pull/203))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.2.5 to 3.2.6. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.2.6/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.2.6
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.56.0 to 1.57.0 in /web/frontend ([#208](https://github.com/sunerpy/pt-tools/issues/208)) ([#208](https://github.com/sunerpy/pt-tools/pull/208))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.56.0 to 1.57.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.57.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.57.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @vue/tsconfig from 0.9.0 to 0.9.1 in /web/frontend ([#213](https://github.com/sunerpy/pt-tools/issues/213)) ([#213](https://github.com/sunerpy/pt-tools/pull/213))
  Bumps [@vue/tsconfig](https://github.com/vuejs/tsconfig) from 0.9.0 to 0.9.1. - [Release notes](https://github.com/vuejs/tsconfig/releases) - [Commits](https://github.com/vuejs/tsconfig/compare/v0.9.0...v0.9.1)

      ---
      updated-dependencies:
      - dependency-name: "@vue/tsconfig"
       dependency-version: 0.9.1
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.41.0 to 0.42.0 in /web/frontend ([#209](https://github.com/sunerpy/pt-tools/issues/209)) ([#209](https://github.com/sunerpy/pt-tools/pull/209))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.41.0 to 0.42.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.42.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.42.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue from 3.5.30 to 3.5.31 in /web/frontend ([#211](https://github.com/sunerpy/pt-tools/issues/211)) ([#211](https://github.com/sunerpy/pt-tools/pull/211))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.30 to 3.5.31. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.30...v3.5.31)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.31
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vitest from 4.1.1 to 4.1.2 in /web/frontend ([#212](https://github.com/sunerpy/pt-tools/issues/212)) ([#212](https://github.com/sunerpy/pt-tools/pull/212))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.1.1 to 4.1.2. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.1.2/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.1.2
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump sass from 1.98.0 to 1.99.0 in /web/frontend ([#217](https://github.com/sunerpy/pt-tools/issues/217)) ([#217](https://github.com/sunerpy/pt-tools/pull/217))
  Bumps [sass](https://github.com/sass/dart-sass) from 1.98.0 to 1.99.0. - [Release notes](https://github.com/sass/dart-sass/releases) - [Changelog](https://github.com/sass/dart-sass/blob/main/CHANGELOG.md) - [Commits](https://github.com/sass/dart-sass/compare/1.98.0...1.99.0)

      ---
      updated-dependencies:
      - dependency-name: sass
       dependency-version: 1.99.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump marked from 17.0.5 to 17.0.6 in /web/frontend ([#218](https://github.com/sunerpy/pt-tools/issues/218)) ([#218](https://github.com/sunerpy/pt-tools/pull/218))
  Bumps [marked](https://github.com/markedjs/marked) from 17.0.5 to 17.0.6. - [Release notes](https://github.com/markedjs/marked/releases) - [Commits](https://github.com/markedjs/marked/compare/v17.0.5...v17.0.6)

      ---
      updated-dependencies:
      - dependency-name: marked
       dependency-version: 17.0.6
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.42.0 to 0.43.0 in /web/frontend ([#221](https://github.com/sunerpy/pt-tools/issues/221)) ([#221](https://github.com/sunerpy/pt-tools/pull/221))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.42.0 to 0.43.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.43.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.43.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxlint from 1.57.0 to 1.58.0 in /web/frontend ([#219](https://github.com/sunerpy/pt-tools/issues/219)) ([#219](https://github.com/sunerpy/pt-tools/pull/219))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.57.0 to 1.58.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.58.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.58.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @types/node from 25.5.0 to 25.5.2 in /web/frontend ([#220](https://github.com/sunerpy/pt-tools/issues/220)) ([#220](https://github.com/sunerpy/pt-tools/pull/220))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.5.0 to 25.5.2. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.5.2
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/text from 0.34.0 to 0.35.0 ([#183](https://github.com/sunerpy/pt-tools/issues/183)) ([#183](https://github.com/sunerpy/pt-tools/pull/183))
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.34.0 to 0.35.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.34.0...v0.35.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.35.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/fatih/color from 1.18.0 to 1.19.0 ([#197](https://github.com/sunerpy/pt-tools/issues/197)) ([#197](https://github.com/sunerpy/pt-tools/pull/197))
  Bumps [github.com/fatih/color](https://github.com/fatih/color) from 1.18.0 to 1.19.0. - [Release notes](https://github.com/fatih/color/releases) - [Commits](https://github.com/fatih/color/compare/v1.18.0...v1.19.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/fatih/color
       dependency-version: 1.19.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump github.com/PuerkitoBio/goquery from 1.11.0 to 1.12.0 ([#184](https://github.com/sunerpy/pt-tools/issues/184)) ([#184](https://github.com/sunerpy/pt-tools/pull/184))
  Bumps [github.com/PuerkitoBio/goquery](https://github.com/PuerkitoBio/goquery) from 1.11.0 to 1.12.0. - [Release notes](https://github.com/PuerkitoBio/goquery/releases) - [Commits](https://github.com/PuerkitoBio/goquery/compare/v1.11.0...v1.12.0)

      ---
      updated-dependencies:
      - dependency-name: github.com/PuerkitoBio/goquery
       dependency-version: 1.12.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **site**: 新增 13 个站点定义及 fixture 测试
- audiences.me ([#164](https://github.com/sunerpy/pt-tools/issues/164)), byr.pt ([#196](https://github.com/sunerpy/pt-tools/issues/196)), carpt.net ([#214](https://github.com/sunerpy/pt-tools/issues/214)) - cc.mypt.cc ([#162](https://github.com/sunerpy/pt-tools/issues/162)), hdhome.org ([#175](https://github.com/sunerpy/pt-tools/issues/175)), hdtime.org ([#205](https://github.com/sunerpy/pt-tools/issues/205)) - hxpt.org ([#206](https://github.com/sunerpy/pt-tools/issues/206)), lemonhd.net ([#195](https://github.com/sunerpy/pt-tools/issues/195)), ptlover.cc ([#160](https://github.com/sunerpy/pt-tools/issues/160)) - ptskit.org ([#207](https://github.com/sunerpy/pt-tools/issues/207)), raingfh.top ([#128](https://github.com/sunerpy/pt-tools/issues/128)), tmpt.top ([#182](https://github.com/sunerpy/pt-tools/issues/182)) - ubits.club ([#193](https://github.com/sunerpy/pt-tools/issues/193)) - 全部基于用户提交的 ZIP 采集包分析 HTML 结构实现 - 每个站点包含完整的 Search/Detail/UserInfo fixture 测试
- **extension**: 同步 13 个新增站点到浏览器扩展 KNOWN_SITES

## [0.21.0] - 2026-03-13

### Features

- **rss**: 增加非免费跳过种子的定时重检与手动清理功能
- 跳过的非免费种子在 6 小时后允许重新检测免费状态 - 仅对当前 RSS 中仍存在的种子生效，不产生额外请求 - 新增 POST /api/tasks/batch-delete 接口用于批量删除未推送记录 - 任务列表页面增加多选框和批量删除按钮，已推送记录不可选中 - 新增重检逻辑和批量删除接口的单元测试

## [0.20.1] - 2026-03-12

### Bug Fixes

- 修复 mTorrent 单种置顶全站免费判断问题
- MTorrent 全站免费优先级提高
- 修复 mallSingleFree 活动时间判断运算符优先级问题
  || 和 && 混用缺少括号导致条件被解析为 A || (B && C) || D，
  活动未开始时只要 now < endDate 即被标记为免费，添加括号与 promotion 判断保持一致。

### Build

- **go**: Bump Go version from 1.26.0 to 1.26.1

### Dependencies (Frontend)

- **pnpm**: Bump marked from 17.0.3 to 17.0.4 in /web/frontend ([#172](https://github.com/sunerpy/pt-tools/issues/172)) ([#172](https://github.com/sunerpy/pt-tools/pull/172))
  Bumps [marked](https://github.com/markedjs/marked) from 17.0.3 to 17.0.4. - [Release notes](https://github.com/markedjs/marked/releases) - [Commits](https://github.com/markedjs/marked/compare/v17.0.3...v17.0.4)

      ---
      updated-dependencies:
      - dependency-name: marked
       dependency-version: 17.0.4
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump dompurify from 3.3.1 to 3.3.2 in /web/frontend ([#173](https://github.com/sunerpy/pt-tools/issues/173)) ([#173](https://github.com/sunerpy/pt-tools/pull/173))
  Bumps [dompurify](https://github.com/cure53/DOMPurify) from 3.3.1 to 3.3.2. - [Release notes](https://github.com/cure53/DOMPurify/releases) - [Commits](https://github.com/cure53/DOMPurify/compare/3.3.1...3.3.2)

      ---
      updated-dependencies:
      - dependency-name: dompurify
       dependency-version: 3.3.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @types/node from 25.3.3 to 25.4.0 in /web/frontend ([#174](https://github.com/sunerpy/pt-tools/issues/174)) ([#174](https://github.com/sunerpy/pt-tools/pull/174))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.3.3 to 25.4.0. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.4.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump element-plus from 2.13.3 to 2.13.5 in /web/frontend ([#171](https://github.com/sunerpy/pt-tools/issues/171)) ([#171](https://github.com/sunerpy/pt-tools/pull/171))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.13.3 to 2.13.5. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.13.3...2.13.5)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.13.5
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue from 3.5.28 to 3.5.30 in /web/frontend ([#169](https://github.com/sunerpy/pt-tools/issues/169)) ([#169](https://github.com/sunerpy/pt-tools/pull/169))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.28 to 3.5.30. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.28...v3.5.30)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.30
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/sys from 0.41.0 to 0.42.0 ([#166](https://github.com/sunerpy/pt-tools/issues/166)) ([#166](https://github.com/sunerpy/pt-tools/pull/166))
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.41.0 to 0.42.0. - [Commits](https://github.com/golang/sys/compare/v0.41.0...v0.42.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.42.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/time from 0.14.0 to 0.15.0 ([#170](https://github.com/sunerpy/pt-tools/issues/170)) ([#170](https://github.com/sunerpy/pt-tools/pull/170))
  Bumps [golang.org/x/time](https://github.com/golang/time) from 0.14.0 to 0.15.0. - [Commits](https://github.com/golang/time/compare/v0.14.0...v0.15.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/time
       dependency-version: 0.15.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/sync from 0.19.0 to 0.20.0 ([#168](https://github.com/sunerpy/pt-tools/issues/168)) ([#168](https://github.com/sunerpy/pt-tools/pull/168))
  Bumps [golang.org/x/sync](https://github.com/golang/sync) from 0.19.0 to 0.20.0. - [Commits](https://github.com/golang/sync/compare/v0.19.0...v0.20.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sync
       dependency-version: 0.20.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Testing

- 补充 mallSingleFree 折扣分支用例

## [0.20.0] - 2026-03-05

### Bug Fixes

- **extension**: 同步新增站点到浏览器扩展 KNOWN_SITES

### Features

- **site**: 增加多个站点定义并优化现有站点数据抓取
- 新增 BTSchool、52PT、HDFans、垃圾堆、1PTBar、SoulVoice 六个站点定义及 fixture 测试 - 优化 AGSVPT 和 XingYunGe 上传量/下载量/分享率抓取，改用 regex 从合并单元格提取 - 放宽站点 ID 格式限制，允许数字开头以支持 52pt、1ptba 等站点 - 新增 real HTML 验证测试框架用于真实页面选择器校验

## [0.19.2] - 2026-03-05

### Bug Fixes

- **site**: 修复新站点详情抓取与跨站点推送问题

### Dependencies (Frontend)

- **pnpm**: Bump @vue/tsconfig from 0.8.1 to 0.9.0 in /web/frontend ([#146](https://github.com/sunerpy/pt-tools/issues/146)) ([#146](https://github.com/sunerpy/pt-tools/pull/146))
  Bumps [@vue/tsconfig](https://github.com/vuejs/tsconfig) from 0.8.1 to 0.9.0. - [Release notes](https://github.com/vuejs/tsconfig/releases) - [Commits](https://github.com/vuejs/tsconfig/compare/v0.8.1...v0.9.0)

      ---
      updated-dependencies:
      - dependency-name: "@vue/tsconfig"
       dependency-version: 0.9.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxlint from 1.50.0 to 1.51.0 in /web/frontend ([#145](https://github.com/sunerpy/pt-tools/issues/145)) ([#145](https://github.com/sunerpy/pt-tools/pull/145))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.50.0 to 1.51.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.51.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.51.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump element-plus from 2.13.2 to 2.13.3 in /web/frontend ([#150](https://github.com/sunerpy/pt-tools/issues/150)) ([#150](https://github.com/sunerpy/pt-tools/pull/150))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.13.2 to 2.13.3. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.13.2...2.13.3)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.13.3
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.35.0 to 0.36.0 in /web/frontend ([#149](https://github.com/sunerpy/pt-tools/issues/149)) ([#149](https://github.com/sunerpy/pt-tools/pull/149))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.35.0 to 0.36.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.36.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.36.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @types/node from 25.3.0 to 25.3.3 in /web/frontend ([#148](https://github.com/sunerpy/pt-tools/issues/148)) ([#148](https://github.com/sunerpy/pt-tools/pull/148))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.3.0 to 25.3.3. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.3.3
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Documentation

- **extension**: Update install guide with Edge Add-ons store link
- **extension**: Fix Edge Add-ons store URL with extension ID

## [0.19.1] - 2026-03-02

### Bug Fixes

- **extension**: 优化 Issue 创建流程增加 ZIP 上传醒目提示

## [0.19.0] - 2026-03-02

### Bug Fixes

- **extension**: Add AGSVPT, XingYunGe, MooKo to KNOWN_SITES

### Features

- **site**: 新增 AGSVPT、XingYunGe、MooKo 站点适配及 HR 规则引擎
- 新增 AGSVPT (NexusPHP) 站点定义及 fixture 测试 - 新增 XingYunGe (NexusPHP) 站点定义及 fixture 测试 - 新增 MooKo (Gazelle) 站点定义及 fixture 测试 - SiteDefinition 新增 HRCalcSeedTime 函数字段支持站点自定义 HR 计算逻辑 - 内置 NewSizeTieredHRCalc 工厂函数处理按体积分档的 HR 规则 - CalcHRSeedTimeH 实现三层优先级链: 自定义函数 > 分档规则 > 固定值 - RSS 入库时按种子实际大小计算精确的 HR 做种时间 - cleanup monitor fallback 路径同步使用 CalcHRSeedTimeH 按种子计算

## [0.18.1] - 2026-03-02

### Bug Fixes

- **docker**: 升级构建镜像 Go 版本至 1.26.0 ([#133](https://github.com/sunerpy/pt-tools/pull/133))

## [0.18.0] - 2026-03-02

### Dependencies (Frontend)

- **pnpm**: Bump oxlint from 1.48.0 to 1.50.0 in /web/frontend ([#121](https://github.com/sunerpy/pt-tools/issues/121)) ([#121](https://github.com/sunerpy/pt-tools/pull/121))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.48.0 to 1.50.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.50.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.50.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vue-router from 5.0.2 to 5.0.3 in /web/frontend ([#124](https://github.com/sunerpy/pt-tools/issues/124)) ([#124](https://github.com/sunerpy/pt-tools/pull/124))
  Bumps [vue-router](https://github.com/vuejs/router) from 5.0.2 to 5.0.3. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v5.0.2...v5.0.3)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.0.3
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump vue-tsc from 3.2.2 to 3.2.5 in /web/frontend ([#125](https://github.com/sunerpy/pt-tools/issues/125)) ([#125](https://github.com/sunerpy/pt-tools/pull/125))
  Bumps [vue-tsc](https://github.com/vuejs/language-tools/tree/HEAD/packages/tsc) from 3.2.2 to 3.2.5. - [Release notes](https://github.com/vuejs/language-tools/releases) - [Changelog](https://github.com/vuejs/language-tools/blob/master/CHANGELOG.md) - [Commits](https://github.com/vuejs/language-tools/commits/v3.2.5/packages/tsc)

      ---
      updated-dependencies:
      - dependency-name: vue-tsc
       dependency-version: 3.2.5
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @types/node from 25.2.3 to 25.3.0 in /web/frontend ([#126](https://github.com/sunerpy/pt-tools/issues/126)) ([#126](https://github.com/sunerpy/pt-tools/pull/126))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.2.3 to 25.3.0. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.3.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxfmt from 0.33.0 to 0.35.0 in /web/frontend ([#123](https://github.com/sunerpy/pt-tools/issues/123)) ([#123](https://github.com/sunerpy/pt-tools/pull/123))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.33.0 to 0.35.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.35.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.35.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump marked from 17.0.2 to 17.0.3 in /web/frontend ([#122](https://github.com/sunerpy/pt-tools/issues/122)) ([#122](https://github.com/sunerpy/pt-tools/pull/122))
  Bumps [marked](https://github.com/markedjs/marked) from 17.0.2 to 17.0.3. - [Release notes](https://github.com/markedjs/marked/releases) - [Commits](https://github.com/markedjs/marked/compare/v17.0.2...v17.0.3)

      ---
      updated-dependencies:
      - dependency-name: marked
       dependency-version: 17.0.3
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

### Features

- **downloader-hub**: 新增混合下载器管理中心 ([#131](https://github.com/sunerpy/pt-tools/pull/131))

* feat(ui): 新增混合下载器 Web UI 页面

      包含侧栏统计、任务列表、虚拟滚动、详情面板、右键菜单、列管理等功能

      * feat(downloader): 新增下载器停止状态支持

      * refactor(internal): 提取磁盘预算计算为独立模块

      * feat(api): 新增混合下载器种子列表与详情接口

      * build(deps): 升级 Go 至 1.26 并更新依赖

      * feat(ui): 注册下载器中心路由并优化前端沉浸模式

      - server.go: 注册 Downloader Hub 全部 API 路由

      - App.vue: 统一引号风格为双引号

      - api/index.ts: 拆分长行提升可读性

      - app-layout.css: 修复多余 box-shadow 语法错误，完善沉浸模式全屏布局

      Ultraworked with [Sisyphus](https://github.com/code-yeongyu/oh-my-opencode)

## [0.17.0] - 2026-02-21

### Features

- **ui**: 站点管理与首页增加浏览器扩展引导提示
- 站点管理页禁用的「新增站点」按钮增加 Popover 悬浮提示和 Alert 横幅 - 首页 Dashboard 顶部增加可关闭的扩展推荐横幅 - 引导用户通过浏览器扩展快速适配新站点，提供下载和文档链接 - 移除不再使用的 addSite 函数避免构建报错

## [0.16.0] - 2026-02-21

### Documentation

- **guide**: 重构新站点请求指南为扩展优先
- 新增方式一：浏览器扩展自动采集（安装、一键采集、导出提交完整步骤）- 原有手动步骤降级为方式二 - 增加两种方式对比表

### Features

- **cleanup**: 支持免费期结束自动删除未完成种子
  新增全局设置「免费结束自动删除」，开启后免费期结束时未下载完成的种子
  将自动从下载器删除（含数据文件），无需手动操作。默认关闭。

      - SettingsGlobal 新增 AutoDeleteOnFreeEnd 字段
      - FreeEndMonitor 新增自动删除分支，仅作用于免费期结束未完成的种子
      - 系统设置页面新增「免费结束管理」区块含开关和警告提示
      - 暂停任务页面新增自动删除快捷开关（含悬浮提示）
      - README 补充功能说明

      Ultraworked with [Sisyphus](https://github.com/code-yeongyu/oh-my-opencode)

### Performance

- **cleanup**: 优化磁盘紧急清理策略
- 紧急清理目标增加缓冲区（阈值 20% 或至少 10GB），避免清理后立即再次触底 - 新增 DiskSpaceLow 事件，推送检测空间不足时通知清理监控立即执行 - CleanupMonitor 订阅事件总线，收到信号后 3 秒去抖再立即清理 - 仅在自动删种启用时才发送磁盘空间不足信号

      Ultraworked with [Sisyphus](https://github.com/code-yeongyu/oh-my-opencode)

## [0.15.0] - 2026-02-19

### Bug Fixes

- **build**: 修复站点一致性检查脚本引号匹配
- check-sites.ts 中扩展站点 ID 提取正则兼容双引号和单引号
- **api**: 修复搜索站点校验在测试环境空指针问题
- getEnabledSiteIDs 增加 store 空值检查避免测试中 panic
- **test**: 适配登录接口 JSON 响应变更
- 登录测试预期状态码从 302 改为 200 以匹配 JSON 请求返回 JSON 响应的行为

### CI/CD

- Bump actions/upload-artifact from 4 to 6 ([#53](https://github.com/sunerpy/pt-tools/issues/53)) ([#53](https://github.com/sunerpy/pt-tools/pull/53))
  Bumps [actions/upload-artifact](https://github.com/actions/upload-artifact) from 4 to 6. - [Release notes](https://github.com/actions/upload-artifact/releases) - [Commits](https://github.com/actions/upload-artifact/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/upload-artifact
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

### Dependencies (Frontend)

- **pnpm**: Bump vue-router from 4.6.4 to 5.0.2 in /web/frontend ([#57](https://github.com/sunerpy/pt-tools/issues/57)) ([#57](https://github.com/sunerpy/pt-tools/pull/57))
  Bumps [vue-router](https://github.com/vuejs/router) from 4.6.4 to 5.0.2. - [Release notes](https://github.com/vuejs/router/releases) - [Commits](https://github.com/vuejs/router/compare/v4.6.4...v5.0.2)

      ---
      updated-dependencies:
      - dependency-name: vue-router
       dependency-version: 5.0.2
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

### Features

- **extension**: 增加 PT Tools Helper 浏览器扩展及配套设施
- 新增 Chrome/Edge 浏览器扩展 (tools/browser-extension) - 支持 Cookie 自动同步、批量同步、一键采集站点数据 - 内置 337 个 PT 站点域名识别库，支持中英文界面 - 后端新增 PUT /api/sites/{name} 凭据更新和 /api/ping 健康检查 - 后端增加 CORS 支持、JSON 登录响应、搜索前站点启用校验 - 前端搜索前刷新可用站点列表防止搜索禁用站点 - 新增图标生成脚本和站点一致性检查脚本 - 新增扩展构建发布 CI 流程 (ext-v* tag 触发 Edge Add-ons 发布) - 更新文档：Cookie 配置优先推荐浏览器扩展同步方式

## [0.14.0] - 2026-02-17

### Dependencies (Frontend)

- **pnpm**: Bump @types/node from 25.2.2 to 25.2.3 in /web/frontend ([#100](https://github.com/sunerpy/pt-tools/issues/100)) ([#100](https://github.com/sunerpy/pt-tools/pull/100))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.2.2 to 25.2.3. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.2.3
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @vueuse/core from 14.2.0 to 14.2.1 in /web/frontend ([#101](https://github.com/sunerpy/pt-tools/issues/101)) ([#101](https://github.com/sunerpy/pt-tools/pull/101))
  Bumps [@vueuse/core](https://github.com/vueuse/vueuse/tree/HEAD/packages/core) from 14.2.0 to 14.2.1. - [Release notes](https://github.com/vueuse/vueuse/releases) - [Commits](https://github.com/vueuse/vueuse/commits/v14.2.1/packages/core)

      ---
      updated-dependencies:
      - dependency-name: "@vueuse/core"
       dependency-version: 14.2.1
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.43.0 to 1.48.0 in /web/frontend ([#102](https://github.com/sunerpy/pt-tools/issues/102)) ([#102](https://github.com/sunerpy/pt-tools/pull/102))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.43.0 to 1.48.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.48.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.48.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump marked from 17.0.1 to 17.0.2 in /web/frontend ([#103](https://github.com/sunerpy/pt-tools/issues/103)) ([#103](https://github.com/sunerpy/pt-tools/pull/103))
  Bumps [marked](https://github.com/markedjs/marked) from 17.0.1 to 17.0.2. - [Release notes](https://github.com/markedjs/marked/releases) - [Commits](https://github.com/markedjs/marked/compare/v17.0.1...v17.0.2)

      ---
      updated-dependencies:
      - dependency-name: marked
       dependency-version: 17.0.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxfmt from 0.28.0 to 0.33.0 in /web/frontend ([#104](https://github.com/sunerpy/pt-tools/issues/104)) ([#104](https://github.com/sunerpy/pt-tools/pull/104))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.28.0 to 0.33.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.33.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.33.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

### Features

- **cleanup**: 磁盘空间保护与自动删种优化 ([#105](https://github.com/sunerpy/pt-tools/issues/105)) ([#105](https://github.com/sunerpy/pt-tools/pull/105))
- RSS 推送前增加磁盘空间预检查，空间不足时拒绝推送并短路剩余种子 - 手动推送入口同步增加空间预检查 - 修复 SaveGlobalSettings 更新分支丢失 Cleanup/MaxRetry 等字段的问题 - 修复 MaxRetry=0 时所有种子被误判为超过重试次数的问题 - 修复 CanbeFinished 单位换算错误导致免费期判断失效的问题 - 新增最短免费时间阈值(MinFreeMinutes)，跳过免费剩余时间不足的种子 - 自动删种预设方案选择后保留选中状态，页面加载时反向匹配预设 - 自动删种检查增加运行状态日志，缩短启动延迟 - NexusPHP 站点(hdsky/novahd)降低默认请求速率，减少频率限制误判 - CleanupDiskProtect 默认值改为 true - 新增自动删种功能文档，更新配置文档和 FAQ

## [0.13.0] - 2026-02-12

### Dependencies (Frontend)

- **pnpm**: Bump vue from 3.5.27 to 3.5.28 in /web/frontend ([#93](https://github.com/sunerpy/pt-tools/issues/93)) ([#93](https://github.com/sunerpy/pt-tools/pull/93))
  Bumps [vue](https://github.com/vuejs/core) from 3.5.27 to 3.5.28. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.27...v3.5.28)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.28
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @types/node from 25.2.0 to 25.2.2 in /web/frontend ([#96](https://github.com/sunerpy/pt-tools/issues/96)) ([#96](https://github.com/sunerpy/pt-tools/pull/96))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.2.0 to 25.2.2. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.2.2
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/sys from 0.40.0 to 0.41.0 ([#95](https://github.com/sunerpy/pt-tools/issues/95)) ([#95](https://github.com/sunerpy/pt-tools/pull/95))
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.40.0 to 0.41.0. - [Commits](https://github.com/golang/sys/compare/v0.40.0...v0.41.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.41.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/text from 0.33.0 to 0.34.0 ([#94](https://github.com/sunerpy/pt-tools/issues/94)) ([#94](https://github.com/sunerpy/pt-tools/pull/94))
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.33.0 to 0.34.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.33.0...v0.34.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.34.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **multi**: 多站点优化与代理支持 ([#97](https://github.com/sunerpy/pt-tools/issues/97)) ([#97](https://github.com/sunerpy/pt-tools/pull/97))
- 增加 ALL_PROXY 支持并统一 HTTP 客户端代理与连接池 - 迁移站点验证器从 net/http 到 requests 库 - 删除无调用者的死代码和冗余依赖 - 新增代理配置文档和使用说明 - 更新站点列表和 docker-compose 配置 - 修复多站点免费解析失败与种子过期误判(HDDolby/RousiPro/SpringSunday) - 修复 RSS 任务统计计数与站点列表 Passkey 缺失 - 美化主题配色系统并重命名高辨识为极光配色

### Miscellaneous

- **config**: 调整 release-please 版本策略
- bump-patch-for-minor-pre-major 改为 false - feat 类型在 v0.x 阶段触发 minor 版本升级

## [0.12.6] - 2026-02-08

### Bug Fixes

- **frontend**: 修复日志页面加载卡顿问题

## [0.12.5] - 2026-02-07

### Bug Fixes

- **release**: 将构建发布流程收敛到 release-please 内部
- 在同一工作流内串联 release-please、build-and-release、update-changelog - 避免跨工作流触发造成重复触发或遗漏 - 确保 release PR 合并后按单链路完成 tag 后构建发布

## [0.12.4] - 2026-02-07

### Bug Fixes

- **release**: 回滚 release-please 标题模式与 component 配置 ([#86](https://github.com/sunerpy/pt-tools/issues/86)) ([#86](https://github.com/sunerpy/pt-tools/pull/86))
- 恢复 pull-request-title-pattern 为 chore: release - 恢复 pull-request-header 为 ## Release - 移除根包 component 配置，回到此前可稳定触发发布的单包模式
- **release**: 拆分 release-please 与 tag 构建流程 ([#88](https://github.com/sunerpy/pt-tools/issues/88)) ([#88](https://github.com/sunerpy/pt-tools/pull/88))
- release-please 工作流仅负责创建 Release PR 与更新 changelog - 新增 release-assets 工作流，仅在 v* tag 或手动触发时构建并发布资产 - 避免普通 main 提交在未确认 tag 发布前触发 Build and Release
- **release**: 拆分 release-please 与 tag 构建流程 ([#87](https://github.com/sunerpy/pt-tools/pull/87))
- release-please 工作流仅负责创建 Release PR 与更新 changelog - 新增 release-assets 工作流，仅在 v* tag 或手动触发时构建并发布资产 - 避免普通 main 提交在未确认 tag 发布前触发 Build and Release

## [0.12.3] - 2026-02-07

### Features

- **site**: 增加站点定义 CI 校验体系与 RSS 免费下载说明 ([#84](https://github.com/sunerpy/pt-tools/issues/84)) ([#84](https://github.com/sunerpy/pt-tools/pull/84))
- 新增 SiteDefinition.Validate() 校验方法及完整单元测试 - RegisterSiteDefinition() 增加重复 ID 检测 - 新增 FixtureSuite 框架，全部 6 个内置站点迁移至 fixture 测试 - 清空 legacy 白名单，所有站点通过动态注册表驱动测试 - 更新 docs/development.md 增加测试指南 - README/RSS 指南/过滤规则指南增加警告：默认仅下载免费种子 - 前端 RSS 页面和过滤规则页面增加 warning 级别提醒横幅
- **site**: 增加站点定义 CI 校验体系与 RSS 免费下载说明 ([#85](https://github.com/sunerpy/pt-tools/pull/85))
- 新增 SiteDefinition.Validate() 校验方法及完整单元测试 - RegisterSiteDefinition() 增加重复 ID 检测 - 新增 FixtureSuite 框架，全部 6 个内置站点迁移至 fixture 测试 - 清空 legacy 白名单，所有站点通过动态注册表驱动测试 - 更新 docs/development.md 增加测试指南 - README/RSS 指南/过滤规则指南增加警告：默认仅下载免费种子 - 前端 RSS 页面和过滤规则页面增加 warning 级别提醒横幅

### Miscellaneous

- **ci**: 调整 GitHub Actions 分支触发规则并更新 release-please 配置 ([#83](https://github.com/sunerpy/pt-tools/issues/83)) ([#83](https://github.com/sunerpy/pt-tools/pull/83))

* chore(ci): 调整 GitHub Actions 分支触发规则并更新 release-please 配置

      - 限制 CI 触发分支为 main
      - 更新 release-please 标题模板并指定组件名

      * chore(build): 更新 Go 版本至 1.25.7

      - 同步 Dockerfile 和 Makefile 中的构建镜像版本
      - 更新 go.mod 文件中的 Go 模块版本要求

      * chore(ci): 简化 Go 构建测试工作流并使用 go.mod 指定版本

      - 使用 go.mod 文件指定 Go 版本以确保一致性

      * refactor(site): 抽离时间参数以支持测试断言

      - 新增 parseMTorrentDiscountWithPromotionAt 方法用于注入时间
      - 固定测试时间避免随机性影响断言结果

## [0.12.2] - 2026-02-05

### Bug Fixes

- **rss**: 修复种子大小限制独立于限速开关生效 ([#81](https://github.com/sunerpy/pt-tools/issues/81)) ([#81](https://github.com/sunerpy/pt-tools/pull/81))
- TorrentSizeGB 设置现在即使未启用下载限速也会生效 - 先检查种子大小限制，再检查限速时间
- **rss**: 修复种子大小限制独立于限速开关生效 ([#81](https://github.com/sunerpy/pt-tools/issues/81)) ([#82](https://github.com/sunerpy/pt-tools/pull/82))
- TorrentSizeGB 设置现在即使未启用下载限速也会生效

## [0.12.1] - 2026-02-05

### Bug Fixes

- **rss**: Allow longer intervals and stabilize release-please config ([#78](https://github.com/sunerpy/pt-tools/issues/78)) ([#78](https://github.com/sunerpy/pt-tools/pull/78))
- **release**: Remove manifest schema for release-please ([#79](https://github.com/sunerpy/pt-tools/issues/79)) ([#79](https://github.com/sunerpy/pt-tools/pull/79))
- **release**: Remove manifest schema for release-please ([#80](https://github.com/sunerpy/pt-tools/pull/80))

## [0.12.0] - 2026-02-05

### Features

- **site**: 简化新增站点设计并修复 mTorrent 优惠时间判断
- 移除硬编码的站点常量，改为从 v2 Registry 动态获取 - 新增 APIUrls 字段支持 API 站点 URL 列表轮换 - 修复 mTorrent 活动优惠结束时间判断问题 ([#75](https://github.com/sunerpy/pt-tools/issues/75)) - 更新前端使用 is_builtin 字段替代硬编码站点列表 - 扩展 CI 触发分支包含 dev - 更新 README 添加数据截图分享功能介绍
- **site**: 简化新增站点设计并修复 mTorrent 优惠时间判断 ([#76](https://github.com/sunerpy/pt-tools/pull/76))
- 移除硬编码的站点常量，改为从 v2 Registry 动态获取 - 新增 APIUrls 字段支持 API 站点 URL 列表轮换 - 修复 mTorrent 活动优惠结束时间判断问题 ([#75](https://github.com/sunerpy/pt-tools/issues/75)) - 更新前端使用 is_builtin 字段替代硬编码站点列表 - 扩展 CI 触发分支包含 dev - 更新 README 添加数据截图分享功能介绍
- **site**: 简化新增站点设计并修复 mTorrent 优惠时间判断 ([#77](https://github.com/sunerpy/pt-tools/pull/77))
- 移除硬编码的站点常量，改为从 v2 Registry 动态获取 - 新增 APIUrls 字段支持 API 站点 URL 列表轮换 - 修复 mTorrent 活动优惠结束时间判断问题 ([#75](https://github.com/sunerpy/pt-tools/issues/75)) - 更新前端使用 is_builtin 字段替代硬编码站点列表 - 扩展 CI 触发分支包含 dev - 更新 README 添加数据截图分享功能介绍

## [0.11.0] - 2026-02-05

### CI/CD

- 修复 Release Please 生成文件的格式化问题
- 在 update-changelog job 中格式化所有 Release Please 生成的文件 - 包括 .release-please-manifest.json 和 release-please-config.json - 移除冗余注释
- 修复 Release Please 生成文件的格式化问题 ([#70](https://github.com/sunerpy/pt-tools/pull/70))
- 在 update-changelog job 中格式化所有 Release Please 生成的文件

### Features

- **docker**: 增加 ARM64 架构支持
- **docker**: 增加 ARM64 架构支持 ([#73](https://github.com/sunerpy/pt-tools/pull/73))
- 增加 ARM64 架构支持 (c6d7ad4), closes #72 ([#74](https://github.com/sunerpy/pt-tools/pull/74))

### Miscellaneous

- **main**: Release 0.11.0

## [0.10.2] - 2026-02-04

### Bug Fixes

- 修复下载器地址不通时 web 无法访问的问题 ([#66](https://github.com/sunerpy/pt-tools/issues/66))
- 修复下载器地址不通时 web 无法访问的问题 ([#66](https://github.com/sunerpy/pt-tools/issues/66)) ([#68](https://github.com/sunerpy/pt-tools/pull/68))
- 将下载器健康检查改为 goroutine 异步执行，不阻塞启动 - 健康状态并行加载，互不阻塞

### CI/CD

- 使用 Release Please 自动化版本发布
  替换手动 tag 发布流程为 Release Please 自动化发布:

      - 添加 release-please.yml: 基于 Conventional Commits 自动创建 Release PR
      - 添加 release-please-config.json: 配置版本规则和 changelog 分类
      - 添加 .release-please-manifest.json: 跟踪当前版本 (v0.10.1)
      - 删除 release.yml: 旧的手动 tag 触发发布
      - 删除 changelog.yml: 旧的手动 changelog 更新

### Miscellaneous

- **main**: Release 0.10.2

## [0.10.1] - 2026-02-03

### Bug Fixes

- 修复低版本数据迁移导致的不兼容问题
- 强制同步站点认证方式与默认URL，确保旧数据正确迁移 - 新增 defaultAPIUrlForSite 函数统一设置 MTeam API URL - 支持旧版密码格式兼容（明文/SHA256）自动升级为新格式
- **frontend**: 修复 SiteList 组件 TypeScript 类型错误
  MessageBoxData 类型不能直接解构 value 属性
- 修复低版本数据迁移导致的不兼容问题 ([#64](https://github.com/sunerpy/pt-tools/pull/64))
- 强制同步站点认证方式与默认URL，确保旧数据正确迁移 - 新增 defaultAPIUrlForSite 函数统一设置 MTeam API URL - 支持旧版密码格式自动升级为新格式
- 修复数据库锁、事务超时及 MTeam 促销规则解析问题
- 移除全局信号量，解决前端页面加载慢的问题 - 移除事务中的 HTTP 调用，避免 context deadline exceeded 错误 - RSS 无关联过滤规则时不再匹配全局规则 - MTeam GetTorrentDetail 正确解析 promotionRule 促销折扣

### Dependencies (Frontend)

- **pnpm**: Bump oxfmt from 0.27.0 to 0.28.0 in /web/frontend ([#54](https://github.com/sunerpy/pt-tools/issues/54)) ([#54](https://github.com/sunerpy/pt-tools/pull/54))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.27.0 to 0.28.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.28.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.28.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vitest from 4.0.17 to 4.0.18 in /web/frontend ([#55](https://github.com/sunerpy/pt-tools/issues/55)) ([#55](https://github.com/sunerpy/pt-tools/pull/55))
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 4.0.17 to 4.0.18. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.0.18/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.0.18
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump element-plus from 2.13.1 to 2.13.2 in /web/frontend ([#58](https://github.com/sunerpy/pt-tools/issues/58)) ([#58](https://github.com/sunerpy/pt-tools/pull/58))
  Bumps [element-plus](https://github.com/element-plus/element-plus) from 2.13.1 to 2.13.2. - [Release notes](https://github.com/element-plus/element-plus/releases) - [Changelog](https://github.com/element-plus/element-plus/blob/dev/CHANGELOG.en-US.md) - [Commits](https://github.com/element-plus/element-plus/compare/2.13.1...2.13.2)

      ---
      updated-dependencies:
      - dependency-name: element-plus
       dependency-version: 2.13.2
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @vueuse/core from 14.1.0 to 14.2.0 in /web/frontend ([#60](https://github.com/sunerpy/pt-tools/issues/60)) ([#60](https://github.com/sunerpy/pt-tools/pull/60))
  Bumps [@vueuse/core](https://github.com/vueuse/vueuse/tree/HEAD/packages/core) from 14.1.0 to 14.2.0. - [Release notes](https://github.com/vueuse/vueuse/releases) - [Commits](https://github.com/vueuse/vueuse/commits/v14.2.0/packages/core)

      ---
      updated-dependencies:
      - dependency-name: "@vueuse/core"
       dependency-version: 14.2.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxlint from 1.42.0 to 1.43.0 in /web/frontend ([#56](https://github.com/sunerpy/pt-tools/issues/56)) ([#56](https://github.com/sunerpy/pt-tools/pull/56))
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.42.0 to 1.43.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.43.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.43.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump @types/node from 25.0.7 to 25.2.0 in /web/frontend ([#59](https://github.com/sunerpy/pt-tools/issues/59)) ([#59](https://github.com/sunerpy/pt-tools/pull/59))
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 25.0.7 to 25.2.0. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.2.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump sass from 1.97.2 to 1.97.3 in /web/frontend ([#62](https://github.com/sunerpy/pt-tools/issues/62)) ([#62](https://github.com/sunerpy/pt-tools/pull/62))
  Bumps [sass](https://github.com/sass/dart-sass) from 1.97.2 to 1.97.3. - [Release notes](https://github.com/sass/dart-sass/releases) - [Changelog](https://github.com/sass/dart-sass/blob/main/CHANGELOG.md) - [Commits](https://github.com/sass/dart-sass/compare/1.97.2...1.97.3)

      ---
      updated-dependencies:
      - dependency-name: sass
       dependency-version: 1.97.3
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump @vitejs/plugin-vue from 6.0.3 to 6.0.4 in /web/frontend ([#61](https://github.com/sunerpy/pt-tools/issues/61)) ([#61](https://github.com/sunerpy/pt-tools/pull/61))
  Bumps [@vitejs/plugin-vue](https://github.com/vitejs/vite-plugin-vue/tree/HEAD/packages/plugin-vue) from 6.0.3 to 6.0.4. - [Release notes](https://github.com/vitejs/vite-plugin-vue/releases) - [Changelog](https://github.com/vitejs/vite-plugin-vue/blob/main/packages/plugin-vue/CHANGELOG.md) - [Commits](https://github.com/vitejs/vite-plugin-vue/commits/plugin-vue@6.0.4/packages/plugin-vue)

      ---
      updated-dependencies:
      - dependency-name: "@vitejs/plugin-vue"
       dependency-version: 6.0.4
       dependency-type: direct:development
       update-type: version-update:semver-patch
      ...

## [0.10.0] - 2026-02-02

### Features

- **export**: 导出图片显示用户等级信息
- Canvas 导出和 HTML 预览均显示站点等级 - 等级显示在用户名右侧，使用紫色标识
- **site**: 新增 RousiPro 站点支持
- 新增 RousiPro (rousipro) 站点支持 - 修复 NovaHD 免费种子检测问题 (Issue #50)
- **site**: 新增 RousiPro 站点支持 ([#52](https://github.com/sunerpy/pt-tools/pull/52))
- 新增 RousiPro (rousipro) 站点支持 - 修复 NovaHD 免费种子检测问题 (Issue #50)

## [0.9.1] - 2026-01-31

### Bug Fixes

- **site**: 修复站点404错误
- 站点验证改为从 Registry 动态获取，支持所有已注册站点
- **site**: 修复站点404错误 ([#49](https://github.com/sunerpy/pt-tools/pull/49))
- 站点验证改为从 Registry 动态获取，支持所有已注册站点

## [0.9.0] - 2026-01-31

### Features

- **site**: 新增 NovaHD 站点支持 + 修复图片分享功能
  NovaHD 站点支持: - 新增 NovaHD 站点定义，包含 9 个等级要求 - 自定义 DetailParser 配置用于解析优惠和结束时间
- **site**: 新增 NovaHD 站点支持 + 修复图片分享功能 ([#48](https://github.com/sunerpy/pt-tools/pull/48))
- 新增 NovaHD 站点定义，包含 9 个等级要求 - 自定义 DetailParser 配置用于解析优惠和结束时间

      - 修复 HTTP 环境下剪贴板 API 不可用导致的错误
      - 优化分享率颜色对比度，在绿色主题下更易辨识
      - 站点卡片显示入站日期和时长

## [0.8.0] - 2026-01-31

### Features

- **site**: HDDolby 两步验证支持 + 解析逻辑优化
  主要变更：- feat(hddolby): 新增 HDDolbyDriver 支持两步验证（Cookie + 详情页解析）- feat(ratelimit): 实现 SQLite 持久化速率限制器，重启后状态不丢失 - refactor(parser): 统一 NexusPHP 详情页解析配置到 SiteDefinition - feat(discount): 搜索结果页支持可配置的 DiscountMapping - docs: 更新开发指南，添加持久化限流和解析配置说明

      技术细节：
      - 新增 models/rate_limit.go (SiteRateLimit 数据模型)
      - 新增 site/v2/persistent_rate_limiter.go (滑动窗口限速器)
      - 新增 site/v2/hddolby_driver.go (HDDolby 专用驱动)
      - 删除冗余的 site/parser/ 和 site/mocks/ 目录
      - SiteDefinition 新增 DetailParser 和 DiscountMapping 配置

- **site**: HDDolby 两步验证支持 + 支持分享站点数据截图 ([#47](https://github.com/sunerpy/pt-tools/pull/47))
- feat(hddolby): 新增 HDDolby 支持两步验证（Cookie + 详情页解析）- feat: 支持用户统计页面导出分享数据截图，支持模糊站点logo、名称、用户名等自定义项 - refactor(parser): 统一 NexusPHP 详情页解析配置到 SiteDefinition - feat(discount): 搜索结果页支持可配置的 DiscountMapping - docs: 更新开发指南，添加持久化限流和解析配置说明

## [0.7.0] - 2026-01-31

### CI/CD

- Add dependabot auto-merge workflow with safety checks
- Add dependabot auto-merge workflow with safety checks ([#45](https://github.com/sunerpy/pt-tools/pull/45))
- Bump actions/setup-go from 5 to 6
  Bumps [actions/setup-go](https://github.com/actions/setup-go) from 5 to 6. - [Release notes](https://github.com/actions/setup-go/releases) - [Commits](https://github.com/actions/setup-go/compare/v5...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/setup-go
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/setup-node from 4 to 6
  Bumps [actions/setup-node](https://github.com/actions/setup-node) from 4 to 6. - [Release notes](https://github.com/actions/setup-node/releases) - [Commits](https://github.com/actions/setup-node/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/setup-node
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/download-artifact from 4 to 7
  Bumps [actions/download-artifact](https://github.com/actions/download-artifact) from 4 to 7. - [Release notes](https://github.com/actions/download-artifact/releases) - [Commits](https://github.com/actions/download-artifact/compare/v4...v7)

      ---
      updated-dependencies:
      - dependency-name: actions/download-artifact
       dependency-version: '7'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/cache from 4 to 5
  Bumps [actions/cache](https://github.com/actions/cache) from 4 to 5. - [Release notes](https://github.com/actions/cache/releases) - [Changelog](https://github.com/actions/cache/blob/main/RELEASES.md) - [Commits](https://github.com/actions/cache/compare/v4...v5)

      ---
      updated-dependencies:
      - dependency-name: actions/cache
       dependency-version: '5'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/checkout from 4 to 6
  Bumps [actions/checkout](https://github.com/actions/checkout) from 4 to 6. - [Release notes](https://github.com/actions/checkout/releases) - [Changelog](https://github.com/actions/checkout/blob/main/CHANGELOG.md) - [Commits](https://github.com/actions/checkout/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/checkout
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

### Dependencies (Frontend)

- **pnpm**: Bump vue from 3.5.26 to 3.5.27 in /web/frontend
  Bumps [vue](https://github.com/vuejs/core) from 3.5.26 to 3.5.27. - [Release notes](https://github.com/vuejs/core/releases) - [Changelog](https://github.com/vuejs/core/blob/main/CHANGELOG.md) - [Commits](https://github.com/vuejs/core/compare/v3.5.26...v3.5.27)

      ---
      updated-dependencies:
      - dependency-name: vue
       dependency-version: 3.5.27
       dependency-type: direct:production
       update-type: version-update:semver-patch
      ...

- **pnpm**: Bump oxlint from 1.39.0 to 1.42.0 in /web/frontend
  Bumps [oxlint](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxlint) from 1.39.0 to 1.42.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxlint/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxlint_v1.42.0/npm/oxlint)

      ---
      updated-dependencies:
      - dependency-name: oxlint
       dependency-version: 1.42.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump oxfmt from 0.24.0 to 0.27.0 in /web/frontend ([#37](https://github.com/sunerpy/pt-tools/issues/37)) ([#37](https://github.com/sunerpy/pt-tools/pull/37))
  Bumps [oxfmt](https://github.com/oxc-project/oxc/tree/HEAD/npm/oxfmt) from 0.24.0 to 0.27.0. - [Release notes](https://github.com/oxc-project/oxc/releases) - [Changelog](https://github.com/oxc-project/oxc/blob/main/npm/oxfmt/CHANGELOG.md) - [Commits](https://github.com/oxc-project/oxc/commits/oxfmt_v0.27.0/npm/oxfmt)

      ---
      updated-dependencies:
      - dependency-name: oxfmt
       dependency-version: 0.27.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

### Features

- **frontend**: 新增用户数据导出分享功能
- 新增 UserDataExport.vue 组件，支持 Canvas 渲染生成分享图片 - 支持导出总上传/下载、分享率、魔力值、做种数等汇总统计 - 支持展示各站点详情：用户名、上传下载量、魔力值、入站时长 - 隐私保护：支持模糊用户名、站点名和站点图标（马赛克效果）- 6 种预设主题配色 + 自定义颜色选择器 - 支持下载 PNG 图片和复制到剪贴板 - 可自由选择要展示的站点
- **frontend**: 新增用户数据导出分享功能 ([#46](https://github.com/sunerpy/pt-tools/pull/46))
- 新增 UserDataExport.vue 组件，支持 Canvas 渲染生成分享图片 - 支持导出总上传/下载、分享率、魔力值、做种数等汇总统计 - 支持展示各站点详情：用户名、上传下载量、魔力值、入站时长 - 隐私保护：支持模糊用户名、站点名和站点图标（马赛克效果）- 支持下载 PNG 图片和复制到剪贴板 - 可自由选择要展示的站点

## [0.6.0] - 2026-01-30

### Bug Fixes

- Downloader sync bugs - RSS subscription sync + auto-enable on set default
- BatchUpdateSiteDownloader now also updates associated RSS subscriptions' downloader_id - setDefaultDownloader automatically enables the downloader when set as default

      Both fixes include corresponding tests.

### Features

- 站点配置统一化与下载器增强
- 简化新增站点配置，修复未配置qbit下载器的错误，增加tg交流群 ([#42](https://github.com/sunerpy/pt-tools/pull/42))
- 修复未配置qbittorrent下载器时跳过站点的问题 - 统一站点配置源，简化新站点添加流程，新增站点只需创建 definitions/.go 文件 - 前端禁用不可用站点并同步数据库状态 - 新增tg交流群

### Miscellaneous

- **build**: 更新 Go 版本至 1.25.6
- 统一构建环境中的 Go 版本 - 确保与 Docker 构建镜像版本一致

## [0.5.0] - 2026-01-24

### Features

- **web**: 增加版本一键自动升级功能
- 新增运行时环境检测与升级状态接口 - 实现 Web 界面触发的二进制自动升级流程 - 支持下载进度跟踪与取消操作 - 前端集成升级控制与状态展示逻辑

## [0.4.2] - 2026-01-24

### Features

- **downloader**: 增强下载器连接检查与错误提示
- 优化 qBittorrent 和 Transmission 的连接错误处理 - 添加详细的中文错误信息和日志记录 - 前端校验下载器表单必填字段并高亮显示状态

### Miscellaneous

- **build**: 切换 changelog 格式化工具至 oxfmt
- 移除 dprint 相关配置与使用 - 使用 oxfmt 替代 dprint 进行 markdown 格式化

## [0.4.1] - 2026-01-24

### Bug Fixes

- **downloader**: 去除 URL 尾部斜杠并优化下载器检查逻辑
- 为 qBittorrent 和 Transmission 的 GetURL 方法添加去除尾斜杠处理 - 改进 downloaderHealthCheck 接口实现，支持真正的连接测试 - 增强错误提示信息，区分不同类型下载器的健康状态

### Miscellaneous

- **frontend**: 使用oxc oxfmt 和 oxlint 并更新 Makefile
- 更改前端格式化工具为 oxfmt，调整 CI 中的格式检查步骤 - 引入 .oxfmtrc.json 配置文件并移除旧的 dprint 配置 - 更新 tsconfig.json、vite.config.ts 及多个 Vue 文件中的语法（主要是添加分号）- 调整 cliff.toml 以支持提交正文内容显示 - 添加 pre-commit 钩子配置支持 fmt 和 lint 命令
- **build**: 优化 release.yml 中的文件重命名逻辑以支持 Windows 可执行文件
- 区分处理 `.exe` 文件和非 `.exe` 文件 - 确保 Windows 平台下保留可执行文件扩展名 - 统一压缩前的临时目录结构操作
- **build**: 调整二进制打包方式以支持 latest 版本下载
- 移除文件名中的版本标签 - 更新 release workflow 中的下载链接为 latest 地址 - 便于用户通过固定链接获取最新构建产物
- **build**: 增强发布工作流中的标签验证与变量引用安全性
- 添加输入标签格式校验，确保符合语义化版本规范 - 优化构建与打包命令中的变量传递方式

## [0.4.0] - 2026-01-19

### Features

- **version**: 增加版本检查功能支持检测 GitHub 新版本并提供更新提醒
- 新增 version/checker 包实现 GitHub Releases 检查逻辑 - 支持语义化版本解析和比较 - 提供 API 接口 /api/version 和 /api/version/check - 前端集成版本检查组件和状态管理 - 支持通过代理获取更新及版本忽略功能

## [0.3.5] - 2026-01-18

### Bug Fixes

- **site**: 修复 HDDolby 种子选择器并优化时间解析逻辑
- 新增对 HDDolby 站点种子列表各项属性的选择器定义 - 改进 NexusPHP 驱动，支持从 onmouseover 属性中提取折扣结束时间 - 添加针对不同站点的折扣时间解析测试用例

## [0.3.4] - 2026-01-18

### Bug Fixes

- **scheduler**: 修复 Manager 事件监听器导致的数据竞态
- 添加 stopped 标志和 eventCancel 用于优雅关闭事件监听 goroutine - StopAll() 现在会设置 stopped=true 并调用 eventCancel() 终止监听 - 事件监听 goroutine 检查 stopped 标志，防止访问已关闭资源 - rss 命令执行后清理 scheduler Manager - 添加 defer m.StopAll() 确保后台 goroutine 正确退出

### Features

- **scheduler**: 优化免费结束监控器的并发处理逻辑
- 防止独立定时器与周期检查协程重复处理相同任务 - 提升系统在某些场景下的稳定性与数据一致性

### Miscellaneous

- **build**: 调整 Makefile 和格式化配置以支持 dprint 工具
- **build**: 优化 CI 流程
- 更新 README 中的 Go 版本标识 - 调整覆盖率上传 artifact 命名规则 - 优化 CI 成功检查逻辑，明确依赖任务结果判断
- **build**: 更新 golangci-lint 安装方式并升级 pnpm 版本
- 使用 go install 替代 GitHub Action 安装 golangci-lint - 将 pnpm 版本从 9 升级至 10
- **ci**: 增加前端构建任务并优化 CI 流程
- 新增独立的 frontend-build job 处理前端构建和检查 - 前端产物通过 artifact 在各 job 间传递 - 移除原有的 frontend-checks job

### Testing

- **site**: 增加测试中的错误处理
- 在多个测试函数中添加缺失的 return 语句以避免继续执行无效逻辑 - 修正部分测试断言和条件判断顺序，确保测试更稳定可靠

## [0.3.2] - 2026-01-17

### Bug Fixes

- **scheduler**: 修复种子被下载器删除后的状态处理逻辑
- 检测到种子不存在时自动标记任务为完成并清空下载器任务ID - 更新前端任务列表显示“已删除”状态 - 优化日志提示信息，区分不同错误原因

## [0.3.0] - 2026-01-17

### CI/CD

- Bump actions/upload-artifact from 4 to 6
  Bumps [actions/upload-artifact](https://github.com/actions/upload-artifact) from 4 to 6. - [Release notes](https://github.com/actions/upload-artifact/releases) - [Commits](https://github.com/actions/upload-artifact/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/upload-artifact
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/setup-node from 4 to 6
  Bumps [actions/setup-node](https://github.com/actions/setup-node) from 4 to 6. - [Release notes](https://github.com/actions/setup-node/releases) - [Commits](https://github.com/actions/setup-node/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/setup-node
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/setup-go from 4 to 6
  Bumps [actions/setup-go](https://github.com/actions/setup-go) from 4 to 6. - [Release notes](https://github.com/actions/setup-go/releases) - [Commits](https://github.com/actions/setup-go/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/setup-go
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/checkout from 4 to 6
  Bumps [actions/checkout](https://github.com/actions/checkout) from 4 to 6. - [Release notes](https://github.com/actions/checkout/releases) - [Changelog](https://github.com/actions/checkout/blob/main/CHANGELOG.md) - [Commits](https://github.com/actions/checkout/compare/v4...v6)

      ---
      updated-dependencies:
      - dependency-name: actions/checkout
       dependency-version: '6'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump actions/download-artifact from 4 to 7
  Bumps [actions/download-artifact](https://github.com/actions/download-artifact) from 4 to 7. - [Release notes](https://github.com/actions/download-artifact/releases) - [Commits](https://github.com/actions/download-artifact/compare/v4...v7)

      ---
      updated-dependencies:
      - dependency-name: actions/download-artifact
       dependency-version: '7'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump docker/setup-buildx-action from 2 to 3
  Bumps [docker/setup-buildx-action](https://github.com/docker/setup-buildx-action) from 2 to 3. - [Release notes](https://github.com/docker/setup-buildx-action/releases) - [Commits](https://github.com/docker/setup-buildx-action/compare/v2...v3)

      ---
      updated-dependencies:
      - dependency-name: docker/setup-buildx-action
       dependency-version: '3'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

- Bump docker/login-action from 2 to 3
  Bumps [docker/login-action](https://github.com/docker/login-action) from 2 to 3. - [Release notes](https://github.com/docker/login-action/releases) - [Commits](https://github.com/docker/login-action/compare/v2...v3)

      ---
      updated-dependencies:
      - dependency-name: docker/login-action
       dependency-version: '3'
       dependency-type: direct:production
       update-type: version-update:semver-major
      ...

### Dependencies (Frontend)

- **pnpm**: Bump globals from 16.5.0 to 17.0.0 in /web/frontend
  Bumps [globals](https://github.com/sindresorhus/globals) from 16.5.0 to 17.0.0. - [Release notes](https://github.com/sindresorhus/globals/releases) - [Commits](https://github.com/sindresorhus/globals/compare/v16.5.0...v17.0.0)

      ---
      updated-dependencies:
      - dependency-name: globals
       dependency-version: 17.0.0
       dependency-type: direct:development
       update-type: version-update:semver-major
      ...

- **pnpm**: Bump @types/node from 24.10.7 to 25.0.7 in /web/frontend
  Bumps [@types/node](https://github.com/DefinitelyTyped/DefinitelyTyped/tree/HEAD/types/node) from 24.10.7 to 25.0.7. - [Release notes](https://github.com/DefinitelyTyped/DefinitelyTyped/releases) - [Commits](https://github.com/DefinitelyTyped/DefinitelyTyped/commits/HEAD/types/node)

      ---
      updated-dependencies:
      - dependency-name: "@types/node"
       dependency-version: 25.0.7
       dependency-type: direct:development
       update-type: version-update:semver-major
      ...

- **pnpm**: Bump @typescript-eslint/parser in /web/frontend
  Bumps [@typescript-eslint/parser](https://github.com/typescript-eslint/typescript-eslint/tree/HEAD/packages/parser) from 8.52.0 to 8.53.0. - [Release notes](https://github.com/typescript-eslint/typescript-eslint/releases) - [Changelog](https://github.com/typescript-eslint/typescript-eslint/blob/main/packages/parser/CHANGELOG.md) - [Commits](https://github.com/typescript-eslint/typescript-eslint/commits/v8.53.0/packages/parser)

      ---
      updated-dependencies:
      - dependency-name: "@typescript-eslint/parser"
       dependency-version: 8.53.0
       dependency-type: direct:development
       update-type: version-update:semver-minor
      ...

- **pnpm**: Bump vitest from 3.2.4 to 4.0.17 in /web/frontend
  Bumps [vitest](https://github.com/vitest-dev/vitest/tree/HEAD/packages/vitest) from 3.2.4 to 4.0.17. - [Release notes](https://github.com/vitest-dev/vitest/releases) - [Commits](https://github.com/vitest-dev/vitest/commits/v4.0.17/packages/vitest)

      ---
      updated-dependencies:
      - dependency-name: vitest
       dependency-version: 4.0.17
       dependency-type: direct:development
       update-type: version-update:semver-major
      ...

### Dependencies (Go)

- **go**: Bump golang.org/x/sys from 0.39.0 to 0.40.0
  Bumps [golang.org/x/sys](https://github.com/golang/sys) from 0.39.0 to 0.40.0. - [Commits](https://github.com/golang/sys/compare/v0.39.0...v0.40.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/sys
       dependency-version: 0.40.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/text from 0.32.0 to 0.33.0
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.32.0 to 0.33.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.32.0...v0.33.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.33.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

- **go**: Bump golang.org/x/text from 0.32.0 to 0.33.0
  Bumps [golang.org/x/text](https://github.com/golang/text) from 0.32.0 to 0.33.0. - [Release notes](https://github.com/golang/text/releases) - [Commits](https://github.com/golang/text/compare/v0.32.0...v0.33.0)

      ---
      updated-dependencies:
      - dependency-name: golang.org/x/text
       dependency-version: 0.33.0
       dependency-type: direct:production
       update-type: version-update:semver-minor
      ...

### Features

- **task**: 实现免费种子到期自动暂停功能
- 新增 `DownloaderInfo` 结构体及 `GetDownloaderForRSS` 方法，支持获取下载器状态 - 优化任务监控机制，确保免费时间结束时未完成的任务能自动切换至暂停状态

### Miscellaneous

- **frontend**: 更新 pnpm 锁定文件中的依赖版本和 libc 支持
- **build**: 调整 GitHub Actions 触发条件为仅标签推送时更新 CHANGELOG.md
- 移除对 main 分支的监听限制 - 改为只在 v* 标签推送时触发工作流

## [0.2.0] - 2026-01-11

### Bug Fixes

- 修复构建错误
- 修复前端模板构建错误
- 修复构建错误

### Features

- 支持多下载器(qbittorrent,transmission),支持规则过滤，多站点搜索与用户信息聚合，统一接口与文档设计
- 引入 UnifiedPTSite 统一接口 - 新增多站点用户信息聚合（上传/下载/做种）与并发搜索（去重、排序）- 新增 Transmission 下载器支持 - Web 端支持动态站点搜索 - 增强配置管理：ConfigStore.SyncSites、RSS 过滤规则、运行时日志级别 - 废弃旧泛型实现，统一错误处理
- 支持多下载器(qbittorrent,transmission),支持规则过滤，多站点搜索与用户信息聚合，统一接口与文档设计 ([#4](https://github.com/sunerpy/pt-tools/pull/4))

## [0.1.6] - 2025-12-25

### Bug Fixes

- **frontend**: 修复 RSS 相关空值问题
- 修复添加 RSS 时可能出现的空数组访问问题 - 改进重复 RSS URL 检查逻辑，避免空值错误

## [0.1.5] - 2025-12-22

### Bug Fixes

- **internal**: 优化种子过期处理逻辑

## [0.1.4] - 2025-12-22

### Bug Fixes

- **api**: 修复页面添加rss订阅时响应较慢和添加失败的问题
- 前端修正 RSS ID 类型从 string 为 number，保持前后端一致 - 增加前端本地去重判断，提升用户体验 - 所有 RSS 相关操作增加详细日志记录

### Features

- **release**: 优化发布流程,优化release页面内容展示
  使用标准化的 changelog 生成与 Docker 镜像推送逻辑，并修复文件打包路径问题。

## [0.1.3] - 2025-12-16

### Bug Fixes

- **internal**: 站点初始化失败时返回错误并跳过该站点
  修复了 MTEAM、HDSKY 和 CMCT 站点实现中 NewXxxImpl 函数的错误处理逻辑

### Build

- **workflow**: 添加前端构建步骤到release工作流

### Documentation

- **readme**: 更新 README 文档内容与结构
- 补充支持站点列表及认证方式说明 - 完善 Web 配置页面各模块的参数说明

### Features

- **web**: 使用vue3改写前端页面
  在 Dockerfile 中新增前端构建阶段，使用vue3改写页面。

## [0.1.1] - 2025-11-22

### Bug Fixes

- 修复windows下种子保存路径识别错误的问题

## [0.1.0] - 2025-11-17

### Documentation

- **docker**: 移除 Docker 时区设置说明

### Features

- 重构配置系统，新增 Web 管理界面与多项功能优化
- 改用 SQLite 存储配置，移除 viper 依赖 - 新增 Web 管理界面及静态资源，支持密码重置与任务分页 - 引入 TorrentInfo.IsFree、重试计数、错误记录等字段，优化任务列表展示 - 统一工作目录常量，增强站点配置校验，简化 Docker 单目录挂载 - 调整 UI 样式，移除废弃配置与命令，更新 Go 1.25.2 与文档

## [0.0.17] - 2025-07-02

### Bug Fixes

- **docker**: 为添加的用户设置 HOME 环境变量
- 在创建用户时使用 -h 参数指定 HOME 目录 - 解决了pt-tools工作目录错误的问题

## [0.0.16] - 2025-07-02

### Features

- **docker**: 添加环境变量配置并优化容器启动脚本
- 在 README.md 中添加环境变量配置说明，包括 PUID、PGID 和 TZ - 修改 docker-entrypoint.sh，优化 /app 目录权限设置，忽略只读挂载目录的错误

## [0.0.15] - 2025-07-02

### Documentation

- **docker**: 更新 README 中的容器交互命令
- 将 docker exec 命令中的 /bin/bash 改为 /bin/sh
- 更新 README.md 中的项目描述

### Features

- **docker**: 优化 Docker 构建和运行时环境
- 添加 gosu 工具，用于在非 root 用户下运行应用 - 在构建过程中添加 ca-certificates、dpkg 和 gnupg 依赖 - 通过环境变量设置 PUID 和 PGUID，默认为 1000 - 将用户创建和权限设置移至初始化脚本中 - 修改启动命令，使用 gosu 切换到目标用户运行应用 - 优化 Makefile 中的构建命令

## [0.0.14] - 2025-07-02

### Features

- **docker**: 添加 Docker 支持并优化配置流程
- 新增 Dockerfile 和 docker-entrypoint.sh 文件，实现 Docker 化部署 - 更新 Makefile，添加 HTTP_PROXY 等代理变量支持 - 修改 README.md，增加 Docker 部署说明 - 重构 config_init.go，优化配置目录初始化逻辑 - 更新 hooks.go，添加对下载目录的检查和初始化 - 调整 root.go，延迟配置文件加载到程序运行时 - 修改 viper.go，增加对默认配置文件路径的支持

## [0.0.13] - 2025-07-02

### Features

- **run**: 添加程序互斥锁功能
- 实现了 acquireLockOrExit 函数来创建和加锁锁文件 - 在 runCmdFunc 中添加了锁文件的创建和释放逻辑

### Refactor

- **run**: 重构互斥锁实现，支持跨平台
- 移除原有直接使用 unix.Flock 的实现 - 新增 utils 包下的 Locker 接口和具体实现 - 实现了 Unix 和 Windows 平台的锁机制 - 优化了错误处理和资源释放

## [0.0.12] - 2025-07-01

### Features

- **site**: 添加种子信息缓存并优化下载流程
- 新增 bigcache 作为种子信息缓存，提高重复请求的处理效率 - 优化下载工作器中的日志输出，提高错误信息的可读性 - 在下载路径中使用清理后的标题，避免特殊字符导致的文件名错误 - 允许 Collector 重新访问已爬取的 URL

## [0.0.11] - 2025-07-01

### Build

- 更新 Go 依赖至最新版本
- 将 Go 语言版本从 1.23.1 升级到 1.24.3 - 更新多个依赖库至最新版本 - 修复非免费种子误下载的问题
- 更新 Go 依赖至最新版本
- 将 Go 语言版本从 1.23.1 升级到 1.24.3 - 更新多个依赖库至最新版本 - 修复非免费种子误下载的问题

## [0.0.10] - 2025-07-01

### Features

- **internal**: 优化种子处理逻辑并添加过期检查
- 新增 processSingleTorrent 函数，用于独立处理每个种子文件 - 添加种子过期检查逻辑，标记并删除过期种子 - 优化已推送种子的处理流程，避免重复推送
- **internal**: 优化种子处理逻辑并添加过期检查
- 新增 processSingleTorrent 函数，用于独立处理每个种子文件 - 添加种子过期检查逻辑，标记并删除过期种子 - 优化已推送种子的处理流程，避免重复推送

## [0.0.9] - 2025-04-06

### Build

- **ci**: 升级 GitHub Actions 依赖版本
- 将 actions/checkout 从 v3 升级到 v4 - 将 actions/upload-artifact 从 v3 升级到 v4 - 将 actions/download-artifact 从 v3 升级到 v4

## [0.0.8] - 2025-04-06

### Features

- **qbit**: 添加请求自动重试机制并处理禁止访问错误

## [0.0.7] - 2024-12-06

### Refactor

- **rss**: 优化 RSS 任务执行间隔和日志处理
- 新增 getInterval 函数，用于获取 RSS 任务的执行间隔 - 使用全局配置中的默认间隔作为备用 - 优化日志记录，将 Fatal 改为 Error，避免程序意外退出 - 添加信号量控制，确保数据库事务的原子性 - 更新 go.mod 和 go.sum，添加 golang.org/x/sync 依赖

## [0.0.6] - 2024-12-05

### Features

- **log**: 重构日志系统并优化输出格式
- 重构了全局日志初始化和访问方式 - 优化了日志输出格式，增加了更多详细信息 - 调整了日志级别和输出方式 - 修复了一些日志相关的错误处理

## [0.0.5] - 2024-12-05

### Features

- **cmd**: 改进多个子命令描述和逻辑
- 为 `config` 命令更新了描述，简化并增强了帮助信息 - 为 `config init` 添加示例和详细说明 - 增强 `db` 命令，添加 `PersistentPreRun` 以确保配置检查 - 修改 `db init` 和 `db backup` 的描述及运行逻辑，增加用户提示和错误处理 - 改进 `task` 和 `task list` 命令的描述，补充示例，完善输出信息 - 改进配置和日志初始化流程的错误处理

## [0.0.4] - 2024-12-05

### Bug Fixes

- 禁用CGO编译
- 禁用CGO,以支持二进制文件独立运行

## [0.0.3] - 2024-12-04

### Documentation

- **README**: 更新文档快速部署和使用 pt-tools
- 新增一键部署脚本说明 - 添加下载最新 Release 的详细步骤 - 补充快速开始部分，包括初始化配置和运行方法 - 更新 GitHub 仓库链接 - 修正许可证链接
- **README**: 更新 pt-tools 安装命令

### Features

- **site**: 添加对 CMCT 站点的支持
- 新增 CMCT 站点的配置和解析逻辑 - 实现 CMCT 站点的 RSS 订阅和种子下载功能 - 优化站点配置结构，支持更多站点类型 - 重构部分代码以提高可扩展性和可维护性 - 修改release压缩包内的二进制文件名统一为pt-tools - 在全局配置中增加 torrent_size_gb 选项，用于设置默认的下载种子大小限制 - 更新站点配置初始化和处理逻辑

## [0.0.2] - 2024-12-04

### Features

- 添加自动下载安装脚本并优化相关功能
- 新增 download.sh 脚本，实现自动检测平台并下载安装最新版本 pt-tools - 优化 Makefile 中的 upx-binaries 目标，增加对 windows-*.exe 文件的判断 - 修复 MTTorrentDetail.CanbeFinished 方法，增加对 DiscountEndTime 为空的判断 - 优化 CanbeFinished 方法错误日志，增加 tid 信息

## [0.0.1] - 2024-12-04

### CI/CD

- **release**: 重构 GitHub Actions 工作流
- 更新工作流名称和步骤，增加 Docker 镜像构建和推送 - 移除不必要的环境变量和条件判断 - 简化二进制文件构建和打包流程 - 更新 Dockerfile，增加配置文件路径和调整ENTRYPOINT - 重构 Makefile，支持多平台构建和 UPX 压缩 - 更新 README，优化命令行用法说明 - 在 README.md 中新增配置说明部分，详细介绍配置文件结构和示例 - 新增 config.toml 文件，提供默认配置示例 - 更新 config.go 和 zap.go，调整配置结构和默认日志配置 - 在 Dockerfile 中添加构建环境和基础镜像的参数 - 实现本地和远程构建的逻辑区分 - 优化 Makefile 中的构建命令 - 添加 upx-binaries 目标，使用 UPX 压缩二进制文件 - 增加 package-binaries 目标，将二进制文件打包成 tar.gz 或 zip 格式 - 优化 build-binaries 目标，增加对不同操作系统和架构的支持 - 合并构建、压缩和打包二进制文件的步骤 - 添加 TAG 变量以支持自定义版本标签 - 在 Dockerfile 和 Makefile 中添加构建参数，用于设置版本信息 - 更新 Go 构建命令，将版本信息编译到可执行文件中 - 重构配置文件，增加全局配置和站点配置结构 - 新增 version 命令，用于显示版本信息

---

_Generated by [git-cliff](https://github.com/orhun/git-cliff)_
