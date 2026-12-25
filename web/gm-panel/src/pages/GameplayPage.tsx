import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { App, Button, Card, Col, Form, InputNumber, Row, Space, Tag, Typography } from 'antd';
import { ReloadOutlined, SaveOutlined, UndoOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { GameplayRates } from '../api/types';

export const GameplayPage: React.FC = () => {
  const { message } = App.useApp();
  const [form] = Form.useForm<GameplayRates>();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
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
          message.info('已填入默认值，点击「保存配置」后生效。');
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

  const handleSave = async (values: GameplayRates) => {
    setSaving(true);
    try {
      const res = await gmApi.saveGameplay(values);
      setApplied(res.applied);
      message.success(res.applied ? '配置已保存并热生效！' : '配置已保存，游戏服务端启动时读取。');
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div style={{ maxWidth: 960 }}>
      <div className="page-header-row">
        <div>
          <Space align="center">
            <Typography.Title level={3} className="page-title">
              玩法倍率配置
            </Typography.Title>
            {applied === true && <Tag color="success">已热生效</Tag>}
            {applied === false && <Tag color="warning">待开服读取</Tag>}
          </Space>
          <Typography.Paragraph className="page-desc">
            调整全服刷怪倍率、分级杀怪经验倍率、装备爆率倍率与角色行动速度；保存后立即写入并自动热重载。
          </Typography.Paragraph>
        </div>
        <Space>
          <Button icon={<UndoOutlined />} disabled={loading || saving} onClick={() => void loadRates(true)}>
            恢复默认值
          </Button>
          <Button icon={<ReloadOutlined />} loading={loading} disabled={saving} onClick={() => void loadRates(false)}>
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
        </Space>
      </div>

      <Form form={form} layout="vertical" onFinish={(v) => void handleSave(v)}>
        <Space direction="vertical" size={16} style={{ width: '100%' }}>
          <Card size="small" title="刷怪数量">
            <Row gutter={16}>
              <Col xs={24} sm={8}>
                <Form.Item name="spawnMultiplier" label="刷怪数量倍率（倍）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={100} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
            <Typography.Text type="secondary" style={{ fontSize: 13 }}>
              倍率作用于每个刷新点的目标存量；提高会安排补怪，调低后随击杀逐步下降。基础数量与间隔请前往{' '}
              <Link to="/spawns">怪物刷新配置</Link> 调整。
            </Typography.Text>
          </Card>

          <Card size="small" title="分级杀怪经验">
            <Row gutter={16}>
              <Col xs={12} sm={6}>
                <Form.Item name="lowExpLevel" label="一档等级界限" rules={[{ required: true }]}>
                  <InputNumber min={1} max={65535} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="lowExpMultiplier" label="低于一档倍率（倍）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="midExpLevel" label="二档等级界限" rules={[{ required: true }]}>
                  <InputNumber min={1} max={65535} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="midExpMultiplier" label="二档经验倍率（倍）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="highExpLevel" label="三档等级界限" rules={[{ required: true }]}>
                  <InputNumber min={1} max={65535} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="highExpMultiplier" label="三档经验倍率（倍）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="expMultiplier" label="三档及以上倍率（倍）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
            <Typography.Text type="secondary" style={{ fontSize: 13 }}>
              按结算前角色等级选择对应倍率。默认 40 级以下 100 倍、40–59 级 30 倍、60–79 级 10 倍、80 级及以上 1 倍。
            </Typography.Text>
          </Card>

          <Card size="small" title="装备爆率">
            <Row gutter={16}>
              <Col xs={24} sm={8}>
                <Form.Item name="dropMultiplier" label="装备爆率倍率（倍）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={1000} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
            <Typography.Text type="secondary" style={{ fontSize: 13 }}>
              装备条目原始掉率乘以该倍率，单个条目最高 100%。金币与消耗品按各自掉落表结算。
            </Typography.Text>
          </Card>

          <Card size="small" title="角色行动速度">
            <Row gutter={16}>
              <Col xs={12} sm={6}>
                <Form.Item name="moveSpeed" label="移动速度（%）" rules={[{ required: true }]}>
                  <InputNumber min={10} max={300} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="attackSpeed" label="物理攻速（%）" rules={[{ required: true }]}>
                  <InputNumber min={10} max={300} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="magicSpeed" label="魔法施法速度（%）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={500} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
              <Col xs={12} sm={6}>
                <Form.Item name="taoistSpeed" label="道术施法速度（%）" rules={[{ required: true }]}>
                  <InputNumber min={1} max={500} precision={0} style={{ width: '100%' }} />
                </Form.Item>
              </Col>
            </Row>
            <Typography.Text type="secondary" style={{ fontSize: 13 }}>
              100% 为原速，200% 将动作间隔减半。魔法与道术分别控制法师和道士技能的通用施法间隔。
            </Typography.Text>
          </Card>
        </Space>
      </Form>
    </div>
  );
};
