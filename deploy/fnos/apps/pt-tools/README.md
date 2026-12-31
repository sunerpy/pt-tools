# pt-tools

PT 站点自动化管理：刷流（直接读站点的种子列表，不用配置 RSS）、RSS 自动下载、多站点搜索与数据统计、签到、登录保号提醒，统一管理 qBittorrent 和 Transmission，支持 QQ 与 Telegram ChatOps。

- 上游：https://github.com/sunerpy/pt-tools
- 文档：https://firlab.app/pt-tools/
- 默认端口 8080，默认账号 admin / adminadmin
- 数据目录映射到容器的 `/app/.pt-tools`，其中的 `secret.key` 请备份
