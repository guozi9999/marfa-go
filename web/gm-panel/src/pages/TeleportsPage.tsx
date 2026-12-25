import React, { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Card,
  Col,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Space,
  Table,
  Typography,
} from 'antd';
import { DeleteOutlined, PlusOutlined, SaveOutlined, UndoOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { TeleportConfig, TeleportRegion, TeleportTown } from '../api/types';

interface DeepTitleRow {
  id: string;
  title: string;
}

export const TeleportsPage: React.FC = () => {
  const { message } = App.useApp();
  const [exists, setExists] = useState(false);
  const [standardFee, setStandardFee] = useState<number | null>(null);
  const [deepDungeonFee, setDeepDungeonFee] = useState<number | null>(null);
  const [noDirectMaps, setNoDirectMaps] = useState('');
  const [towns, setTowns] = useState<TeleportTown[]>([]);
  const [regions, setRegions] = useState<TeleportRegion[]>([]);
  const [deepTitles, setDeepTitles] = useState<DeepTitleRow[]>([]);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getTeleports();
      setExists(data.exists);
      const c = data.config || {};
      setStandardFee(c.standardFee ?? null);
      setDeepDungeonFee(c.deepDungeonFee ?? null);
      setNoDirectMaps((c.noDirectMaps || []).join(', '));
      setTowns((c.towns || []).map((t) => ({ ...t })));
      setRegions((c.regions || []).map((r) => ({ ...r })));
      setDeepTitles(Object.entries(c.deepDungeonTitles || {}).map(([id, title]) => ({ id, title })));
    } catch (err) {
      message.error(`加载传送配置失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleSave = async () => {
    setBusy(true);
    try {
      const payload: TeleportConfig = {};
      if (standardFee != null) payload.standardFee = standardFee;
      if (deepDungeonFee != null) payload.deepDungeonFee = deepDungeonFee;
      const nd = noDirectMaps.split(/[,，\s]+/).map((s) => s.trim()).filter(Boolean);
      if (nd.length) payload.noDirectMaps = nd;
      if (towns.length) payload.towns = towns;
      if (regions.length) payload.regions = regions;
      const deepMap: Record<string, string> = {};
      for (const d of deepTitles) {
        if (d.id.trim() && d.title.trim()) deepMap[d.id.trim()] = d.title.trim();
      }
      if (Object.keys(deepMap).length) payload.deepDungeonTitles = deepMap;

      const res = await gmApi.saveTeleports(payload);
      setExists(true);
      if (res.data.reloadError) {
        message.warning(`已保存，但热重载失败：${res.data.reloadError}`);
      } else {
        message.success(res.data.applied ? '传送配置已保存并热重载！' : '传送配置已保存（待开服读取）。');
      }
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const handleReset = async () => {
    setBusy(true);
    try {
      const res = await gmApi.resetTeleports();
      await loadAll();
      message.success(res.applied ? '已恢复内置默认并热生效。' : '已删除自定义覆盖文件。');
    } catch (err) {
      message.error(`重置失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div style={{ maxWidth: 1080 }}>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            传送员配置
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            覆盖传送费用、禁直达地图、城镇站点、区域分组与 BOSS 顶层直达标题（gameplay/teleports.jsonc）。
          </Typography.Paragraph>
        </div>
        <Space>
          <Popconfirm title="确定删除覆盖文件并恢复内置默认吗？" onConfirm={handleReset}>
            <Button danger icon={<UndoOutlined />} disabled={busy}>恢复内置默认</Button>
          </Popconfirm>
          <Button type="primary" icon={<SaveOutlined />} loading={busy} onClick={() => void handleSave()}>
            保存并热重载
          </Button>
        </Space>
      </div>

      <Alert
        type={exists ? 'info' : 'warning'}
        showIcon
        style={{ marginBottom: 16 }}
        message={
          exists
            ? '当前已加载自定义传送覆盖文件 gameplay/teleports.jsonc，留空的分组将沿用内置默认。'
            : '当前使用服务端内置默认传送目录；填写任意项并保存即可生成覆盖文件。'
        }
      />

      <Space direction="vertical" size={16} style={{ width: '100%' }}>
        <Card size="small" title="基础传送费用与禁直达地图">
          <Row gutter={[16, 12]}>
            <Col xs={24} sm={12}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>标准/城镇传送费（金币，默认 2000）</Typography.Text>
              <InputNumber
                min={0}
                placeholder="2000"
                style={{ width: '100%', marginTop: 4 }}
                value={standardFee}
                onChange={setStandardFee}
              />
            </Col>
            <Col xs={24} sm={12}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>BOSS 顶层直达费（金币，默认 200000）</Typography.Text>
              <InputNumber
                min={0}
                placeholder="200000"
                style={{ width: '100%', marginTop: 4 }}
                value={deepDungeonFee}
                onChange={setDeepDungeonFee}
              />
            </Col>
            <Col span={24}>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>禁止直达地图编号（英文逗号分隔）</Typography.Text>
              <Input
                style={{ marginTop: 4 }}
                placeholder="例如 t1061, t2061, q011"
                value={noDirectMaps}
                onChange={(e) => setNoDirectMaps(e.target.value)}
              />
            </Col>
          </Row>
        </Card>

        <Card
          size="small"
          title="城镇传送站点覆盖（留空沿用内置 11 城）"
          extra={
            <Button size="small" icon={<PlusOutlined />} onClick={() => setTowns((p) => [...p, { name: '', map: '0', x: 329, y: 270 }])}>
              添加城镇
            </Button>
          }
        >
          <Table
            rowKey={(_, i) => String(i)}
            size="small"
            pagination={false}
            dataSource={towns}
            columns={[
              {
                title: '城镇名称',
                render: (_, t, idx) => (
                  <Input size="small" value={t.name} onChange={(e) => setTowns((p) => { const n = [...p]; n[idx] = { ...n[idx], name: e.target.value }; return n; })} />
                ),
              },
              {
                title: '地图编号',
                width: 140,
                render: (_, t, idx) => (
                  <Input size="small" value={t.map} onChange={(e) => setTowns((p) => { const n = [...p]; n[idx] = { ...n[idx], map: e.target.value }; return n; })} />
                ),
              },
              {
                title: 'X',
                width: 100,
                render: (_, t, idx) => (
                  <InputNumber size="small" min={0} value={t.x} onChange={(v) => setTowns((p) => { const n = [...p]; n[idx] = { ...n[idx], x: v ?? 0 }; return n; })} />
                ),
              },
              {
                title: 'Y',
                width: 100,
                render: (_, t, idx) => (
                  <InputNumber size="small" min={0} value={t.y} onChange={(v) => setTowns((p) => { const n = [...p]; n[idx] = { ...n[idx], y: v ?? 0 }; return n; })} />
                ),
              },
              {
                title: '',
                width: 50,
                render: (_, __, idx) => (
                  <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => setTowns((p) => p.filter((_, i) => i !== idx))} />
                ),
              },
            ]}
          />
        </Card>

        <Card
          size="small"
          title="区域分档与统一收费覆盖（留空沿用内置 6 组）"
          extra={
            <Button size="small" icon={<PlusOutlined />} onClick={() => setRegions((p) => [...p, { key: 'custom', title: '自定义区域', minPower: 0, fee: 2000 }])}>
              添加区域
            </Button>
          }
        >
          <Table
            rowKey={(_, i) => String(i)}
            size="small"
            pagination={false}
            dataSource={regions}
            columns={[
              {
                title: '分组键',
                width: 140,
                render: (_, r, idx) => (
                  <Input size="small" value={r.key} onChange={(e) => setRegions((p) => { const n = [...p]; n[idx] = { ...n[idx], key: e.target.value }; return n; })} />
                ),
              },
              {
                title: '中文标题',
                render: (_, r, idx) => (
                  <Input size="small" value={r.title} onChange={(e) => setRegions((p) => { const n = [...p]; n[idx] = { ...n[idx], title: e.target.value }; return n; })} />
                ),
              },
              {
                title: '强度门槛',
                width: 130,
                render: (_, r, idx) => (
                  <InputNumber size="small" min={0} value={r.minPower} onChange={(v) => setRegions((p) => { const n = [...p]; n[idx] = { ...n[idx], minPower: v ?? 0 }; return n; })} />
                ),
              },
              {
                title: '传送费（金币）',
                width: 140,
                render: (_, r, idx) => (
                  <InputNumber size="small" min={0} value={r.fee} onChange={(v) => setRegions((p) => { const n = [...p]; n[idx] = { ...n[idx], fee: v ?? 0 }; return n; })} />
                ),
              },
              {
                title: '',
                width: 50,
                render: (_, __, idx) => (
                  <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => setRegions((p) => p.filter((_, i) => i !== idx))} />
                ),
              },
            ]}
          />
        </Card>

        <Card
          size="small"
          title="BOSS 顶层展示名称覆盖（留空沿用内置 22 处顶层）"
          extra={
            <Button size="small" icon={<PlusOutlined />} onClick={() => setDeepTitles((p) => [...p, { id: '', title: '' }])}>
              添加映射
            </Button>
          }
        >
          <Table
            rowKey={(_, i) => String(i)}
            size="small"
            pagination={false}
            dataSource={deepTitles}
            columns={[
              {
                title: '地图编号',
                width: 180,
                render: (_, d, idx) => (
                  <Input size="small" value={d.id} onChange={(e) => setDeepTitles((p) => { const n = [...p]; n[idx] = { ...n[idx], id: e.target.value }; return n; })} />
                ),
              },
              {
                title: '显示标题',
                render: (_, d, idx) => (
                  <Input size="small" value={d.title} onChange={(e) => setDeepTitles((p) => { const n = [...p]; n[idx] = { ...n[idx], title: e.target.value }; return n; })} />
                ),
              },
              {
                title: '',
                width: 50,
                render: (_, __, idx) => (
                  <Button size="small" type="text" danger icon={<DeleteOutlined />} onClick={() => setDeepTitles((p) => p.filter((_, i) => i !== idx))} />
                ),
              },
            ]}
          />
        </Card>
      </Space>
    </div>
  );
};
