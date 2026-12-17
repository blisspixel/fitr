// Opt-in process conformance for @earendil-works/pi-coding-agent 0.85.1.
// Checked at d981de1229ef899957bbe968bc8dcda02a21f477, docs/rpc.md and
// src/core/compaction/compaction.ts in packages/coding-agent. The provider
// is scripted. This exercises Pi, never a model or a fitr quality verdict.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const pin = "0.85.1";
const pkg = "@earendil-works/pi-coding-agent";
assert.equal(process.argv.length, 3, "pass the trusted Pi package directory");
const root = resolve(process.argv[2]);
const manifest = JSON.parse(await readFile(join(root, "package.json"), "utf8"));
assert.equal(manifest.name, pkg);
assert.equal(manifest.version, pin);
const cli = join(root, "dist", "bundle", "cli.js");
assert.equal(createHash("sha256").update(await readFile(cli)).digest("hex"),
  "e6d7fcf36a239cf3746e67ddf4222081ac01a601b85a3ee688bdfe9c161d754c");
const model = "scripted-session";
const history = "Correction acknowledged. port=8443";
const prefix = "Open problem. recall=unresolved";

// Use only a loopback fixture. Never forward prompts or persist transcripts.
function fixture(dropRecall) {
  const requests = [];
  const replies = ["Correction received.", "Acknowledged.", history,
    dropRecall ? "No outstanding problems." : prefix,
    "Follow-up received.", dropRecall ? history : history + " " + prefix, "Follow-up pending."];
  const server = createServer(async (req, res) => {
    try {
      assert.equal(req.method, "POST");
      assert.equal(req.url, "/v1/chat/completions");
      let data = "";
      for await (const chunk of req) {
        data += chunk;
        assert.ok(data.length < 65536);
      }
      const input = JSON.parse(data);
      assert.equal(input.model, model);
      assert.equal(input.tools?.length ?? 0, 0);
      assert.ok(requests.length < replies.length);
      const content = replies[requests.length];
      requests.push(input.messages);
      res.writeHead(200, { "Content-Type": "text/event-stream" });
      for (const [delta, finish_reason] of [[{ role: "assistant", content }, null], [{}, "stop"]]) {
        const event = { id: "fixture", object: "chat.completion.chunk", model,
          created: 1, choices: [{ index: 0, delta, finish_reason }] };
        res.write("data: " + JSON.stringify(event) + "\n\n");
      }
      res.end("data: [DONE]\n\n");
    } catch {
      res.writeHead(400).end();
    }
  });
  return { server, requests };
}

// One isolated Pi process per side of the restart. Only allow the RPC
// commands below. Parse LF frames even if JSON strings contain other breaks.
async function withPi(dir, resume, check) {
  const env = { HOME: dir, USERPROFILE: dir, PI_CODING_AGENT_DIR: dir,
    PI_OFFLINE: "1", TMPDIR: dir, TEMP: dir, TMP: dir };
  for (const key of ["SystemRoot", "WINDIR", "ComSpec"]) {
    if (process.env[key]) env[key] = process.env[key];
  }
  const args = [cli, "--offline", "--mode", "rpc", "--no-approve",
    "--no-tools", "--no-skills", "--no-extensions", "--no-context-files",
    "--no-prompt-templates", "--no-themes", "--session-dir", join(dir, "sessions"),
    "--provider", "fixture", "--model", model, "--system-prompt", "Test fixture."];
  if (resume) args.push("--continue");
  const child = spawn(process.execPath, args, { cwd: dir, env, windowsHide: true,
    stdio: ["pipe", "pipe", "inherit"] });
  const closed = once(child, "close");
  const timeout = setTimeout(() => child.kill(), 30000);
  let buffer = "";
  child.stdout.setEncoding("utf8");
  const output = child.stdout[Symbol.asyncIterator]();
  async function until(matches) {
    for (;;) {
      const end = buffer.indexOf("\n");
      if (end < 0) {
        const chunk = await output.next();
        assert.ok(!chunk.done, "Pi closed before the expected RPC event");
        buffer += chunk.value;
        assert.ok(buffer.length < 1024 * 1024);
        continue;
      }
      const line = buffer.slice(0, end);
      buffer = buffer.slice(end + 1);
      if (!line.trim()) continue;
      const event = JSON.parse(line);
      if (matches(event)) return event;
    }
  }
  let seq = 0;
  async function request(type, message) {
    const id = String(++seq);
    child.stdin.write(JSON.stringify({ id, type, message }) + "\n");
    const response = await until(e => e.type === "response" && e.id === id);
    assert.equal(response.command, type);
    assert.ok(response.success, "Pi rejected " + type);
    if (type === "prompt") await until(e => e.type === "agent_end");
    return response.data;
  }
  try {
    await check(request);
  } finally {
    child.stdin.end();
    const [code] = await closed;
    clearTimeout(timeout);
    assert.equal(code, 0, "Pi process failed");
  }
}

