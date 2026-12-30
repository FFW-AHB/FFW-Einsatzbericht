package tests

import (
	"os/exec"
	"testing"
)

func TestSettingsJSONPickerAcceptsAndroidDownloadMIME(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for the picker test")
	}
	const probe = `
const assert = require('node:assert/strict');
const source = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const start = source.indexOf('function pickSettingsJSON(');
assert.ok(start >= 0, 'settings has a dedicated JSON picker policy');
const end = source.indexOf('\nfunction ', start + 1);
const select = new Function('window', 'pickFile', source.slice(start, end) + ';return pickSettingsJSON');
for (const native of [true, false]) {
  const cb = () => {};
  let accept;
  const picker = select(native ? {FFWNative:{postMessage(){}}} : {}, (filter, callback) => {
    accept = filter;
    assert.equal(callback, cb);
  });
  picker(cb);
  if (native) assert.equal(accept, '', 'do not let Android exclude JSON reported as generic binary');
  else assert.equal(accept, '.json,application/json', 'keep the ordinary desktop/iOS filter');
}
const handler = source.match(/'Stammdaten aus JSON importieren',\s*\(\) => pickSettingsJSON\(\s*(async f => \{[\s\S]*?\n\s*\}\)),\s*'full'/);
assert.ok(handler, 'production button uses the Android-compatible picker');
(async () => {
  const calls = [], errors = [];
  const read = new Function('flush', 'rpc', 'applyInit', 'showSettings', 'notifyError', 'return (' + handler[1].slice(0, -1) + ')')(
    async () => {}, async (method, params) => { calls.push([method, params]); return {}; }, () => {}, () => {}, error => errors.push(error.message));
  await read({type:'application/octet-stream', text:async () => '{"fahrzeuge":["LF"]}'});
  assert.deepEqual(calls, [['settings.import', {import:{fahrzeuge:['LF']}}], ['init', undefined]]);
  for (const text of ['%PDF', '[]', 'null']) await read({text:async () => text});
  assert.equal(errors.length, 3);
  assert.equal(calls.length, 2, 'invalid selections never reach the import RPC');
})().catch(err => {console.error(err); process.exitCode = 1});`
	if out, err := exec.Command(node, "-e", probe).CombinedOutput(); err != nil {
		t.Fatalf("settings JSON picker: %v\n%s", err, out)
	}
}
