"use strict";

// 新站点请求的采集 ZIP 判定与提醒，两个工作流共用：
//   issue-attachment-check.yml：开 issue、改正文、发评论时检查附件，打标签、发提醒；收到附件后把提醒改成「已收到」
//   close-stale-site-requests.yml：每天一次，提醒 14 天后还没有附件的发关闭预告，再过 7 天没人回复就关闭
// 附件可以在正文里，也可以在任何一条不是机器人发的评论里。测试：node --test .github/scripts/*.test.cjs

const ATTACHMENT_PATTERNS = ["user-attachments/files", "user-attachments/assets"];
const REMINDER_MARK = "<!-- attachment-check -->";
const RECEIVED_MARK = "<!-- attachment-received -->";
const STALE_MARK = "<!-- stale-close -->";
const STALE_DAYS = 14;
const CLOSE_GRACE_DAYS = 7;
const DAY_MS = 24 * 60 * 60 * 1000;
const EXTENSION_URL = "https://github.com/sunerpy/pt-tools/releases";

// 维护者手写的索要附件的评论也算提醒（旧 issue 上没有机器人提醒）
const REQUEST_PHRASES = [REMINDER_MARK, "没有上传采集", "提供下详情信息", "ZIP"];

const text = (c) => (c && c.body) || "";
const isBot = (c) => Boolean(c && c.user && c.user.type === "Bot");
const hasAttachmentLink = (s) => ATTACHMENT_PATTERNS.some((p) => s.includes(p));

function isSiteRequestTitle(title) {
  const t = title || "";
  return (
    t.includes("新站点请求") ||
    t.includes("New Site Request") ||
    t.includes("站点支持") ||
    (t.includes("增加") && t.includes("站点"))
  );
}

// 正文或者任何一条不是机器人发的评论里有附件链接
function attachmentPresent(issue, comments) {
  if (hasAttachmentLink(text(issue))) return true;
  return comments.some((c) => !isBot(c) && hasAttachmentLink(text(c)));
}

function reminderBody(opener) {
  return [
    REMINDER_MARK,
    "⚠️ **缺少采集数据 ZIP 文件 / Missing collected data ZIP file**",
    "",
    "你好 @" + opener + "，",
    "",
    "感谢你提交新站点请求！但我们没有在 Issue 中找到采集数据的 ZIP 附件，**没有 ZIP 文件将无法适配站点**。",
    "",
    "请按以下步骤补充：",
    `1. 使用 [PT Tools Helper 浏览器扩展](${EXTENSION_URL}) 采集站点数据`,
    "2. 点击「📦 导出 ZIP」下载采集文件",
    "3. **编辑此 Issue** 正文或**发表一条新评论**，将 ZIP 文件拖拽上传",
    "",
    "上传后这条提醒会自动改成「已收到」。",
    "",
    "---",
    "",
    "Hi @" + opener + ",",
    "",
    "Thanks for submitting a new site request! However, we could not find a collected data ZIP attachment in this issue. **The ZIP file is required for site adaptation.**",
    "",
    "Please:",
    `1. Use the [PT Tools Helper browser extension](${EXTENSION_URL}) to collect site data`,
    '2. Click "📦 Export ZIP" to download the collected file',
    "3. **Edit this issue body** or **post a new comment** with the ZIP file attached",
    "",
    "This reminder will change to “received” once the attachment is detected.",
  ].join("\n");
}

// 收到附件以后的提醒：不再 @ 提交人，免得改评论又发一次通知
function receivedBody() {
  return [
    REMINDER_MARK,
    RECEIVED_MARK,
    "✅ **已收到采集数据 ZIP / Collected data ZIP received**",
    "",
    "感谢提供采集数据，维护者会根据 ZIP 适配站点，进度会在这个 Issue 里更新。",
    "",
    "---",
    "",
    "Thanks, the collected data ZIP was received. The maintainers will use it to adapt the site and post progress in this issue.",
  ].join("\n");
}

function staleWarningBody(login) {
  return [
    STALE_MARK,
    "⏰ **即将关闭 / Will be closed soon**",
    "",
    "你好 @" + login + "，",
    "",
    `此 Issue 已超过 ${STALE_DAYS} 天未收到所需的采集数据 ZIP 附件。`,
    `如果 **${CLOSE_GRACE_DAYS} 天内** 仍未补充附件，此 Issue 将被自动关闭。`,
    "",
    "如果你仍然需要此站点支持，请：",
    `1. 使用 [PT Tools Helper 浏览器扩展](${EXTENSION_URL}) 采集站点数据`,
    "2. **编辑此 Issue** 正文或**发表一条新评论**，将 ZIP 文件拖拽上传",
    "",
    "关闭后如有需要可以重新提交。",
    "",
    "---",
    "",
    `Hi @${login},`,
    "",
    `This issue has been waiting for the required collected data ZIP file for over ${STALE_DAYS} days.`,
    `If no attachment is provided within **${CLOSE_GRACE_DAYS} days**, this issue will be automatically closed.`,
    "",
    "If you still need this site supported, please:",
    `1. Use the [PT Tools Helper extension](${EXTENSION_URL}) to collect site data`,
    "2. **Edit this issue body** or **post a new comment** with the ZIP file attached",
    "",
    "You can always re-open or submit a new request later.",
  ].join("\n");
}

