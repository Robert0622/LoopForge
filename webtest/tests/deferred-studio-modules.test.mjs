import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Opening a chat directly (?chatSession=) serves the studio modules inside a
// template (internal/httpapi/studio.go). They must not load until the chat
// signals its transcript settled, and a rail click made before then must run
// once the modules have bound their handlers.

test('studio modules wait for the chat preview and replay an early rail click', async (t) => {
  const app = await loadApp({ chatSession: 'session-42', hash: '/collaboration/session-42' });
  t.after(app.close);
  const frame = app.document.querySelector('#chatNextFrame');
  assert.ok(app.document.getElementById('studioModules'), 'index is served with the template');
  assert.equal(app.evaluate('deferShellActions'), true);
  await settle(8);
  assert.deepEqual(app.lateScripts, [], 'no studio module loads before the chat settles');
  assert.equal(app.router.calls.filter(call => call.path === '/api/bootstrap').length, 0);
  assert.equal(app.evaluate('typeof renderIssues'), 'undefined');

  // The user picks the requirement list while the console is still downloading.
  const issues = app.document.querySelector('#platformRail [data-view="issues"]');
  issues.click();
  assert.equal(app.evaluate('state.currentView'), 'collaboration', 'the early click is held, not dropped');

  const signal = source => app.window.dispatchEvent(new app.window.MessageEvent('message', {
    data: { type: 'agentflow-chat-preview-settled' }, origin: app.window.location.origin, source,
  }));
  signal(app.window);
  await settle(8);
  assert.deepEqual(app.lateScripts, [], 'a message from another window does not release the modules');

  signal(frame.contentWindow);
  await app.evaluate('studioBoot');
  await settle(8);
  assert.ok(app.lateScripts.length > 40, `studio modules loaded: ${app.lateScripts.length}`);
  assert.equal(app.lateScripts[0], '/app/assistant-models.js', 'modules load in document order');
  assert.equal(app.lateScripts.at(-1), '/orchestrate.js?v=20261121roles');
  assert.ok(app.lateScripts.every(src => src !== '/app/start.js' && src !== '/app.js'), 'shell scripts are not loaded twice');
  assert.equal(app.evaluate('deferShellActions'), false);
  assert.equal(app.evaluate('state.currentView'), 'issues', 'the held rail click runs after boot');
});
