//go:build !android

package tests

import "testing"

func TestGitBuildInfoIsFinalSettingsSection(t *testing.T) {
	runPDFSecurityUI(t, `
let buildInfo = {revision:'61ac520', tag:'release/<test>'};
handler = method => {
  if (method === 'init') return {...initial('Testperson', false), buildInfo};
  if (method === 'reports') return [];
  throw Error(method);
};
(async () => {
  run(script); await tick();
  const render = async () => {
    await run("rpc('init').then(applyInit).then(showSettings)");
    const section = all(root, n => n.tag === 'details').find(n => n.children[0].textContent === 'Build-Informationen');
    assert.ok(section, 'expected Build-Informationen');
    assert.equal(section.parent.children.at(-1), section, 'build info must be last');
    assert.equal(section.open, true, 'build info must be visible without opening it');
    return section;
  };
  let section = await render();
  assert.match(section.textContent, /Git-Commit: 61ac520/);
  assert.match(section.textContent, /Git-Tag: release\/<test>/);
  assert.equal(all(section, n => n.tag === 'test').length, 0);
  buildInfo = {revision:'6903b12'};
  section = await render();
  assert.match(section.textContent, /Git-Commit: 6903b12/);
  assert.doesNotMatch(section.textContent, /Git-Tag|61ac520/);
  buildInfo = undefined;
  section = await render();
  assert.match(section.textContent, /Keine Git-Informationen verfügbar/);
  assert.doesNotMatch(section.textContent, /Git-Commit|Git-Tag|6903b12/);
})().catch(err => { console.error(err); process.exitCode = 1 });`)
}