// 机器人的那条提醒该怎么改：没有附件时发（已经发过就不动，已改成「已收到」的改回来）；有附件时把提醒改成「已收到」
function reminderPlan(issue, comments) {
  const present = attachmentPresent(issue, comments);
  const own = comments.find((c) => isBot(c) && text(c).includes(REMINDER_MARK));
  const received = own ? text(own).includes(RECEIVED_MARK) : false;
  if (present) {
    return own && !received
      ? { present, action: "update", commentId: own.id, body: receivedBody() }
      : { present, action: "none" };
  }
  if (!own) {
    return { present, action: "create", body: reminderBody(issue.user && issue.user.login) };
  }
  return received
    ? {
        present,
        action: "update",
        commentId: own.id,
        body: reminderBody(issue.user && issue.user.login),
      }
    : { present, action: "none" };
}

// 每天的关闭检查对一个 issue 做什么：skip、warn（发关闭预告）或 close
function staleDecision(issue, comments, now) {
  if (attachmentPresent(issue, comments)) return { action: "skip", reason: "attachment" };
  const reminder = comments.find((c) => {
    const t = text(c);
    return !t.includes(STALE_MARK) && REQUEST_PHRASES.some((p) => t.includes(p));
  });
  if (!reminder) return { action: "skip", reason: "no-reminder" };
  const sinceReminder = (now - new Date(reminder.created_at)) / DAY_MS;
  if (sinceReminder < STALE_DAYS) return { action: "skip", reason: "not-stale" };

  const warning = comments.find((c) => text(c).includes(STALE_MARK));
  if (!warning) return { action: "warn", days: Math.floor(sinceReminder) };

  const warnedAt = new Date(warning.created_at);
  if (comments.some((c) => !isBot(c) && new Date(c.created_at) > warnedAt)) {
    return { action: "skip", reason: "replied" };
  }
  const sinceWarning = (now - warnedAt) / DAY_MS;
  if (sinceWarning < CLOSE_GRACE_DAYS)
    return { action: "skip", reason: "grace", days: Math.floor(sinceWarning) };
  return { action: "close", days: Math.floor(sinceWarning) };
}

function listComments(github, repo, issueNumber) {
  return github.paginate(github.rest.issues.listComments, {
    ...repo,
    issue_number: issueNumber,
    per_page: 100,
  });
}

// issue-attachment-check.yml 的入口
async function runAttachmentCheck({ github, context }) {
  const repo = { owner: context.repo.owner, repo: context.repo.repo };
  const issue = context.payload.issue;
  const comments = await listComments(github, repo, issue.number);
  const plan = reminderPlan(issue, comments);

  if (plan.present) {
    try {
      await github.rest.issues.removeLabel({
        ...repo,
        issue_number: issue.number,
        name: "missing-attachment",
      });
    } catch (e) {
      // 没有这个标签，不用撤
    }
  } else {
    await github.rest.issues.addLabels({
      ...repo,
      issue_number: issue.number,
      labels: ["missing-attachment"],
    });
  }
  if (plan.action === "create") {
    await github.rest.issues.createComment({
      ...repo,
      issue_number: issue.number,
      body: plan.body,
    });
  } else if (plan.action === "update") {
    await github.rest.issues.updateComment({
      ...repo,
      comment_id: plan.commentId,
      body: plan.body,
    });
  }
  return plan;
}

// close-stale-site-requests.yml 的入口
async function runStaleCheck({ github, context, now = new Date(), log = console.log }) {
  const repo = { owner: context.repo.owner, repo: context.repo.repo };
  const issues = await github.paginate(github.rest.issues.listForRepo, {
    ...repo,
    state: "open",
    per_page: 100,
  });
  const results = [];
  for (const issue of issues) {
    if (issue.pull_request || !isSiteRequestTitle(issue.title)) continue;
    const comments = await listComments(github, repo, issue.number);
    const d = staleDecision(issue, comments, now);
    results.push({ number: issue.number, ...d });
    if (d.action === "warn") {
      await github.rest.issues.createComment({
        ...repo,
        issue_number: issue.number,
        body: staleWarningBody(issue.user.login),
      });
      log(`Warned #${issue.number}: ${issue.title} (${d.days} days since reminder)`);
    } else if (d.action === "close") {
      await github.rest.issues.update({
        ...repo,
        issue_number: issue.number,
        state: "closed",
        state_reason: "not_planned",
      });
      await github.rest.issues.addLabels({
        ...repo,
        issue_number: issue.number,
        labels: ["stale-closed"],
      });
      log(`Closed #${issue.number}: ${issue.title} (${d.days} days since warning)`);
    } else if (d.reason === "replied" || d.reason === "grace") {
      log(`Skipped #${issue.number}: ${d.reason}`);
    }
  }
  return results;
}

module.exports = {
  ATTACHMENT_PATTERNS,
  REMINDER_MARK,
  RECEIVED_MARK,
  STALE_MARK,
  STALE_DAYS,
  CLOSE_GRACE_DAYS,
  isSiteRequestTitle,
  attachmentPresent,
  reminderBody,
  receivedBody,
  staleWarningBody,
  reminderPlan,
  staleDecision,
  runAttachmentCheck,
  runStaleCheck,
};
