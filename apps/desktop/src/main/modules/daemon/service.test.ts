import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import http from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { it } from 'node:test';
import { SharedConfigStore } from '../../core/config-store';
import { DesktopLogger } from '../../core/logger';
import { LinuxPlatformAdapter } from '../../platform/linux';
import { LocalDaemonService } from './service';

it('selects explicit publish and network routes over a private socket and rejects unverified replies', async (t) => {
  const dir = await mkdtemp(join(tmpdir(), 'sm-ipc-'));
  const socket = join(dir, 'd.sock');
  const platform = new LinuxPlatformAdapter();
  platform.getDaemonSocketPath = () => socket;
  platform.configureDaemonAutostart = async () => {};
  const client = new LocalDaemonService(
    platform,
    new SharedConfigStore(dir),
    new DesktopLogger(dir),
    dir,
  );
  const instanceId = '18d9c225-f080-44a9-99cc-7804ee37c97a';
  const share = {
    id: 'prv_1',
    kind: 'preview',
    label: 'App',
    localTarget: '127.0.0.1:5173',
    createdBy: 'desktop',
    publicUrl: null,
    expiresAt: '2030-01-01T00:00:00Z',
  };
  const network = {
    ...share,
    id: instanceId,
    kind: 'mesh',
    state: 'disconnected',
    virtualAddress: '10.12.1.2/24',
    destination: '10.12.1.3:22',
    credential: 'must-not-reach-the-renderer',
  };
  const status = {
    connected: true,
    installed: true,
    hostRole: 'dev_channel',
    hostingMode: 'unpaired',
    privilegeMode: 'none',
    daemonVersion: 'test',
    remotePaused: false,
    activeShares: 0,
    shares: [],
  };
  let connectionOptions = '';
  let verified = false;
  let panel = '';
  await client.changePanel('https://idle.test');
  const server = http.createServer(async (req, res) => {
    let body = '';
    for await (const part of req) body += part;
    const reply = (data: unknown, code = 200) => {
      res.writeHead(code, { 'content-type': 'application/json' });
      res.end(JSON.stringify(data));
    };
    switch (`${req.method} ${req.url}`) {
      case 'GET /v1/status':
        return reply(status);
      case 'POST /v1/previews':
        return reply(share, 201);
      case 'POST /v1/previews/publish':
        return reply(
          {
            ...share,
            publicUrl: 'https://preview.test',
            verifiedAt: verified ? '2026-01-01T00:00:00Z' : undefined,
          },
          201,
        );
      case 'POST /v1/networks/request':
        return reply({ code: 'a'.repeat(64), expiresAt: share.expiresAt, token: 'hidden' }, 201);
      case 'POST /v1/networks/inspect':
      case 'POST /v1/networks/join':
        return reply({ ...network, instanceId, confirmed: req.url?.endsWith('join') });
      case 'GET /v1/networks':
        return reply({ networks: [network] });
      case `POST /v1/networks/${instanceId}/check`:
        return reply({ status: JSON.parse(body).p2p ? 'routeConflict' : 'private diagnostic' });
      case `POST /v1/networks/${instanceId}/connection`:
        connectionOptions = body;
        return reply({ ...network, state: 'listening' }, 201);
      case `DELETE /v1/shares/${instanceId}`:
        return reply({ stopped: true });
      case 'POST /v1/mode':
        if (JSON.parse(body).panelUrl === 'https://error.test') return reply({}, 500);
        panel = JSON.parse(body).panelUrl;
        return reply(status);
      default:
        return reply({ error: 'private diagnostic' }, 500);
    }
  });
  t.after(async () => {
    server.closeAllConnections();
    server.close();
    await rm(dir, { recursive: true, force: true });
  });
  await new Promise<void>((resolve, reject) =>
    server.once('error', reject).listen(socket, resolve),
  );
  const input = { port: 5173, ttlMinutes: 120 };
  assert.equal((await client.createLocalPreview(input)).publicUrl, null);
  await assert.rejects(
    client.createLocalPreview({ ...input, publish: true }),
    /confirm local preview/,
  );
  verified = true;
  assert.equal(
    (await client.createLocalPreview({ ...input, publish: true })).publicUrl,
    'https://preview.test',
  );
  const request = await client.requestNetwork();
  assert.ok(!('token' in request));
  const ticket = { invitation: 'test', port: 5173 };
  const inspected = await client.reviewNetwork('inspect', ticket);
  assert.ok(!inspected.confirmed && !('credential' in inspected));
  assert.equal((await client.reviewNetwork('join', ticket)).confirmed, true);
  const [profile] = await client.listNetworks();
  assert.ok(profile && !('credential' in profile));
  assert.equal(await client.checkTunnel({ instanceId, p2p: true }), 'routeConflict');
  await assert.rejects(client.checkTunnel({ instanceId }), /Unable to check the virtual interface/);
  assert.equal((await client.connectNetwork({ instanceId })).state, 'listening');
  assert.equal(connectionOptions, '');
  await client.connectNetwork({ instanceId, observe: true });
  assert.deepEqual(JSON.parse(connectionOptions), { observe: true });
  assert.equal((await client.stopLocalShare(instanceId)).stopped, true);
  await client.changePanel('https://new.test');
  assert.equal(panel, 'https://new.test');
  await assert.rejects(client.changePanel('https://error.test'), /switch the local daemon/);
  await assert.rejects(client.emergencyUnbind(), /could not be confirmed/);
});