async function run(dropRecall) {
  const dir = await mkdtemp(join(tmpdir(), "fitr-pi-"));
  const { server, requests } = fixture(dropRecall);
  try {
    server.listen(0, "127.0.0.1");
    await once(server, "listening");
    const baseUrl = "http://127.0.0.1:" + server.address().port + "/v1";
    const provider = { baseUrl, api: "openai-completions", apiKey: "fixture",
      models: [{ id: model, contextWindow: 8192, maxTokens: 256 }] };
    await mkdir(join(dir, "sessions"));
    await writeFile(join(dir, "models.json"), JSON.stringify({ providers: { fixture: provider } }));
    await writeFile(join(dir, "settings.json"), JSON.stringify({
      compaction: { enabled: false, reserveTokens: 1024, keepRecentTokens: 1 },
      retry: { enabled: false },
    }));
    let sessionId, summary;
    await withPi(dir, false, async request => {
      await request("prompt", "Use port=8443 instead of port=8080.");
      await request("prompt", "Keep the prior failure open. recall=unresolved.");
      const compacted = await request("compact");
      summary = compacted.summary;
      assert.ok(summary.includes(history));
      sessionId = (await request("get_state")).sessionId;
      assert.ok(sessionId);
    });
    assert.equal(requests.length, 4);
    assert.ok(JSON.stringify(requests[2]).includes("port=8443"));
    assert.ok(JSON.stringify(requests[3]).includes("recall=unresolved"));
    async function checkRestart(request) {
      assert.equal((await request("get_state")).sessionId, sessionId);
      const { messages } = await request("get_messages");
      const saved = messages.filter(m => m.role === "compactionSummary");
      assert.equal(saved.length, 1);
      assert.equal(saved[0].summary, summary);
      assert.ok(saved[0].summary.includes(history));
      assert.equal(saved[0].summary.includes(prefix), !dropRecall);
    }
    await withPi(dir, true, async request => {
      await checkRestart(request);
      await request("prompt", "Continue the prior work without changing its state.");
      summary = (await request("compact")).summary;
    });
    assert.equal(requests.length, 7);
    // Check what was actually sent after reopening, including the next
    // history request. A saved summary alone does not establish reuse.
    for (const index of [4, 5]) {
      const wire = JSON.stringify(requests[index]);
      assert.ok(wire.includes(history));
      assert.equal(wire.includes("recall=unresolved"), !dropRecall);
    }
    await withPi(dir, true, checkRestart);
    assert.equal(requests.length, 7);
    console.log("Pi " + pin + " two splits and restarts passed, recall " +
      (dropRecall ? "loss detected" : "preserved") + ", zero model calls");
  } finally {
    server.close();
    server.closeAllConnections();
    await rm(dir, { recursive: true, force: true });
  }
}
await run(false);
await run(true);
