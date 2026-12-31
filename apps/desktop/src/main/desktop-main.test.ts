import './modules/daemon/service.test';
import assert from 'node:assert/strict';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import http from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterEach, describe, it } from 'node:test';

import { SharedConfigStore } from './core/config-store';
import { DesktopLogger, redactLogText } from './core/logger';
import { ClaudeCodeAgentAdapter } from './modules/agents/adapters/claude-code';
import { CodexAgentAdapter, upsertCodexTomlSection } from './modules/agents/adapters/codex';
import { CursorAgentAdapter } from './modules/agents/adapters/cursor';
import { GeminiAgentAdapter } from './modules/agents/adapters/gemini';
import { AgentAdapterRegistry } from './modules/agents/registry';
import { AgentSkillManager } from './modules/agents/skills';
import { ProjectBindingManager } from './modules/workspace/bindings';
import { listLocalSshPublicKeys } from './modules/workspace/git-ops';
import { scanConsentedDirectory } from './modules/workspace/scanner';
import { PanelLocalProxy, rewriteProxySetCookies } from './network/panel-proxy';
import { isLocalOrLanHost } from './network/proxy-env';

const tempDirs: string[] = [];

async function makeTempDir(prefix: string): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), prefix));
  tempDirs.push(dir);
  return dir;
}

afterEach(async () => {
  while (tempDirs.length > 0) {
    const dir = tempDirs.pop();
    if (dir) {
      await rm(dir, { recursive: true, force: true });
    }
  }
});

