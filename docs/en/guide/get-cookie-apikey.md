# Cookies and API keys

This page explains how to obtain a site's credentials (a cookie, an API key or a passkey), which pt-tools needs before it can do anything with the site.

## The ways sites sign in

pt-tools supports three ways of authenticating with a site:

| Method      | Sites                                                    | Characteristics                                                                        | Recommended setup                                |
| ----------- | -------------------------------------------------------- | -------------------------------------------------------------------------------------- | ------------------------------------------------ |
| **Cookie**  | HDSky, SpringSunday, NovaHD                              | The traditional way; expires from time to time                                         | ✅ Synced automatically by the browser extension |
| **API key** | M-Team, ColaPT, UHDDolby (RSS key), PigGo (access token) | M-Team's and PigGo's last a long time; UHDDolby's RSS key expires after 30 to 180 days | Entered by hand                                  |
| **Passkey** | Rousi Pro (personal API key)                             | Valid for a long time                                                                  | Entered by hand                                  |

**For sites that use a cookie, the browser extension is strongly recommended.** It saves you copying and pasting by hand, and updates the cookie when it expires.

---

## Option 1: sync automatically with the browser extension (recommended)

Once you are signed in to a site, the **PT Tools Helper** browser extension sends its cookie to pt-tools in one click, **with no developer tools and no copying and pasting**.

The extension follows your browser's language; the labels below are its English ones.

### Installing the extension

