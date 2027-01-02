import type { AuthMethod, PageType, SiteSchema } from "./types";

export interface KnownSite {
  id: string;
  name: string;
  domains: string[];
  schema: SiteSchema;
  authMethod: AuthMethod;
  cookieNames: string[];
  /**
   * cookieNames 只是一个会话 Cookie（PHP session 这类）：没登录、只打开过站点也会下发，认出来只说明有会话，
   * 不说明登录着。这样的站点认出了也按「待验证」处理，同步时由 pt-tools 先拿它登录一次、登录上了才保存。
   */
  sessionCookie?: boolean;
  syncField: "cookie" | "api_key" | "passkey";
}

export const KNOWN_SITES: KnownSite[] = [
  {
    id: "hdsky",
    name: "HDSky",
    domains: ["hdsky.me"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "springsunday",
    name: "SpringSunday",
    domains: ["springsunday.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    // SSD 已迁移到 PHP session 鉴权（session_name=SPRINGID），不再下发传统 NexusPHP 的
    // c_secure_uid / c_secure_pass / c_secure_tracker_ssl 三件套，因此只校验 SPRINGID。
    // SPRINGID 没登录打开站点也会有（issue #863：没账号也显示「有效」、被推进 pt-tools），要 pt-tools 验证过才算登录着。
    cookieNames: ["SPRINGID"],
    sessionCookie: true,
    syncField: "cookie",
  },
  {
    id: "mteam",
    name: "M-Team",
    domains: [
      "m-team.cc",
      "m-team.io",
      "kp.m-team.cc",
      "xp.m-team.cc",
      "ap.m-team.cc",
      "zp.m-team.io",
      "ob.m-team.cc",
      "next.m-team.cc",
    ],
    schema: "mTorrent",
    authMethod: "api_key",
    cookieNames: [],
    syncField: "api_key",
  },
  {
    id: "colapt",
    name: "ColaPT",
    domains: ["www.colapt.com", "api.colapt.com"],
    schema: "mTorrent",
    authMethod: "cookie_and_api_key",
    // 手动填写 API Key。保存 Cookie 会切换到只读模式，因此扩展不同步该会话。
    cookieNames: [],
    syncField: "api_key",
  },
  {
    id: "hddolby",
    name: "UHDDolby",
    domains: ["www.uhddolby.com"],
    schema: "HDDolby",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl", "c_secure_login"],
    syncField: "cookie",
  },
  {
    id: "novahd",
    name: "NovaHD",
    domains: ["pt.novahd.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ptlgs",
    name: "PTLGS",
    domains: ["ptlgs.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "zmpt",
    name: "ZmPT",
    domains: ["zmpt.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "rousipro",
    name: "Rousi Pro",
    domains: ["rousi.pro", "www.rousi.pro"],
    schema: "Rousi",
    authMethod: "passkey",
    cookieNames: [],
    syncField: "passkey",
  },
  {
    id: "agsvpt",
    name: "AGSVPT",
    domains: ["www.agsvpt.com", "new.agsvpt.cn", "pt.agsvpt.cn"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "xingyunge",
    name: "XingYunGe",
    domains: ["pt.xingyungept.org", "xingyunge.top", "pt.xingyungept.cn"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "mooko",
    name: "MooKo",
    domains: ["mooko.org"],
    schema: "Gazelle",
    authMethod: "cookie",
    cookieNames: ["session"],
    syncField: "cookie",
  },
  {
    id: "btschool",
    name: "BTSCHOOL",
    domains: ["pt.btschool.club", "pt.btschool.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "tangpt",
    name: "TangPT",
    domains: ["www.tangpt.top", "tangpt.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hdfans",
    name: "HDFans",
    domains: ["hdfans.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "soulvoice",
    name: "SoulVoice",
    domains: ["pt.soulvoice.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "52pt",
    name: "52PT",
    domains: ["52pt.site"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "lajidui",
    name: "lajidui",
    domains: ["pt.lajidui.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "1ptba",
    name: "1PTBar",
    domains: ["1ptba.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "audiences",
    name: "Audiences",
    domains: ["audiences.me"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "byrpt",
    name: "ByrPT",
    domains: ["byr.pt"],
    schema: "NexusPHP",
    authMethod: "cookie",
    // 2026-10 起 BYR 登录后是 auth_token（JWT，15 分钟）、refresh_token、session_id，没有 c_secure_* 三件套；
    // auth_token 过期后站点换发一对新的，pt-tools 那边会接着用换发后的（site/v2 的 SessionCookies）
    cookieNames: ["auth_token", "refresh_token", "session_id"],
    syncField: "cookie",
  },
  {
    id: "carpt",
    name: "CarPT",
    domains: ["carpt.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hdhome",
    name: "HDHome",
    domains: ["hdhome.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hdtime",
    name: "HDTime",
    domains: ["hdtime.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hxpt",
    name: "HXPT",
    domains: ["www.hxpt.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "lemonhd",
    name: "LemonHD",
    domains: ["lemonhd.net", "lemonhd.org", "lemonhd.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "myptcc",
    name: "MyptCC",
    domains: ["cc.mypt.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "opencd",
    name: "OpenCD",
    domains: ["open.cd", "www.open.cd"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "pt0ffcc",
    name: "Farmm",
    domains: ["pt.0ff.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ptlover",
    name: "PTLover",
    domains: ["www.ptlover.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ptskit",
    name: "PTSkit",
    domains: ["www.ptskit.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "pttime",
    name: "PTT",
    domains: ["www.pttime.org", "pttime.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "raingfh",
    name: "RainGFH",
    domains: ["raingfh.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "tmpt",
    name: "TMPT",
    domains: ["tmpt.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ubits",
    name: "UBits",
    domains: ["ubits.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "crabpt",
    name: "CrabPT",
    domains: ["crabpt.vip"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "gamegamept",
    name: "GameGamePT",
    domains: ["www.gamegamept.com", "gamegamept.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "dubhe",
    name: "Dubhe",
    domains: ["dubhe.site"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ptcafe",
    name: "PTCafe",
    domains: ["ptcafe.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "cyanbug",
    name: "CyanBug",
    domains: ["cyanbug.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "duckboobee",
    name: "DuckBoobee",
    domains: ["duckboobee.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "longpt",
    name: "LongPT",
    domains: ["longpt.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hdvideo",
    name: "HDVideo",
    domains: ["hdvideo.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "gtkpw",
    name: "GTKPW",
    domains: ["pt.gtkpw.xyz", "pt.gtk.pw", "pt.gtk.xyz", "t.myaltbox.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "nicept",
    name: "NicePT",
    domains: ["www.nicept.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ourbits",
    name: "OurBits",
    domains: ["ourbits.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    // OurBits 登录只设一个 ourbits_jwt（JWT，30 天到期），不再下发 c_secure_* 三件套；
    // 另有 Cloudflare 的 cf_clearance，同步时一起带上，但不算登录 Cookie。
    cookieNames: ["ourbits_jwt"],
    syncField: "cookie",
  },
  {
    id: "mua",
    name: "Mua",
    domains: ["mua.xloli.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "pandapt",
    name: "PandaPT",
    domains: ["pandapt.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ptfans",
    name: "PTFans",
    domains: ["ptfans.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "kamept",
    name: "KamePT",
    domains: ["kamept.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "ptchdbits",
    name: "PTCHDBits",
    domains: ["ptchdbits.co"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "pterclub",
    name: "PTerClub",
    domains: ["pterclub.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    // 猪猪 2026-11 换了站点自己写的程序（不再是 NexusPHP）：pt-tools 用「实验室接口」的存取令牌访问，
    // 令牌在站点「个人中心 → 安全设定 → 存取令牌」建立，扩展读不到，要在 pt-tools 里手动填；网页的登录态不是给程序用的。
    id: "piggo",
    name: "PigGo",
    domains: ["piggo.me"],
    schema: "PigGo",
    authMethod: "api_key",
    cookieNames: [],
    syncField: "api_key",
  },
  {
    id: "pthome",
    name: "PTHome",
    domains: ["pthome.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "baozi",
    name: "T-Baozi",
    domains: ["p.t-baozi.cc"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "keepfrds",
    name: "PT@KEEPFRDS",
    domains: ["pt.keepfrds.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "discfan",
    name: "DiscFan",
    domains: ["discfan.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "et8",
    name: "TCCF",
    domains: ["et8.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "eastgame",
    name: "TLFBits",
    domains: ["pt.eastgame.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "luckpt",
    name: "LuckPT",
    domains: ["pt.luckpt.de"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "qingwapt",
    name: "青蛙",
    domains: ["www.qingwapt.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "railgunpt",
    name: "RailgunPT",
    domains: ["bilibili.download"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hdarea",
    name: "HDArea",
    domains: ["hdarea.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "cspt",
    name: "财神",
    domains: ["cspt.top"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hhanclub",
    name: "HHCLUB",
    domains: ["hhanclub.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "u2dmhy",
    name: "U2分享園@動漫花園",
    domains: ["u2.dmhy.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    // U2 的登录 Cookie 只有 nexusphp_u2，没有 NexusPHP 的 c_secure_uid / c_secure_pass（issue #864：登录着也一直「待验证」）。
    // 社区脚本也只填这一个：github.com/Hastbin/u2_scripts 的 catch_magic.py，COOKIES = {'nexusphp_u2': ''}。
    cookieNames: ["nexusphp_u2"],
    syncField: "cookie",
  },
  {
    id: "ptzone",
    name: "PTzone",
    domains: ["ptzone.xyz"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "tjupt",
    name: "TJUPT",
    domains: ["tjupt.org", "www.tjupt.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "kufei",
    name: "库非",
    domains: ["kufei.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "xingtan",
    name: "杏坛",
    domains: ["xingtan.one"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "hdkylin",
    name: "HDKylin",
    domains: ["www.hdkyl.in"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "oshenpt",
    name: "OshenPT",
    domains: ["www.oshen.win"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    id: "kelu",
    name: "Kelu",
    domains: ["our.kelu.one"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    // IPTorrents 是站点自己写的程序（不是 NexusPHP）：登录 Cookie 是 uid 与 pass（SickGear、ruTorrent 的 IPTorrents 插件都按这两个认）。
    // 站内说明「IPTorrents has 5 domains」，换域名要重新登录；这里只登记 iptorrents.com（子域名也算），镜像域名没核实，不写。
    id: "iptorrents",
    name: "IPTorrents",
    domains: ["iptorrents.com"],
    schema: "IPTorrents",
    authMethod: "cookie",
    cookieNames: ["uid", "pass"],
    syncField: "cookie",
  },
  {
    // HDChina 重开的站点。样本没有带 Cookie，登录 Cookie 的名字没核实：认不出这三个时按新版 NexusPHP 的令牌认，
    // 再认不出就交给 pt-tools 先验证再保存（见 cookie-reader.ts）
    id: "hdwing",
    name: "HDWinG",
    domains: ["hdwing.org"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    // 高清城市（issue #1078）：改过路由的 NexusPHP，登录 Cookie 照上游的 c_secure_*（采集时浏览器里没有 cf_clearance）
    id: "hdcity",
    name: "HDCiTY",
    domains: ["hdcity.city", "hdcity.leniter.org", "hdcity.work"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    // 葡萄（上海交大）是很老的 NexusPHP：issue #931 采集到的 Cookie 是 c_secure_uid、c_secure_pass，另有 c_secure_ssl、
    // c_secure_login 两个偏好，没有 c_secure_tracker_ssl，所以只要求登录用的这两个
    id: "sjtu",
    name: "葡萄",
    domains: ["pt.sjtu.edu.cn"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass"],
    syncField: "cookie",
  },
  {
    // 烧包是新版 NexusPHP：issue #995 采集时登录后的浏览器里只有一个 c_secure_pass（新版登录只设这一个），
    // 没有 c_secure_uid、c_secure_tracker_ssl，所以只要求它
    id: "ptsbao",
    name: "烧包",
    domains: ["ptsbao.club"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_pass"],
    syncField: "cookie",
  },
  {
    // HDU 是改过的旧版 NexusPHP（UpxinPT）：issue #1028 采集时登录后的浏览器里有 c_secure_uid、c_secure_pass、
    // c_secure_tracker_ssl 这一套。pt.upxin.net 是站点自己只走 IPv4 的地址（详情页的直接下载链接给了它），在那边登录的也认
    id: "hdupt",
    name: "HDU",
    domains: ["pt.hdupt.com", "pt.upxin.net"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    // PT分享站是旧版 NexusPHP：issue #988 采集时登录后的浏览器里有 c_secure_uid、c_secure_pass、c_secure_tracker_ssl
    // （另有 c_secure_login、c_secure_ssl），按常见的三个认
    id: "itzmx",
    name: "PT分享站",
    domains: ["pt.itzmx.com"],
    schema: "NexusPHP",
    authMethod: "cookie",
    cookieNames: ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl"],
    syncField: "cookie",
  },
  {
    // Star-space 是站点自己写的程序 FireFly（不是 NexusPHP）：2026-11-30 登录后的浏览器里，ffid 是自己的用户编号，
    // ff1、ff2 是两段令牌，另有 PHPSESSID（整组一起同步）。只登记 star-space.net；PT-depiler 记的旧域名没在站点上核实，不写。
    id: "starspace",
    name: "Star-space",
    domains: ["star-space.net"],
    schema: "FireFly",
    authMethod: "cookie",
    cookieNames: ["ffid", "ff1", "ff2"],
    syncField: "cookie",
  },
  {
    id: "skyeysnow",
    name: "SkyeySnow",
    domains: ["www.skyey2.com"],
    schema: "SkyeySnow",
    authMethod: "cookie",
    cookieNames: [],
    syncField: "cookie",
  },
  {
    id: "skyeysnowalt",
    name: "SkyeySnow (skyeysnow.com)",
    domains: ["skyeysnow.com"],
    schema: "SkyeySnow",
    authMethod: "cookie",
    cookieNames: [],
    syncField: "cookie",
  },
  {
    // TTG 是站点自己的程序（页面像早年的 TBSource，不是 NexusPHP）。登录 Cookie 的名字没有核实（用户提交的采集包里
    // 没有 Cookie）：先按这一系程序常见的 uid、pass 认，认不出时按像登录用的 Cookie 整组交给 pt-tools 先验证再保存
    // （见 cookie-reader.ts）
    id: "ttg",
    name: "TTG",
    domains: ["totheglory.im"],
    schema: "TTG",
    authMethod: "cookie",
    cookieNames: ["uid", "pass"],
    syncField: "cookie",
  },
];

/**
 * 共用 NexusPHP 那套采集地址的架构（auto-collector 的 nexusPHPUrls）：一键采集会补采魔力值、规则、RSS、
 * 做种列表与脚本，在后台打开几个页面并下载一个种子文件。弹窗按它决定要不要写那句说明。
 */
export const NEXUS_FAMILY_SCHEMAS: SiteSchema[] = ["NexusPHP", "HDDolby", "Rousi"];

export const PAGE_PATTERNS: Array<{ pattern: RegExp; pageType: PageType }> = [
  // Promotion-filtered and H&R listings must precede the generic torrents.php rule.
  { pattern: /(?:torrents|browse)\.php\?[^"']*spstate=[1-9]/i, pageType: "search_free" },
  { pattern: /myhr\.php|hitandrun\.php/i, pageType: "hr" },
  { pattern: /torrents\.php|browse\.php/i, pageType: "search" },
  { pattern: /details\.php\?id=/i, pageType: "detail" },
  { pattern: /userdetails\.php\?id=/i, pageType: "userinfo" },
  { pattern: /\/rules\.php/i, pageType: "rules" },
  { pattern: /\/faq\.php/i, pageType: "faq" },
  { pattern: /login\.php|signup\.php/i, pageType: "index" },
  { pattern: /upload\.php/i, pageType: "index" },
  { pattern: /\/index\.php$|\/$/i, pageType: "index" },
  { pattern: /mybonus\.php/i, pageType: "bonus" },
  { pattern: /\/api\//i, pageType: "api_response" },
];

/**
 * IPv6 地址：完整写法、:: 简写、末尾带 IPv4 的、带网卡名的（fe80::1%eth0），带方括号的也认（方括号留着）。
 * 至少要有一组十六进制数：单独的「::」是 NexusPHP 标题里的分隔符（「站点 :: 首页」）。
 * 前后不能连着字母、数字、下划线或冒号：12:34:56 这类时间、CSS 的 ::before、C++ 的 std::string 都不算。
 */
const IPV6_PATTERN: RegExp = (() => {
  const h = "[0-9a-f]{1,4}";
  const v4 = "(?:25[0-5]|2[0-4]\\d|1?\\d?\\d)(?:\\.(?:25[0-5]|2[0-4]\\d|1?\\d?\\d)){3}";
  const forms = [
    `(?:${h}:){7}${h}`,
    `(?:${h}:){1,4}:${v4}`,
    `::(?:ffff(?::0{1,4})?:)?${v4}`,
    `(?:${h}:){1,6}:${h}`,
    `(?:${h}:){1,5}(?::${h}){1,2}`,
    `(?:${h}:){1,4}(?::${h}){1,3}`,
    `(?:${h}:){1,3}(?::${h}){1,4}`,
    `(?:${h}:){1,2}(?::${h}){1,5}`,
    `${h}:(?::${h}){1,6}`,
    `:(?::${h}){1,7}`,
    `(?:${h}:){1,7}:`,
  ];
  return new RegExp(`(?<![\\w:])(?:${forms.join("|")})(?:%[0-9a-z]+)?(?![\\w:])`, "gi");
})();

/** NexusPHP 的登录 Cookie：值按名字清 */
const C_SECURE_NAMES = ["c_secure_uid", "c_secure_pass", "c_secure_tracker_ssl", "c_secure_login"];
/** 实体写的引号 */
const C_SECURE_QUOTE = String.raw`(?:&quot;|&#0*34;|&#[xX]0*22;|&apos;|&#0*39;|&#[xX]0*27;)`;
/**
 * 值本身：到分号、空白、尖括号、引号、反引号、反斜杠为止（JSON 里转义的 \/ 算值里的），不以 , ) } ] 开头
 * （"c_secure_pass=",b="x" 的引号是字符串的收尾）。Cookie 值里可以有 &（ab&cd、页面里写成
 * ab&amp;cd），后面接着「名字=」、&#…、引号实体时是地址里的分隔符或收尾（c_secure_uid=42&sort=title、42&amp;sort=、V&quot;），
 * 值到此为止
 */
const C_SECURE_VALUE = String.raw`(?![,)}\]])(?:[^;\s<>"'\x60\\&]|\\\/|&amp;(?!quot;|apos;|#|[\w.%[\]-]{1,40}=)|&(?!amp;|quot;|apos;|lt;|gt;|#|[\w.%[\]-]{1,40}=))+`;

/**
 * c_secure_* 的值：引号（原样、实体、转义的 \" \'、\u0022、\x22，反引号）包着的整个换掉，引号里前后可以有空格；没有收尾引号时换到值的结尾。
 * 引号后面紧跟 + : ? | & ) , ; ] } 这类运算符、又不是「引号 值 引号」时是脚本里字符串的收尾（"c_secure_pass=" + encodeURIComponent(v)、
 * member?"c_secure_pass=":"guest"、"c_secure_pass="||x 原样留着；拼的是字面值时下面的规则只换值）；"+值" 这种引号里以 + 开头的
 * 值照样换掉
 */
/**
 * 引号后面的运算符之后不像一个引号包着的值。像值的是 6 个字符以上（不含空白、括号以外的分隔符号）、最后一个不是 +、再接（可以
 * 隔着空格的）收尾引号："+值"、"+Base64+中间也有加号=="、":值(v2)"、"&amp;值"。变量和表达式最后是「+ 引号」或者里面有 [ { 空格：
 * +user.pass+"、+String(user.id)+"、+session["user"]+"、||name;
 */
const C_SECURE_NOT_VALUE = String.raw`(?![^\s"'\x60<>[\]{}]{6,}(?<!\+)\s*["'\x60])`;

function cSecurePattern(name: string): RegExp {
  const q = C_SECURE_QUOTE;
  const v = C_SECURE_VALUE;
  return new RegExp(
    String.raw`${name}=\s*(?!(?:["'\x60]|\\["'])\s*(?:[+:?|),;\]}]|&(?![A-Za-z]+;|#))${C_SECURE_NOT_VALUE})` +
      String.raw`(?:${q}\s*${v}\s*${q}|"\s*${v}\s*"|'\s*${v}\s*'|\\"\s*${v}\s*\\"|\\'\s*${v}\s*\\'|` +
      String.raw`(\\u00(?:22|27)|\\x(?:22|27))\s*${v}\s*\1|\x60\s*${v}\s*\x60|(?:${q}|["']|\\["']|\\u00(?:22|27)|\\x(?:22|27))?${v})`,
    "gi",
  );
}

export const SENSITIVE_PATTERNS: Array<{ pattern: RegExp; replacement: string }> = [
  { pattern: /passkey=[a-f0-9]{16,}/gi, replacement: "passkey=REMOVED" },
  { pattern: /PHPSESSID=[a-f0-9]+/gi, replacement: "PHPSESSID=REMOVED" },
  ...C_SECURE_NAMES.map((name) => ({
    pattern: cSecurePattern(name),
    replacement: `${name}=REMOVED`,
  })),
  // 字符串拼接（"c_secure_pass="+"值"、`c_secure_pass=`+'值'）：只换值，引号和加号留着，脚本还能解析
  {
    pattern: new RegExp(
      String.raw`(c_secure_(?:uid|pass|tracker_ssl|login)=)((?:["'\x60]|\\["'])\s*\+\s*\\?["'\x60])` +
        C_SECURE_VALUE,
      "gi",
    ),
    replacement: "$1$2REMOVED",
  },
  // 值包在标签里（c_secure_pass=<b>值</b>、<code>值; path=/</code>、<a href="#">值</a>、<td>值</td>）：只换值，标签留着。
  // <br>、<hr>、<img> 这类空元素后面是下一行文字，<button>、<select> 里是控件的文字，都不是值；<textarea> 里是字段的值，照样换
  {
    pattern: new RegExp(
      String.raw`(c_secure_(?:uid|pass|tracker_ssl|login)=\s*)((?:<(?!(?:br|hr|img|input|wbr|meta|link|area|base|col|embed|source|track|param|button|select|option|svg)\b)[A-Za-z][\w-]{0,15}(?:\s[^<>]{0,100})?>\s*){1,3}(?:(?:${C_SECURE_QUOTE}|["'])\s*)?)` +
        C_SECURE_VALUE,
      "gi",
    ),
    replacement: "$1$2REMOVED",
  },
  { pattern: /[\w.-]+@[\w.-]+\.\w{2,}/g, replacement: "user@example.com" },
  // IPv6 放在 IPv4 前面：::ffff:192.0.2.1 这类整个换掉
  { pattern: IPV6_PATTERN, replacement: "::1" },
  { pattern: /\b(?:\d{1,3}\.){3}\d{1,3}\b/g, replacement: "127.0.0.1" },
  { pattern: /Bearer\s+[A-Za-z0-9_-]{32,}/g, replacement: "Bearer REMOVED" },
  { pattern: /invite[_-]?(?:code|link|url)[=:][^\s&"'<>]+/gi, replacement: "invite_code=REMOVED" },
  { pattern: /api[_-]?key=[^\s&"'<>]+/gi, replacement: "api_key=REMOVED" },
];

export const STORAGE_KEYS = {
  connection: "pt_tools_connection",
  sessions: "pt_tools_sessions",
  activeSessionId: "pt_tools_active_session_id",
  siteStatus: "pt_tools_site_status",
  tabStatusMap: "pt_tools_tab_status_map",
  autoSyncMap: "pt_tools_auto_sync_map",
  lastSyncMap: "pt_tools_last_sync_map",
  lastVisitMap: "pt_tools_last_visit_map",
  batchTabQueue: "pt_tools_batch_tab_queue",
  // 定时同步与 CookieCloud（M22）
  syncSchedule: "pt_tools_sync_schedule",
  syncHashMap: "pt_tools_sync_hash_map",
  // 被 pt-tools 验证拒绝的那组 Cookie 的指纹与原因：Cookie 没变就不再推（见 background/scheduled-sync）
  syncRejectedMap: "pt_tools_sync_rejected_map",
  syncRun: "pt_tools_sync_run",
  cookieCloudConfig: "pt_tools_cookiecloud_config",
  cookieCloudState: "pt_tools_cookiecloud_state",
  // 弹窗打开时先显示的上次结果（见 core/snapshots.ts）
  sitesSnapshot: "pt_tools_sites_snapshot",
  loginSnapshot: "pt_tools_login_snapshot",
} as const;

/**
 * Sites that should be SKIPPED during batch tab-open sync.
 * Per T0 spike (.sisyphus/evidence/task-0-mteam-spike.md STATUS=SKIPPED),
 * M-Team is treated as observe-only: cookie sync + backend probing still run,
 * but the extension does NOT open kp.m-team.cc tabs to refresh lastModifiedDate
 * because the force-open-tab path was never validated against M-Team's SPA.
 *
 * Add a site here only when its force-open-tab keepalive path is unverified or
 * known not to refresh server-side last-active timestamps.
 */
export const MTORRENT_DEGRADED_SITES: readonly string[] = ["mteam"] as const;

export const GITHUB_REPO = "sunerpy/pt-tools";
export const GITHUB_NEW_ISSUE_URL = `https://github.com/${GITHUB_REPO}/issues/new`;
