"use strict";

// 用法：node --test .github/scripts/*.test.cjs（CI 的 Format Check 会跑）
// 时间线取自真实 issue（只留评论时间、是不是机器人、有没有附件），附件链接换成假的。

const test = require("node:test");
const assert = require("node:assert/strict");
const lib = require("./site-request-attachments.cjs");

const ZIP = "https://github.com/user-attachments/files/1/fake.zip";
const DAY = 24 * 60 * 60 * 1000;

let nextID = 1;
const user = (createdAt, body = "") => ({
  id: nextID++,
  created_at: createdAt,
  body,
  user: { type: "User", login: "someone" },
});
const bot = (createdAt, body) => ({
  id: nextID++,
  created_at: createdAt,
  body,
  user: { type: "Bot", login: "github-actions[bot]" },
});
const issueOf = (number, title, body = "") => ({
  number,
  title,
  body,
  state: "open",
  user: { login: "opener", type: "User" },
});

// 只实现工作流用到的接口。listComments、listForRepo 和 GitHub 一样分页（默认每页 30 条），不经 paginate 只能拿到第一页
function fakeGitHub(issues, comments, clock) {
  const calls = [];
  const page = (all, { per_page = 30, page = 1 }) =>
    all.slice((page - 1) * per_page, page * per_page);
  return {
    calls,
    paginate: async (fn, opts) => {
      const out = [];
      for (let p = 1; ; p++) {
        const { data } = await fn({ ...opts, page: p });
        out.push(...data);
        if (data.length < (opts.per_page || 30)) return out;
      }
    },
    rest: {
      issues: {
        listForRepo: async (o) => ({
          data: page(
            issues.filter((i) => i.state === "open"),
            o,
          ),
        }),
        listComments: async (o) => ({ data: page(comments[o.issue_number] || [], o) }),
        createComment: async (o) => {
          calls.push(["comment", o.issue_number]);
          (comments[o.issue_number] ||= []).push(bot(new Date(clock.now).toISOString(), o.body));
        },
        updateComment: async (o) => {
          calls.push(["update", o.comment_id]);
          for (const list of Object.values(comments)) {
            const c = list.find((x) => x.id === o.comment_id);
            if (c) c.body = o.body;
          }
        },
        update: async (o) => {
          calls.push(["close", o.issue_number, o.state_reason]);
          issues.find((i) => i.number === o.issue_number).state = o.state;
        },
        addLabels: async (o) => calls.push(["label", o.issue_number, o.labels.join()]),
        removeLabel: async (o) => calls.push(["unlabel", o.issue_number, o.name]),
      },
    },
  };
}

const context = (issue) => ({ repo: { owner: "o", repo: "r" }, payload: { issue } });

// 从 start 起每天 00:00 UTC 跑一次关闭检查，返回每次动作的日期
async function simulateDaily(issues, comments, start, days) {
  const clock = { now: Date.parse(start) };
  const gh = fakeGitHub(issues, comments, clock);
  const actions = [];
  for (let d = 0; d < days; d++) {
    clock.now = Date.parse(start) + d * DAY;
    const res = await lib.runStaleCheck({
      github: gh,
      context: context(),
      now: new Date(clock.now),
      log: () => {},
    });
    for (const r of res) {
      if (r.action !== "skip")
        actions.push(`${new Date(clock.now).toISOString().slice(0, 10)} ${r.action} #${r.number}`);
    }
  }
  return { actions, calls: gh.calls };
}

test("#508：ZIP 在评论里，不发关闭预告（旧逻辑只看正文，8 月 13 日误发过）", async () => {
  const issues = [issueOf(508, "[新站点请求] www.momentpt.top")];
  const comments = {
    508: [
      bot("2026-07-29T05:53:53Z", lib.reminderBody("opener")),
      user("2026-07-29T06:07:41Z", `采集好了 ${ZIP}`),
      user("2026-07-31T14:31:14Z", "收到，ZIP 里的数据够用"),
    ],
  };
  const { actions } = await simulateDaily(issues, comments, "2026-07-30T00:00:00Z", 40);
  assert.deepEqual(actions, []);
});

test("#1032：两条评论都带 ZIP，不动作", async () => {
  const issues = [issueOf(1032, "[新站点请求] ptsbao.club")];
  const comments = {
    1032: [
      bot("2026-12-17T06:06:41Z", lib.reminderBody("opener")),
      user("2026-12-17T06:07:58Z", ZIP),
      user("2026-12-17T08:02:14Z", `重新导出的 ZIP ${ZIP}`),
      user("2026-12-17T08:58:24Z", "和 #995 重复"),
    ],
  };
  const { actions } = await simulateDaily(issues, comments, "2026-12-18T00:00:00Z", 30);
  assert.deepEqual(actions, []);
});

test("#1026：一直没有附件，提醒 14 天后发预告，再 7 天关闭", async () => {
  const issues = [issueOf(1026, "[新站点请求] pt.hdclone.top")];
  const comments = { 1026: [bot("2026-12-14T02:58:46Z", lib.reminderBody("opener"))] };
  const { actions, calls } = await simulateDaily(issues, comments, "2026-12-15T00:00:00Z", 30);
  assert.deepEqual(actions, ["2026-12-29 warn #1026", "2027-01-05 close #1026"]);
  assert.deepEqual(calls.slice(-2), [
    ["close", 1026, "not_planned"],
    ["label", 1026, "stale-closed"],
  ]);
  const warning = comments[1026].find((c) => c.body.includes(lib.STALE_MARK));
  assert.match(warning.body, /编辑此 Issue\*\* 正文或\*\*发表一条新评论/);
});

