import { mkdtempSync, writeFileSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { ServerService } from './server.service';

function serviceAtVersion(version: string): ServerService {
  const root = mkdtempSync(join(tmpdir(), 'litara-version-'));
  writeFileSync(join(root, 'package.json'), JSON.stringify({ version }));
  process.env.LITARA_ROOT = root;
  return new ServerService();
}

function mockLatestRelease(tag: string): void {
  jest.spyOn(global, 'fetch').mockResolvedValue({
    ok: true,
    status: 200,
    json: () =>
      Promise.resolve({
        tag_name: tag,
        html_url: `https://github.com/litara-app/litara/releases/tag/${tag}`,
        body: `notes for ${tag}`,
      }),
  } as Response);
}

describe('ServerService version check', () => {
  const originalRoot = process.env.LITARA_ROOT;

  afterEach(() => {
    jest.restoreAllMocks();
    process.env.LITARA_ROOT = originalRoot;
  });

  it('never offers a 2.x release to a v1 server', async () => {
    const service = serviceAtVersion('1.42.0');
    mockLatestRelease('v2.0.0');

    const result = await service.getVersionCheck();

    expect(result.updateAvailable).toBe(false);
    expect(result.latestVersion).toBe('1.42.0');
    expect(result.releaseNotes).toBe('');
  });

  it('still offers a newer v1 release', async () => {
    const service = serviceAtVersion('1.41.1');
    mockLatestRelease('v1.42.0');

    const result = await service.getVersionCheck();

    expect(result.updateAvailable).toBe(true);
    expect(result.latestVersion).toBe('1.42.0');
    expect(result.releaseNotes).toBe('notes for v1.42.0');
  });

  it('reports up to date on the same version', async () => {
    const service = serviceAtVersion('1.42.0');
    mockLatestRelease('v1.42.0');

    const result = await service.getVersionCheck();

    expect(result.updateAvailable).toBe(false);
  });
});
