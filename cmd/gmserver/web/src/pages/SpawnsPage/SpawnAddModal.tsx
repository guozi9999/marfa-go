import React, { useEffect } from 'react';
import { AutoComplete, Col, Form, InputNumber, Modal, Row, Typography } from 'antd';
import type { SpawnEntry } from '../../api/types';
import { mapTitle, resolveMapId } from './utils';

interface SpawnAddModalProps {
  open: boolean;
  defaultMap: string;
  mapNames: Record<string, string>;
  mapOptions: Array<{ value: string; label: string }>;
  monsterOptions: Array<{ value: string; label: string }>;
  maxCount: number;
  maxInterval: number;
  defaultMinutes: number;
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (entry: SpawnEntry) => Promise<boolean>;
}

export const SpawnAddModal: React.FC<SpawnAddModalProps> = ({
  open,
  defaultMap,
  mapNames,
  mapOptions,
  monsterOptions,
  maxCount,
  maxInterval,
  defaultMinutes,
  submitting,
  onCancel,
  onSubmit,
}) => {
  const [form] = Form.useForm<SpawnEntry>();
  const watchedMap = Form.useWatch('mapName', form) || '';
  const resolvedId = resolveMapId(watchedMap, mapNames);
  const resolvedTitle = mapTitle(resolvedId, mapNames);

  useEffect(() => {
    if (open) {
      form.setFieldsValue({
        mapName: defaultMap || '',
        name: '',
        x: 100,
        y: 100,
        range: 10,
        count: 10,
        interval: defaultMinutes || 10,
      });
    }
  }, [open, defaultMap, defaultMinutes, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    const mapName = resolveMapId(values.mapName, mapNames);
    const name = values.name.trim();
    const ok = await onSubmit({
      mapName,
      name,
      x: values.x,
      y: values.y,
      range: values.range,
      count: values.count,
      interval: values.interval,
    });
    if (ok) {
      form.resetFields();
      onCancel();
    }
  };

  return (
    <Modal
      title="新增怪物刷新点"
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      confirmLoading={submitting}
      okText="添加并立即保存"
      destroyOnHidden
      width={560}
    >
      <Form form={form} layout="vertical" style={{ marginTop: 12 }}>
        <Row gutter={12}>
          <Col span={12}>
            <Form.Item
              name="mapName"
              label="地图编号或名称"
              rules={[{ required: true, whitespace: true, message: '请输入地图编号或名称' }]}
              extra={
                watchedMap ? (
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {resolvedTitle !== resolvedId
                      ? `目标地图：${resolvedTitle} (${resolvedId})`
                      : `地图编号：${resolvedId}`}
                  </Typography.Text>
                ) : null
              }
            >
              <AutoComplete
                options={mapOptions}
                placeholder="如 0、3 或 赤月魔穴"
                filterOption={(input, option) => {
                  const q = input.trim().toLowerCase();
                  return (
                    (option?.value?.toLowerCase().includes(q) ?? false) ||
                    (option?.label?.toLowerCase().includes(q) ?? false)
                  );
                }}
              />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              name="name"
              label="怪物名称"
              rules={[{ required: true, whitespace: true, message: '请输入怪物名称' }]}
            >
              <AutoComplete
                options={monsterOptions}
                placeholder="输入或选择怪物"
                filterOption={(input, option) =>
                  (option?.value?.toLowerCase().includes(input.trim().toLowerCase()) ?? false)
                }
              />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={12}>
          <Col span={8}>
            <Form.Item
              name="x"
              label="X 坐标"
              rules={[{ required: true, message: '必填' }]}
            >
              <InputNumber min={0} max={99999} precision={0} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item
              name="y"
              label="Y 坐标"
              rules={[{ required: true, message: '必填' }]}
            >
              <InputNumber min={0} max={99999} precision={0} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item
              name="range"
              label="刷新半径（格）"
              rules={[{ required: true, message: '必填' }]}
            >
              <InputNumber min={0} max={5000} precision={0} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={12}>
          <Col span={12}>
            <Form.Item
              name="count"
              label="基础数量"
              rules={[{ required: true, message: '必填' }]}
            >
              <InputNumber min={1} max={maxCount} precision={0} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
          <Col span={12}>
            <Form.Item
              name="interval"
              label="刷新间隔（分钟）"
              rules={[{ required: true, message: '必填' }]}
            >
              <InputNumber min={1} max={maxInterval} precision={0} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
        </Row>
      </Form>
    </Modal>
  );
};
