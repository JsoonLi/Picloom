const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const root = path.resolve(__dirname, '..');
const source = fs.readFileSync(path.join(__dirname, 'native.cjs'), 'utf8');

function invoke(platform, arch, buildStatus = 0) {
  const calls = [];
  const exit = Symbol('exit');
  let status = 0;
  try {
    vm.runInNewContext(source, {
      __dirname,
      console: { error() {} },
      process: {
        platform, arch, argv: ['node', 'native.cjs', 'dev'],
        env: { GOFLAGS: '-tags=e2e', MYGO_INSPECTOR: '1', IMAGE2AI_USER_DATA: '/isolated-data' },
        exit(code) { status = code; throw exit; },
      },
      require(name) {
        if (name === 'node:fs') return fs;
        if (name === 'node:path') return path;
        if (name === 'node:child_process') return {
          spawnSync(command, args, options) {
            calls.push({ command, args: Array.from(args), options });
            return { status: args[0] === 'tool' ? buildStatus : 0 };
          },
        };
        throw new Error(`Unexpected module: ${name}`);
      },
    });
  } catch (error) {
    if (error !== exit) throw error;
  }
  return { calls: calls.slice(1), status };
}

for (const [platform, arch, executable] of [
  ['darwin', 'arm64', 'darwin-arm64/Picloom.app/Contents/MacOS/Picloom'],
  ['darwin', 'x64', 'darwin-amd64/Picloom.app/Contents/MacOS/Picloom'],
  ['win32', 'x64', 'windows-amd64/Picloom.exe'],
]) {
  test(`dev builds and launches the regular app on ${platform}/${arch}`, () => {
    const { calls, status } = invoke(platform, arch);
    assert.equal(status, 0);
    assert.equal(calls.length, 2);
    assert.equal(calls[0].command, 'go');
    const target = `${platform === 'win32' ? 'windows' : platform}/${arch === 'x64' ? 'amd64' : arch}`;
    assert.deepEqual(calls[0].args, ['tool', 'mygo', 'build', '-platform', target, '-skip-installer', '-skip-dmg']);
    assert.equal(calls[1].command, path.join(root, 'dist-native', executable));
    assert.deepEqual(calls[1].args, []);
    for (const call of calls) {
      assert.equal(call.options.cwd, root);
      assert.equal(call.options.env.GOFLAGS, '');
      assert.equal(call.options.env.MYGO_INSPECTOR, '');
      assert.equal(call.options.env.IMAGE2AI_USER_DATA, '/isolated-data');
    }
  });
}

test('dev does not launch an old executable when the build fails', () => {
  const { calls, status } = invoke('darwin', 'arm64', 2);
  assert.equal(status, 2);
  assert.equal(calls.length, 1);
});
