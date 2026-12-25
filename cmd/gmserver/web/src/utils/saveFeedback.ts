import type { MessageInstance } from 'antd/es/message/interface';
import type { HookAPI } from 'antd/es/modal/useModal';
import { ApiError } from '../api/client';
import type { ReloadResult } from '../api/types';

export function notifySaveResult(
  message: MessageInstance,
  res: Partial<ReloadResult>,
  appliedMsg: string,
  savedOnlyMsg: string,
) {
  if (res.reloadError) {
    message.warning(`已保存到磁盘，但热重载报错：${res.reloadError}`, 5);
  } else if (res.applied) {
    message.success(appliedMsg);
  } else {
    message.success(savedOnlyMsg);
  }
}

export function handleSaveError(
  err: unknown,
  message: MessageInstance,
  modal: HookAPI,
  fileLabel: string,
  onReload: () => Promise<void> | void,
) {
  if (err instanceof ApiError && err.status === 409) {
    modal.confirm({
      title: '配置版本冲突',
      content: `${fileLabel} 已被其他窗口或操作修改，当前修改无法覆盖保存。是否立即重新加载最新配置？`,
      okText: '重新加载',
      cancelText: '稍后处理',
      onOk: () => onReload(),
    });
    return;
  }
  message.error(`保存失败：${(err as Error).message}`);
}

export function filterAutoOption(input: string, option?: { value?: string; label?: string }): boolean {
  const q = input.trim().toLowerCase();
  if (!q) return true;
  return (
    (option?.value?.toLowerCase().includes(q) ?? false) ||
    (option?.label?.toLowerCase().includes(q) ?? false)
  );
}
