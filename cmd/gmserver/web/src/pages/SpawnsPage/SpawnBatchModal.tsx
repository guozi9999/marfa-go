import React, { useEffect } from 'react';
import { Alert, Form, InputNumber, Modal, Radio } from 'antd';

interface BatchValues {
  mode: 'set' | 'scale';
  interval?: number | null;
  count?: number | null;
}

interface SpawnBatchModalProps {
  open: boolean;
  targetCount: number;
  maxCount: number;
  maxInterval: number;
  onCancel: () => void;
  onApply: (mode: 'set' | 'scale', interval?: number, count?: number) => { ok: boolean; error?: string };
}

export const SpawnBatchModal: React.FC<SpawnBatchModalProps> = ({
  open,
  targetCount,
  maxCount,
  maxInterval,
  onCancel,
  onApply,
}) => {
  const [form] = Form.useForm<BatchValues>();
  const mode = Form.useWatch('mode', form) ?? 'set';
  const [errorText, setErrorText] = React.useState<string>('');

  useEffect(() => {
    if (open) {
      form.setFieldsValue({ mode: 'set', interval: null, count: null });
      setErrorText('');
    }
  }, [open, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    const interval = values.interval == null ? undefined : Number(values.interval);
    const count = values.count == null ? undefined : Number(values.count);
    const res = onApply(values.mode, interval, count);
    if (!res.ok) {
      setErrorText(res.error || '批量调整失败');
      return;
    }
    onCancel();
  };

  return (
    <Modal
      title="批量调整筛选结果"
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      okText="应用到筛选结果"
      destroyOnHidden
      width={460}
    >
      <Alert
        type="info"
        showIcon
        message={`将对当前筛选出的 ${targetCount} 条刷新点（排除待删除项）生效，应用后需点击「保存修改」才会落盘。`}
        style={{ marginBottom: 16 }}
      />
      {errorText && (
        <Alert type="error" showIcon message={errorText} style={{ marginBottom: 16 }} />
      )}
      <Form form={form} layout="vertical">
        <Form.Item name="mode" label="调整方式">
          <Radio.Group optionType="button" buttonStyle="solid">
            <Radio.Button value="set">设为指定值</Radio.Button>
            <Radio.Button value="scale">按百分比缩放</Radio.Button>
          </Radio.Group>
        </Form.Item>

        <Form.Item
          name="interval"
          label={mode === 'scale' ? '刷新间隔比例（%，留空不修改）' : '刷新间隔（分钟，留空不修改）'}
        >
          <InputNumber
            min={1}
            max={mode === 'scale' ? 10000 : maxInterval}
            precision={0}
            placeholder={mode === 'scale' ? '例如 50 表示减半' : '不修改'}
            style={{ width: '100%' }}
          />
        </Form.Item>

        <Form.Item
          name="count"
          label={mode === 'scale' ? '基础数量比例（%，留空不修改）' : '基础数量（留空不修改）'}
        >
          <InputNumber
            min={1}
            max={mode === 'scale' ? 10000 : maxCount}
            precision={0}
            placeholder={mode === 'scale' ? '例如 200 表示翻倍' : '不修改'}
            style={{ width: '100%' }}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
};
