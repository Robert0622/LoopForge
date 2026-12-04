// 定时任务页：新建 AI 定时任务的 Cron 预览走真实接口，发布的共享预检从任务行
// ⋯ 菜单打开「发布共享」。两条路径都只在浏览器里通过用户操作才会被请求到。
import {test, expect, watchErrors} from './fixtures.mjs';
import {cfg, uid} from '../lib/env.mjs';

test.describe.serial('定时任务', () => {
  const jobName = `E2E UI 定时 ${cfg.runTag}`;
  let jobId = '';

  test.afterAll(async ({request}) => {
    if (!jobId) return;
    await request.delete(`/api/schedule-jobs/${jobId}`, {headers: {Authorization: `Bearer ${cfg.token}`}});
  });

  test('新建 AI 定时任务：切到 Cron 后展示下次执行时间', async ({page}) => {
    const errors = watchErrors(page);
    await page.goto('/#/aiSchedules');
    await expect(page.locator('#pageTitle')).toHaveText('定时任务');
    await page.click('#newAISchedule');
    const form = page.locator('#scheduleJobForm');
    await expect(form).toBeVisible();
    await form.locator('[data-schedule-tab="cron"]').click();
    const cron = form.locator('input[name="cron"]');
    await expect(cron).toBeVisible();
    const preview = form.locator('#scheduleTimingPreview');
    const answer = page.waitForResponse(r => r.url().includes('/api/schedule-jobs/cron-preview') && r.status() === 200);
    await cron.fill('15 8 * * *');
    await answer;
    await expect(preview).not.toHaveText('', {timeout: 10_000});
    await expect(form.locator('#scheduleCronMeaning')).not.toHaveText('');
    await expect(page.locator('#scheduleModal .modal-close').first()).toBeVisible();
    await page.keyboard.press('Escape');
    expect(errors).toEqual([]);
  });

  test('任务 ⋯ 菜单的「发布共享」打开预检并列出依赖资产', async ({page, request}) => {
    jobId = uid('ui-pub');
    const created = await request.post('/api/schedule-jobs', {
      headers: {Authorization: `Bearer ${cfg.token}`},
      data: {id: jobId, name: jobName, projectId: cfg.projectId, enabled: false, skipDispatch: true,
        assistantPrompt: '自动化测试：汇总本周需求进展，不要执行任何操作。', cron: '0 9 * * 1'},
    });
    expect(created.ok(), await created.text()).toBeTruthy();
    const errors = watchErrors(page);
    await page.goto('/#/aiSchedules');
    await expect(page.locator('#pageTitle')).toHaveText('定时任务');
    const row = page.locator(`.schedule-job-main[data-edit-schedule="${jobId}"]`);
    await expect(row).toBeVisible({timeout: 15_000});
    await page.locator(`[data-schedule-menu="${jobId}"]`).click();
    const publish = page.locator(`[data-publish-schedule="${jobId}"]`);
    await expect(publish).toBeVisible();
    const preview = page.waitForResponse(r => r.url().includes(`/api/schedule-jobs/${jobId}/publish-preview`));
    await publish.click();
    const response = await preview;
    expect(response.status()).toBe(200);
    await expect(page.locator('#sharedSchedulePublishModal')).toHaveClass(/\bopen\b/);
    // 预检完成后错误行清空、表单可编辑；没有引用资产时依赖区保持隐藏。
    await expect(page.locator('#sharedSchedulePublishError')).toHaveText('', {timeout: 15_000});
    await expect(page.locator('#sharedSchedulePublishForm input[name="name"]')).toHaveValue(jobName);
    await expect(page.locator('#sharedSchedulePublishForm textarea[name="prompt"]')).not.toHaveValue('');
    await expect(page.locator('#sharedSchedulePublishForm [type="submit"]')).toBeEnabled();
    await expect(page.locator('#sharedSchedulePublishReferences')).toHaveText('此版本没有引用资产');
    await page.locator('#sharedSchedulePublishModal .modal-close').first().click();
    await expect(page.locator('#sharedSchedulePublishModal')).not.toHaveClass(/\bopen\b/);
    expect(errors).toEqual([]);
  });
});