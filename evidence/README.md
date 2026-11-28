# 证据：无效/已删除 LOOP 派发的失败任务与阻塞状态

- before-fix-1-detail.png：手动触发前，需求 SWP-13 为「待处理」。
- before-fix-2-toast.png：触发后提示 workflow not found（400）。
- before-fix-3-after-reload.png：刷新后需求变为「已阻塞」，并留下 workflow 为 ghost-loop 的失败任务。
- sched-before-fix.png：定时任务指向已删除 LOOP，启动后需求 SBG-1 被置为「已阻塞」。
- after-fix-2-toast.png：修复后同样操作提示「LOOP ghost-loop 不存在或已被删除，请重新选择」。
- after-fix-3-after-reload.png：修复后需求保持「待处理」，没有任务。
- sched-after-fix.png：修复后定时任务失败，但需求 SFX-1 保持「待处理」。
