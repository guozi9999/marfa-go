import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { App, Button, Card, Col, Form, InputNumber, Row, Space, Tag, Typography } from 'antd';
import { ReloadOutlined, SaveOutlined, UndoOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { GameplayRates } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';

export const GameplayPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [form] = Form.useForm<GameplayRates>();
  const watched = Form.useWatch([], form);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);

  const loadRates = useCallback(
    async (useDefaults = false) => {
      setLoading(true);
      try {
        const data = useDefaults
          ? await gmApi.getGameplayDefaults()
          : await gmApi.getGameplay();
        form.setFieldsValue(data);
        if (useDefaults) {
          setDirty(true);
          message.info('已填入默认值，点击「保存配置」后生效。');
        } else {
          setDirty(false);
        }
      } catch (err) {
        message.error(`读取配置失败：${(err as Error).message}`);
      } finally {
        setLoading(false);
      }
    },
    [form, message],
  );

  useEffect(() => {
    void loadRates(false);
  }, [loadRates]);

  const handleSave = useCallback(
    async (values: GameplayRates) => {
      setSaving(true);
      try {
        const res = await gmApi.saveGameplay(values);
        setApplied(res.applied);
        setDirty(false);
        message.success(res.applied ? '配置已保存并热生效！' : '配置已保存，游戏服务端启动时读取。');
      } catch (err) {
        message.error(`保存失败：${(err as Error).message}`);
      } finally {
        setSaving(false);
      }
    },
    [message],
  );

  useUnsavedGuard(dirty, () => form.submit());

  const handleReload = () => {
    if (!dirty) return void loadRates(false);
    modal.confirm({
      title: '丢弃未保存修改并重新加载？',
      okText: '确认重载',
      okButtonProps: { danger: true },
      onOk: () => loadRates(false),
    });
  };

  return (
    <div>
      <PageHeader
        title="玩法倍率配置"
        description="调整全服刷怪倍率、分级杀怪经验倍率、装备爆率倍率与角色行动速度；保存后立即写入并自动热重载（Ctrl+S）。"
        dirty={dirty}
        applied={applied}
        extra={
          <>
            <Button icon={<UndoOutlined />} disabled={loading || saving} onClick={() => void loadRates(true)}>
              填入默认值
            </Button>
            <Button icon={<ReloadOutlined />} loading={loading} disabled={saving} onClick={handleReload}>
              重新加载
            </Button>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={saving}
              disabled={loading}
              onClick={() => form.submit()}
            >
              保存配置
            </Button>
          </>
        }
      />

      <Form
        form={form}
        layout="vertical"
        onValuesChange={() => setDirty(true)}
        onFinish={(v) => void handleSave(v)}
      >
        <Space direction="vertical" size={16} style={{ width: '100%' }}>
          <Row gutter={[16, 16]} align="stretch">
            <Col xs={24} md={12}>
              <Card size="small" className="gm-card gm-card-full" title="刷怪数量倍率">
                <Form.Item
                  name="spawnMultiplier"
                  label="全局刷怪数量倍率（1–100 倍）"
                  rules={[{ required: true, message: '请输入刷怪倍率' }]}
                  style={{ marginBottom: 10 }}
                >
                  <InputNumber min={1} max={100} precision={0} suffix="倍" style={{ width: '100%' }} />
                </Form.Item>
                <Typography.Text type="secondary" style={{ fontSize: 12.5, lineHeight: 1.6 }}>
                  倍率作用于每个刷新点的目标存量；提高会安排补怪，调低后随击杀逐步下降。单点基础数量与刷新间隔请前往{' '}
                  <Link to="/spawns">怪物刷新配置</Link> 调整。
                </Typography.Text>
              </Card>
            </Col>

            <Col xs={24} md={12}>
              <Card size="small" className="gm-card gm-card-full" title="装备爆率倍率">
                <Form.Item
                  name="dropMultiplier"
                  label="全局装备爆率倍率（1–1000 倍）"
                  rules={[{ required: true, message: '请输入爆率倍率' }]}
                  style={{ marginBottom: 10 }}
                >
                  <InputNumber min={1} max={1000} precision={0} suffix="倍" style={{ width: '100%' }} />
                </Form.Item>
                <Typography.Text type="secondary" style={{ fontSize: 12.5, lineHeight: 1.6 }}>
                  装备条目原始掉率乘以该倍率，单个条目最高 100%。金币与消耗品按各自{' '}
                  <Link to="/drops">怪物爆率表</Link> 独立结算。
                </Typography.Text>
              </Card>
            </Col>
          </Row>

          <Card size="small" className="gm-card" title="分级杀怪经验倍率">
            <Row gutter={[16, 4]}>
              <Col xs={12} sm={6}>
                <Form.Item name="lowExpLevel" label="一档等级界限" rules={[{ required: true }]}>
                  <InputNumber min={1} max={65535} precision={0} suffix="级" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="lowExpMultiplier" label="低于一档倍率" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} suffix="倍" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="midExpLevel" label="二档等级界限" rules={[{ required: true }]}>
                  <InputNumber min={1} max={65535} precision={0} suffix="级" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="midExpMultiplier" label="二档经验倍率" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} suffix="倍" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="highExpLevel" label="三档等级界限" rules={[{ required: true }]}>
                  <InputNumber min={1} max={65535} precision={0} suffix="级" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="highExpMultiplier" label="三档经验倍率" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} suffix="倍" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="expMultiplier" label="三档及以上倍率" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} suffix="倍" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>

            {watched?.lowExpLevel && (
              <div className="subtle-panel" style={{ marginTop: 4 }}>
                <Space wrap size={[8, 6]}>
                  <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
                    当前生效阶梯预览：
                  </Typography.Text>
                  <Tag color="blue" style={{ margin: 0 }}>
                    &lt; {watched.lowExpLevel} 级：{watched.lowExpMultiplier}×
                  </Tag>
                  <Tag color="cyan" style={{ margin: 0 }}>
                    {watched.lowExpLevel}–{Math.max(watched.lowExpLevel, (watched.midExpLevel || 0) - 1)} 级：
                    {watched.midExpMultiplier}×
                  </Tag>
                  <Tag color="geekblue" style={{ margin: 0 }}>
                    {watched.midExpLevel}–{Math.max(watched.midExpLevel || 0, (watched.highExpLevel || 0) - 1)} 级：
                    {watched.highExpMultiplier}×
                  </Tag>
                  <Tag style={{ margin: 0 }}>
                    ≥ {watched.highExpLevel} 级：{watched.expMultiplier}×
                  </Tag>
                </Space>
              </div>
            )}
          </Card>

          <Card size="small" className="gm-card" title="角色行动与施法速度">
            <Row gutter={[16, 4]}>
              <Col xs={12} sm={6}>
                <Form.Item name="moveSpeed" label="移动速度（10–300%）" rules={[{ required: true }]}>
                  <InputNumber min={10} max={300} precision={0} suffix="%" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="attackSpeed" label="物理攻速（10–300%）" rules={[{ required: true }]}>
                  <InputNumber min={10} max={300} precision={0} suffix="%" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="magicSpeed" label="魔法施法速度（1–500%）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={500} precision={0} suffix="%" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="taoistSpeed" label="道术施法速度（1–500%）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={500} precision={0} suffix="%" style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
            <Typography.Text type="secondary" style={{ fontSize: 12.5 }}>
              100% 为原速，200% 将动作间隔减半。魔法与道术分别控制法师和道士技能的通用施法间隔，保存后自动推送至在线角色。
            </Typography.Text>
          </Card>
        </Space>
      </Form>
    </div>
  );
};