**Edge: install it from the Edge Add-ons store (recommended; updates itself, but each release waits about a week for Microsoft's review)**

In Microsoft Edge, go to [Edge Add-ons](https://microsoftedge.microsoft.com/addons/detail/pt-tools-helper/pgicnjkmgenmjfhlclodbpbedjmojbea), search for "PT Tools Helper" and install it. The store is for Edge only; Chrome cannot install from it.

**Chrome or Edge: install it by hand (does not update itself)**

Firefox can only load it temporarily; the steps are in [Browser extension](browser-extension.md).

1. Download the latest `pt-tools-helper.zip` from [GitHub Releases](https://github.com/sunerpy/pt-tools/releases)
2. Unpack it into a folder you keep (do not delete it afterwards: the browser keeps reading it)
3. Open the browser's extensions page:
   - Chrome → `chrome://extensions`
   - Edge → `edge://extensions`
4. Turn on **Developer mode** at the top right
5. Click **Load unpacked** and choose the unpacked folder
6. The extension's icon appears in the toolbar (the same icon as pt-tools: a white seed with the letter p cut out of it, on a dark rounded square)
7. Click the icon for the first time and choose **🔓 Grant & Enable** to give it the permissions it needs

### Connecting to pt-tools

The extension needs pt-tools' address before it can sync cookies:

1. Click the extension's icon in the toolbar
2. In **Global Settings** at the bottom, fill in:
   - **pt-tools URL**: the address of your pt-tools service (such as `http://localhost:8080` or `http://192.168.1.100:8080`)
   - **Username (optional)**: your pt-tools user name
   - **Password (optional)**: your pt-tools password
3. Click **🔗 Test Connection** to check the connection
4. When it works, the extension shows "Connected to pt-tools. Settings saved."

> If pt-tools runs on another machine or in Docker, make sure the address you enter can be reached from this browser.

### Syncing one site's cookie

1. **Sign in** to the site in the browser as usual (HDSky, for example)
2. Click the extension's icon; it shows **✅ HDSky (NexusPHP)**
3. Check that the cookie status is **Valid**
4. Click **🔄 Sync Cookie to pt-tools**
5. A confirmation appears once the sync succeeds

After the sync, the site's cookie in pt-tools is updated; there is nothing to fill in in the pt-tools web interface.

### Syncing every site's cookie at once

If you are signed in to several sites, you can sync all their cookies in one go:

1. Click the extension's icon; its main page is **My sites**: every site with a cookie in the browser or enabled in pt-tools (the other built-in sites appear after Show all)
2. Each site shows its cookie status (Valid, Expiring Soon, Expired or Missing) and its keep-alive status in pt-tools
3. Click **Sync all** above the list to sync every site whose cookie is valid, or **Sync** on a row to sync only that site

> **Note**: sites that use an API key or a passkey (such as M-Team and Rousi Pro) have no Sync; their credentials are entered in pt-tools by hand.

### Turning on automatic sync

With automatic sync on, a cookie change is pushed to pt-tools whenever you visit the site in the browser:

1. Visit the site
2. Click the extension's icon
3. Turn on **Auto-sync Cookie**

From then on, every cookie update (signing in again, a refreshed cookie) is synced to pt-tools automatically. Syncs of the same site are at least 30 seconds apart, and each result is shown as a browser notification.

---

## Option 2: obtain the credentials by hand

If you would rather not install the extension, or the site uses an API key or a passkey, use the manual methods below.

### Cookie authentication

#### What a cookie is

A cookie is a small piece of data a website stores in the browser to keep you signed in. Sites recognise a signed-in user by the cookie.

**Sites**: HDSky, SpringSunday, NovaHD and the other sites that run NexusPHP.

### Getting it by hand in Chrome or Edge

**Step 1: sign in to the site**

Make sure you are signed in to the site and can browse its pages normally.

**Step 2: open the developer tools**

Open the developer tools in any of these ways:

- Press `F12`
- Press `Ctrl + Shift + I` (Windows/Linux) or `Cmd + Option + I` (Mac)
- Right-click an empty part of the page and choose Inspect

**Step 3: switch to the Network tab**

In the developer tools, click the Network tab at the top.

**Step 4: reload the page**

Press `F5` or click the browser's reload button, so the developer tools capture the requests.

**Step 5: choose a request and copy the cookie**

1. In the list of requests, click the first one (usually the page itself)
2. In the panel on the right, open the Headers tab
3. Scroll down to Request Headers
4. Find the `Cookie` field
5. Copy the whole value of the cookie (it is usually long and holds several key-value pairs)

**What a cookie looks like:**

```
c_secure_uid=xxxxx; c_secure_pass=xxxxx; c_secure_ssl=xxxxx; c_secure_tracker_ssl=xxxxx
```

### Getting it by hand in Firefox

**Steps 1 and 2**: as in Chrome; sign in to the site and press `F12` to open the developer tools.

**Step 3**: click the Network tab.

**Step 4**: reload the page.

**Step 5:**

1. Click any request
2. Under Headers on the right, find Request Headers
3. Copy the full value of the `Cookie` field

### Questions about cookies

**Q: How long does a cookie last?**

A: On most sites a cookie lasts between one and four weeks. With the extension and automatic sync on, cookie updates are pushed to pt-tools without any work on your part.

**Q: How can I make a cookie last longer?**

A: Visiting the site regularly refreshes the cookie. On some sites the "remember me" option makes it last longer. With the extension's automatic sync, the cookie is updated in pt-tools whenever you visit the site.

**Q: What do I do when the cookie has expired?**

A:

- With the extension: sign in to the site again; the extension notices and syncs the new cookie
- By hand: get the new cookie from the browser and update it in pt-tools

**Q: What should I watch out for when copying a cookie?**

A:

- Copy the complete cookie string; do not leave anything out
- Do not include the `Cookie:` prefix; copy only the value
- Do not add spaces or line breaks while copying

## API key authentication

### What an API key is

An API key is an access token the site generates for you. Compared with a cookie:

- **It lasts a long time**: it does not expire as often as a cookie
- **It can be revoked at any time**: if it leaks, you can generate a new one immediately

**Sites**: M-Team, ColaPT, UHDDolby (RSS key), PigGo (access token)

### Getting an M-Team API key

**Step 1: sign in to M-Team**

Sign in to M-Team in the browser.

**Step 2: open the security settings**

1. Click your avatar or user name at the top right
2. Choose Control panel (控制面板) or Settings
3. In the menu on the left, find Lab (实验室)
4. Click Access tokens (存取令牌)

**Step 3: generate an API key**

1. If you have no API key yet, click Create token (生成新令牌)
2. Give the token a name (such as `pt-tools`) so you remember what it is for
3. Confirm to generate it

**Step 4: copy the API key**

The API key is shown only once after it is generated. Copy it straight away and keep it somewhere safe.

**What an API key looks like:**

```
xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
```

### ColaPT

Enter your own ColaPT API key in **API Key / RSS Key**. Both the extension and CookieCloud skip cookie sync for this site. With only a key, pt-tools uses the mTorrent compatibility API. In [issue #1066](https://github.com/sunerpy/pt-tools/issues/1066), a key with read and download scopes returned `403 api_key_scope_denied`. Check permissions with the site if that happens.

To use read-only search and statistics, sign in through the browser and also enter the `reelcore_session` cookie in **Cookie (optional)**. pt-tools requires exactly one non-empty session cookie and stores only that cookie, encrypted. The settings still require an API key. In this mode pt-tools sends only session credentials. It does not sign in for you or try a different credential on failure. Leaving the cookie field blank preserves a saved session. To switch back, select **Clear cookie and use the compatibility API (清除 Cookie 并切回兼容接口)** and confirm. This clears the saved cookie immediately and leaves your other settings unchanged.

### Getting a Rousi Pro personal API key

Rousi Pro uses passkey authentication in pt-tools, but the field takes the site's personal API key, not the tracker passkey:

1. Sign in to Rousi Pro in a browser and open Account → API Key (账户 → API Key, `https://rousi.pro/account/api-key`).
2. Grant Read account profile (读取账户资料), Read and search torrents (读取与搜索种子) and Download torrents (下载种子); for automatic sign-in, also grant Sign in (执行签到).
3. Click Create API Key (创建 API Key). The key is shown only once, so copy it.
4. Enter it in the Passkey field of Rousi Pro's site details in pt-tools.

Each account has one personal API key, which other tools such as MoviePilot share. Rotating it revokes the old key in every tool at once, so replace it in pt-tools as well; changed permissions on an existing key take effect only after rotating it.

### Getting the UHDDolby RSS key

UHDDolby (HDDolby, 高清杜比, now at `www.uhddolby.com`) searches, downloads and reports user data through the site's API, and the API key is the RSSKEY from the RSS page:

1. Sign in to UHDDolby in a browser and open Control panel → RSS (控制面板 → RSS 订阅, `https://www.uhddolby.com/getrss.php`).
2. Choose how long the RSS link stays valid (RSS链接有效期; 90 days by default, at most 180) and generate the link.
3. Copy the RSSKEY the page shows and enter it in the API Key / RSS Key field of UHDDolby's site details in pt-tools.

- When the RSS link expires its RSSKEY stops working, and searching and downloading in pt-tools report that the API key (RSS key) is wrong or has expired. Generate a new one on the RSS page before it expires and replace it.
- The cookie is optional. It is used for bonus per hour, sign-in and downloads that only know the torrent ID, such as cross-seeding and transfers: the download addresses the site's API gives are only in search results, so when pt-tools only has the ID it downloads with the cookie, the same as clicking Download on the web page. Without a cookie there is no bonus per hour or sign-in, and downloading by ID only works for torrents in recent search results, so cross-seeding older torrents fails; everything else works. It is the cookie the browser extension syncs.
- The site enforces two-step verification. The first time the cookie is used from the network pt-tools runs on, the site may ask for a two-step code first; bonus per hour, sign-in and downloads by ID then fail with that reason, while searching, user data and downloads from search results or RSS go through the API and keep working.
- The site's API allows at most 50 requests an hour and blocks you for 4 hours after that; pt-tools stays within this limit. You can download at most 60 torrents an hour (100 for VIP); more gets you blacklisted for 4 hours.

### Getting a PigGo access token

PigGo (猪猪) moved to software of its own in 2026-11. pt-tools now signs in to the site's lab API (实验室接口) with an access token, and the cookie you used before no longer works:

1. Sign in to PigGo in a browser and open 个人中心 → 安全设定 (`https://piggo.me/usercp?tab=security`).
2. On the 存取令牌 row, click 建立存取令牌.
3. Copy the token (32 lowercase hexadecimal characters), enter it in the API Key field of PigGo's site details in pt-tools, save, and turn the site on.

- The token never expires and is as powerful as your password; delete it on the same page when you stop using it. If the site turns access tokens off, pt-tools reports that PigGo does not accept the token (猪猪不认这个存取令牌).
- The 在线调试 button on the same page opens the site's API documentation (`https://piggo.me/lab-api`), where you can try the token first.
- While a required notice on the site is unread, the API refuses every request; read the notice on the website and it works again.
- The lab API returns no promotion, H&R or price for torrents (checked on 2026-11-30), so pt-tools treats every PigGo torrent as a normal torrent. After upgrading, replace the old RSS feed address with a feed created on the website's 订阅管理 page; see the PigGo note in [Supported sites](../sites.md).

### Keeping an API key safe

1. **Never share it**: an API key is as good as your account password
2. **Revoke a leaked key at once**: if you suspect a leak, revoke the key on the site and generate a new one
3. **Rotate it**: replace the API key every few months
4. **Never commit it to a repository**: keep it in an environment variable or a separate configuration file

## Entering the credentials in pt-tools

### Way A: through the browser extension (recommended for cookie sites)

After the extension syncs a cookie, the site's credentials in pt-tools are **updated automatically**; there is nothing to do in the web interface. Make sure that:

1. The extension is connected to pt-tools (see [Connecting to pt-tools](#connecting-to-pt-tools) above)
2. You clicked Sync Cookie in the extension, or turned on automatic sync
3. The site is enabled in pt-tools' site list

### Way B: by hand in the web interface

1. Sign in to the pt-tools web interface
2. Open Sites → Site list (站点 → 站点列表) and click the Site settings and RSS (站点配置与 RSS 订阅) button on the site's row
3. On the Overview (概览) tab, turn on Enable site (启用站点)
4. Switch to the Credentials (凭据) tab and enter the cookie, API key or passkey
5. Click Save settings (保存配置) at the top of the page

> [!NOTE]
> A saved cookie is never shown again, for security; saving with the field empty keeps the stored value. API keys and passkeys show their current value and cannot be saved empty; to replace one, enter the new value.

### Checking the result

After saving, the Status (状态) column of the site list shows how the site is doing:

| Status                   | Meaning                                                                                               |
| ------------------------ | ----------------------------------------------------------------------------------------------------- |
| **OK (正常)**            | The site is available and the last login probe succeeded                                              |
| **Not probed (未探测)**  | No probe result yet: never probed, or login probing does not apply to this site                       |
| **Problem (异常)**       | The site is unavailable, or the last login probe failed                                               |
| **Unsupported (不支持)** | pt-tools has no built-in definition for this site, so it cannot probe the login or read the user info |
| **Disabled (已禁用)**    | The site is not enabled                                                                               |

A site that its definition marks as unavailable is turned off automatically. The saved cookie, API key and other settings are kept, so once the site is available again you only need to turn it back on.

Click Probe now (立即探测) on the row to check the login status at once; see [Login status and key backup](site-login-monitoring.md).

## The methods compared

| Aspect        | Cookie (synced by the extension) | Cookie (by hand)         | API key                         |
| ------------- | -------------------------------- | ------------------------ | ------------------------------- |
| Effort        | ⭐ Very low (one click)          | Higher (developer tools) | Low (generated on the site)     |
| Lifetime      | Renewed automatically            | One to four weeks        | Long                            |
| How it is set | Pushed by the extension          | Pasted by hand           | Pasted by hand                  |
| Security      | Average                          | Average                  | Better                          |
| Sites         | NexusPHP                         | NexusPHP                 | M-Team, ColaPT, UHDDolby, PigGo |

## Troubleshooting

### 1. Authentication fails

**Possible causes:**

- The cookie or API key has expired or is no longer valid
- Part of it was left out when copying
- Something is wrong with the account (it has been banned, for example)

**What to do:**

1. Sign in to the site again and check the account is in order
2. Get the cookie or API key again
3. Make sure you copied all of it, with no extra spaces

### 2. The connection times out

**Possible causes:**

- A network problem
- The site is down or under maintenance
- A firewall is blocking the connection

**What to do:**

1. Check the network connection
2. Try opening the site in a browser
3. Check whether the site has to be reached through a proxy

### 3. The cookie keeps expiring

**Recommended**: install the browser extension and turn on automatic sync, so every cookie update is pushed to pt-tools.

**Common causes when you manage it by hand:**

- The site has a strict security policy
- You have not visited the site for a long time
- Signing in on another device signed you out

**What to do:**

1. Visit the site regularly to stay active
2. Tick "remember me" when you sign in
3. Avoid being signed in on several devices at once

### 4. The API key does not work

**Possible causes:**

- The key has been revoked
- It lacks the permissions needed
- The site's API service has a problem

**What to do:**

1. Check the key's status on the site
2. Try generating a new key
3. Make sure the site supports API access

---

Once the credentials are in place, the next step is a [brush task](brush.md), which needs no RSS link; to download from feeds, see [RSS subscriptions](rss-subscription.md).