describe('desktop modular main services', () => {
  it('upserts Codex TOML section without clobbering unrelated config', () => {
    const initial = 'model = "gpt-5"\n\n[mcp_servers.other]\nurl = "https://other.test/mcp"\n';
    const added = upsertCodexTomlSection(initial, 'https://panel.test/mcp', undefined, true);
    assert.ok(added.includes('model = "gpt-5"'));
    assert.ok(added.includes('[mcp_servers.other]'));
    assert.ok(added.includes('[mcp_servers.solomast]'));
    assert.ok(added.includes('url = "https://panel.test/mcp"'));

    const rotated = upsertCodexTomlSection(
      added,
      'https://panel2.test/mcp',
      'sm_agt_1234567890',
      false,
    );
    assert.equal(rotated.match(/\[mcp_servers\.solomast\]/g)?.length, 1);
    assert.ok(rotated.includes('url = "https://panel2.test/mcp"'));
    assert.ok(rotated.includes('Bearer sm_agt_1234567890'));
  });

  it('plans and applies MCP updates with backups across pluggable agent adapters', async () => {
    const fakeHome = await makeTempDir('solomast-agent-home-');
    await mkdir(join(fakeHome, '.codex'), { recursive: true });
    await writeFile(join(fakeHome, '.codex', 'config.toml'), 'approval_policy = "on-request"\n');
    await writeFile(
      join(fakeHome, '.claude.json'),
      JSON.stringify({ theme: 'dark', mcpServers: { existing: { url: 'https://keep.test' } } }),
    );

    const registry = new AgentAdapterRegistry([
      new CodexAgentAdapter(fakeHome),
      new ClaudeCodeAgentAdapter(fakeHome),
      new GeminiAgentAdapter(fakeHome),
      new CursorAgentAdapter(fakeHome),
    ]);

    const detected = await registry.detectAll();
    assert.equal(detected.find((item) => item.id === 'codex')?.installed, true);
    assert.equal(detected.find((item) => item.id === 'claude_code')?.installed, true);

    const plan = await registry.planMcp({
      adapterId: 'claude_code',
      endpoint: 'https://panel.test/mcp',
      token: 'sm_agt_secret_token_9999',
      useEnvVar: false,
    });
    assert.equal(plan.changed, true);
    assert.ok(!plan.previewAfter.includes('sm_agt_secret_token_9999'));

    const applied = await registry.applyMcp({
      adapterId: 'claude_code',
      endpoint: 'https://panel.test/mcp',
      token: 'sm_agt_secret_token_9999',
      useEnvVar: false,
    });
    assert.equal(applied.applied, true);
    assert.ok(applied.backupPath);

    const persisted = JSON.parse(await readFile(join(fakeHome, '.claude.json'), 'utf8')) as {
      theme: string;
      mcpServers: Record<string, { url: string }>;
    };
    assert.equal(persisted.theme, 'dark');
    assert.equal(persisted.mcpServers.existing?.url, 'https://keep.test');
    assert.equal(persisted.mcpServers.solomast?.url, 'https://panel.test/mcp');
  });

  it('scans consented project directories, reads ~/.ssh/*.pub only, and persists bindings', async () => {
    const root = await makeTempDir('solomast-scan-');
    const repoA = join(root, 'alpha-api');
    await mkdir(join(repoA, '.git'), { recursive: true });
    await writeFile(
      join(repoA, '.git', 'config'),
      '[remote "origin"]\n\turl = https://git.solomast.dev/team/alpha.git\n',
    );
    await writeFile(join(repoA, '.git', 'HEAD'), 'ref: refs/heads/main\n');
    await writeFile(join(repoA, 'go.mod'), 'module alpha\n');
    await writeFile(join(repoA, 'README.md'), '# Alpha\n\nFast Go service for testing.\n');

    const projects = await scanConsentedDirectory(root);
    assert.equal(projects.length, 1);
    assert.equal(projects[0]?.name, 'alpha-api');
    assert.equal(projects[0]?.gitRemoteUrl, 'https://git.solomast.dev/team/alpha.git');
    assert.equal(projects[0]?.gitBranch, 'main');
    assert.ok(projects[0]?.stackHints.includes('Go'));

    const fakeHome = await makeTempDir('solomast-ssh-');
    await mkdir(join(fakeHome, '.ssh'), { recursive: true });
    await writeFile(join(fakeHome, '.ssh', 'id_ed25519'), 'PRIVATE KEY DO NOT READ');
    await writeFile(
      join(fakeHome, '.ssh', 'id_ed25519.pub'),
      'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestKey user@mac\n',
    );
    const sshKeys = await listLocalSshPublicKeys(fakeHome);
    assert.equal(sshKeys.length, 1);
    assert.equal(sshKeys[0]?.name, 'id_ed25519');
    assert.equal(sshKeys[0]?.algorithm, 'ssh-ed25519');

    const store = new SharedConfigStore(join(fakeHome, '.config', 'solomast'));
    const bindings = new ProjectBindingManager(store);
    await bindings.bind({ projectId: 'prj_01', projectName: 'Alpha', directoryPath: repoA });
    assert.equal((await bindings.findByProjectId('prj_01'))?.directoryPath, repoA);
  });

  it('proxies HTTP requests and persists HttpOnly SameSite=Lax cookies across cross-site origins', async () => {
    const upstream = http.createServer((req, res) => {
      if (req.url === '/api/v1/login') {
        res.writeHead(200, {
          'Content-Type': 'application/json',
          'Set-Cookie': [
            'solomast_session=sess_123; Path=/; Domain=panel.example.com; Secure; HttpOnly; SameSite=Lax',
          ],
        });
        res.end(JSON.stringify({ ok: true }));
        return;
      }
      if (req.url === '/api/v1/session') {
        if (req.headers.cookie?.includes('solomast_session=sess_123')) {
          res.writeHead(200, { 'Content-Type': 'application/json' });
          res.end(JSON.stringify({ authenticated: true }));
          return;
        }
        res.writeHead(401, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify({ authenticated: false }));
        return;
      }
      if (req.url === '/api/v1/logout') {
        res.writeHead(200, {
          'Content-Type': 'application/json',
          'Set-Cookie': ['solomast_session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax'],
        });
        res.end(JSON.stringify({ ok: true }));
        return;
      }
      res.writeHead(404);
      res.end();
    });

    await new Promise<void>((resolve) => upstream.listen(0, '127.0.0.1', resolve));
    const addr = upstream.address();
    if (!addr || typeof addr === 'string') {
      throw new Error('Upstream test server failed to bind.');
    }

    const logDir = await makeTempDir('solomast-proxy-log-');
    const proxy = new PanelLocalProxy(new DesktopLogger(logDir));
    const proxyUrl = await proxy.start();
    await proxy.setUpstream({ panelUrl: `http://127.0.0.1:${addr.port}` });

    try {
      const loginResp = await fetch(`${proxyUrl}/api/v1/login`, {
        headers: { Origin: 'file://' },
      });
      assert.equal(loginResp.status, 200);

      // Node fetch sends no browser cookies, proving the main-process CookieJar injects the session.
      const sessionResp = await fetch(`${proxyUrl}/api/v1/session`, {
        headers: { Origin: 'file://' },
      });
      assert.equal(sessionResp.status, 200);
      assert.deepEqual(await sessionResp.json(), { authenticated: true });

      await fetch(`${proxyUrl}/api/v1/logout`, { headers: { Origin: 'file://' } });
      const afterLogout = await fetch(`${proxyUrl}/api/v1/session`, {
        headers: { Origin: 'file://' },
      });
      assert.equal(afterLogout.status, 401);

      const rewritten = rewriteProxySetCookies(
        'sm_session=abc; Path=/; Domain=panel.example.com; Secure; HttpOnly; SameSite=None',
      );
      assert.ok(!rewritten[0]?.includes('Domain='));
      assert.ok(!rewritten[0]?.includes('Secure'));
      assert.ok(rewritten[0]?.includes('SameSite=Lax'));
    } finally {
      await proxy.stop();
      await new Promise<void>((resolve) => upstream.close(() => resolve()));
    }
  });

  it('auto-installs canonical SoloMast bootstrap skill and symlinks detected agents safely', async () => {
    const fakeHome = await makeTempDir('solomast-skill-home-');
    await mkdir(join(fakeHome, '.codex'), { recursive: true });
    await mkdir(join(fakeHome, '.claude'), { recursive: true });
    await mkdir(join(fakeHome, '.gemini', 'config'), { recursive: true });

    const manager = new AgentSkillManager(
      fakeHome,
      join(fakeHome, '.local', 'share', 'solomast', 'skill'),
    );
    const status = await manager.syncAll();

    assert.equal(status.linkedTargets.find((t) => t.id === 'codex')?.linked, true);
    assert.equal(status.linkedTargets.find((t) => t.id === 'claude_code')?.linked, true);
    assert.equal(status.linkedTargets.find((t) => t.id === 'gemini')?.linked, true);
    assert.equal(status.linkedTargets.find((t) => t.id === 'cursor')?.installed, false);

    const linkedSkill = await readFile(
      join(fakeHome, '.codex', 'skills', 'solomast', 'SKILL.md'),
      'utf8',
    );
    assert.ok(linkedSkill.includes('solomast skill'));

    const afterRemove = await manager.removeForTarget('codex');
    assert.equal(afterRemove.linkedTargets.find((t) => t.id === 'codex')?.linked, false);
  });

  it('redacts sensitive tokens in logs and identifies local/LAN panel hosts', () => {
    assert.ok(
      !redactLogText('token=sm_agt_abc123456 Bearer eyJhbGciOiJIUzI1NiJ9').includes(
        'sm_agt_abc123456',
      ),
    );
    assert.equal(isLocalOrLanHost('192.168.1.50'), true);
    assert.equal(isLocalOrLanHost('100.64.0.12'), true);
    assert.equal(isLocalOrLanHost('panel.example.com'), false);
  });
});