test("预告以后提交人回复了：不关闭", async () => {
  const issues = [issueOf(7, "[新站点请求] example")];
  const comments = { 7: [bot("2026-12-01T00:00:00Z", lib.reminderBody("opener"))] };
  const clock = { now: Date.parse("2026-12-16T00:00:00Z") };
  const gh = fakeGitHub(issues, comments, clock);
  await lib.runStaleCheck({
    github: gh,
    context: context(),
    now: new Date(clock.now),
    log: () => {},
  });
  comments[7].push(user("2026-12-17T00:00:00Z", "还在采集"));
  const res = await lib.runStaleCheck({
    github: gh,
    context: context(),
    now: new Date("2026-12-30T00:00:00Z"),
    log: () => {},
  });
  assert.deepEqual(res, [{ number: 7, action: "skip", reason: "replied" }]);
});

test("第 31 条评论才带附件：关闭检查也看得到（要分页）", async () => {
  const list = [bot("2026-11-01T00:00:00Z", lib.reminderBody("opener"))];
  for (let i = 0; i < 29; i++) list.push(user("2026-11-02T00:00:00Z", `讨论 ${i}`));
  list.push(user("2026-11-03T00:00:00Z", `ZIP 在这 ${ZIP}`));
  assert.equal(list.length, 31);
  const issues = [issueOf(9, "[新站点请求] example")];
  const { actions } = await simulateDaily(issues, { 9: list }, "2026-11-20T00:00:00Z", 20);
  assert.deepEqual(actions, []);
});

test("机器人评论里的附件链接不算", () => {
  const issue = issueOf(1, "[新站点请求] x");
  assert.equal(lib.attachmentPresent(issue, [bot("2026-12-01T00:00:00Z", `示例 ${ZIP}`)]), false);
  assert.equal(lib.attachmentPresent({ ...issue, body: ZIP }, []), true);
});

test("PR 和不是站点请求的 issue 不处理", async () => {
  const pr = { ...issueOf(2, "feat(site): 增加 XX 站点"), pull_request: {} };
  const other = issueOf(3, "[建议修复BUG] 搜索报错");
  const comments = {
    2: [bot("2026-10-01T00:00:00Z", "ZIP")],
    3: [bot("2026-10-01T00:00:00Z", "ZIP")],
  };
  const { actions } = await simulateDaily([pr, other], comments, "2026-11-01T00:00:00Z", 1);
  assert.deepEqual(actions, []);
});

test("附件检查：没有附件时打标签、发一次提醒，再触发不重复发", async () => {
  const issue = issueOf(20, "[新站点请求] example");
  const comments = { 20: [] };
  const gh = fakeGitHub([issue], comments, { now: Date.parse("2026-12-18T00:00:00Z") });
  let plan = await lib.runAttachmentCheck({ github: gh, context: context(issue) });
  assert.equal(plan.action, "create");
  plan = await lib.runAttachmentCheck({ github: gh, context: context(issue) });
  assert.equal(plan.action, "none");
  assert.deepEqual(gh.calls, [
    ["label", 20, "missing-attachment"],
    ["comment", 20],
    ["label", 20, "missing-attachment"],
  ]);
  assert.match(comments[20][0].body, /@opener/);
});

test("附件检查：评论里上传了 ZIP，撤标签并把提醒改成「已收到」；附件删掉后改回提醒", async () => {
  const issue = issueOf(21, "[新站点请求] example");
  const reminder = bot("2026-12-18T00:00:00Z", lib.reminderBody("opener"));
  const upload = user("2026-12-18T01:00:00Z", ZIP);
  const comments = { 21: [reminder, upload] };
  const gh = fakeGitHub([issue], comments, { now: Date.parse("2026-12-18T01:00:00Z") });

  let plan = await lib.runAttachmentCheck({ github: gh, context: context(issue) });
  assert.equal(plan.action, "update");
  assert.ok(reminder.body.includes(lib.RECEIVED_MARK));
  assert.ok(reminder.body.includes(lib.REMINDER_MARK), "还认得出是自己发的那条，不会再发新提醒");
  assert.ok(!reminder.body.includes("@opener"), "改成已收到时不再 @ 提交人");
  assert.deepEqual(gh.calls, [
    ["unlabel", 21, "missing-attachment"],
    ["update", reminder.id],
  ]);

  plan = await lib.runAttachmentCheck({ github: gh, context: context(issue) });
  assert.equal(plan.action, "none", "已经是已收到，不再改");

  upload.body = "附件传错了，先删掉";
  plan = await lib.runAttachmentCheck({ github: gh, context: context(issue) });
  assert.equal(plan.action, "update");
  assert.ok(!reminder.body.includes(lib.RECEIVED_MARK));
  assert.match(reminder.body, /缺少采集数据 ZIP/);
});

test("附件检查：第 31 条评论才带附件也认得出", async () => {
  const issue = issueOf(22, "[新站点请求] example");
  const list = [bot("2026-12-01T00:00:00Z", lib.reminderBody("opener"))];
  for (let i = 0; i < 29; i++) list.push(user("2026-12-02T00:00:00Z", `讨论 ${i}`));
  list.push(user("2026-12-03T00:00:00Z", ZIP));
  const gh = fakeGitHub([issue], { 22: list }, { now: Date.parse("2026-12-03T00:00:00Z") });
  const plan = await lib.runAttachmentCheck({ github: gh, context: context(issue) });
  assert.equal(plan.present, true);
  assert.equal(plan.action, "update");
});

test("站点请求标题的判定与原来一致", () => {
  for (const t of ["[新站点请求] a", "New Site Request: b", "请求站点支持", "建议增加某站点"]) {
    assert.equal(lib.isSiteRequestTitle(t), true, t);
  }
  for (const t of ["[建议修复BUG] 签到", "", undefined]) {
    assert.equal(lib.isSiteRequestTitle(t), false, String(t));
  }
});
