import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  App,
  Button,
  Card,
  Col,
  Empty,
  Input,
  InputNumber,
  Pagination,
  Popconfirm,
  Row,
  Select,
  Space,
  Tag,
  Typography,
} from 'antd';
import { CopyOutlined, DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { ItemDef } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { handleSaveError, notifySaveResult } from '../utils/saveFeedback';

type ItemFieldSpec = [keyof ItemDef, string, 'number' | 'text'];

const BASIC_FIELDS: ItemFieldSpec[] = [
  ['idx', '编号 Idx', 'number'],
  ['name', '名称 Name', 'text'],
  ['stdMode', '分类 StdMode', 'number'],
  ['shape', '外观形态 Shape', 'number'],
  ['looks', '图标 Looks', 'number'],
  ['weight', '重量 Weight', 'number'],
  ['duraMax', '最大持久 DuraMax', 'number'],
  ['price', '基础价格 Price', 'number'],
];

const COMBAT_FIELDS: ItemFieldSpec[] = [
  ['dc', '攻击下限 DC', 'number'],
  ['dcMax', '攻击上限 DCMax', 'number'],
  ['mc', '魔法下限 MC', 'number'],
  ['mcMax', '魔法上限 MCMax', 'number'],
  ['sc', '道术下限 SC', 'number'],
  ['scMax', '道术上限 SCMax', 'number'],
  ['ac', '防御下限 AC', 'number'],
  ['acMax', '防御上限 ACMax', 'number'],
  ['mac', '魔御下限 MAC', 'number'],
  ['macMax', '魔御上限 MACMax', 'number'],
  ['hp', '附加 HP', 'number'],
  ['mp', '附加 MP', 'number'],
];

const EXTRA_FIELDS: ItemFieldSpec[] = [
  ['need', '穿戴条件 Need', 'number'],
  ['needLevel', '需求数值 NeedLevel', 'number'],
  ['overLap', '叠加数量 OverLap', 'number'],
  ['aniCount', '脚本触发 AniCount', 'number'],
  ['source', 'Source', 'number'],
  ['light', '发光 Light', 'number'],
];

const PAGE_SIZE = 30;

function stdModeLabel(m: number): { label: string; color: string } {
  if (m === 5 || m === 6) return { label: '武器', color: 'volcano' };
  if (m === 10 || m === 11) return { label: '衣服', color: 'blue' };
  if (m === 15) return { label: '头盔', color: 'geekblue' };
  if (m >= 19 && m <= 26) return { label: '首饰', color: 'gold' };
  if (m >= 0 && m <= 3) return { label: '药品/卷轴', color: 'green' };
  if (m === 4) return { label: '技能书', color: 'cyan' };
  return { label: `模式 ${m}`, color: 'default' };
}

function matchMode(m: number, filter: string): boolean {
  if (!filter) return true;
  if (filter === 'weapon') return m === 5 || m === 6;
  if (filter === 'armor') return m === 10 || m === 11;
  if (filter === 'helm') return m === 15;
  if (filter === 'acc') return m >= 19 && m <= 26;
  if (filter === 'drug') return m >= 0 && m <= 3;
  if (filter === 'book') return m === 4;
  return true;
}

export const ItemsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [version, setVersion] = useState('');
  const [items, setItems] = useState<ItemDef[]>([]);
  const [selectedIdx, setSelectedIdx] = useState<number>(-1);
  const [search, setSearch] = useState('');
  const [modeFilter, setModeFilter] = useState('');
  const [page, setPage] = useState(1);
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getItems();
      setVersion(data.version || '');
      const list = data.items || [];
      setItems(list);
      setSelectedIdx(list.length ? 0 : -1);
      setDirty(false);
    } catch (err) {
      message.error(`加载物品表失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const filteredIndices = useMemo(() => {
    const q = search.trim().toLowerCase();
    const out: number[] = [];
    items.forEach((it, i) => {
      if (!matchMode(it.stdMode, modeFilter)) return;
      if (q && !(it.name || '').toLowerCase().includes(q) && !String(it.idx).includes(q)) return;
      out.push(i);
    });
    return out;
  }, [items, search, modeFilter]);

  const maxPage = Math.max(1, Math.ceil(filteredIndices.length / PAGE_SIZE));
  const safePage = Math.min(page, maxPage);
  const pageSlice = filteredIndices.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE);
  const current = selectedIdx >= 0 && selectedIdx < items.length ? items[selectedIdx] : null;

  const nextIdx = () => items.reduce((m, it) => Math.max(m, it.idx || 0), 0) + 1;

  const updateCurrent = (patch: Partial<ItemDef>) => {
    if (selectedIdx < 0) return;
    setItems((prev) => {
      const next = [...prev];
      next[selectedIdx] = { ...next[selectedIdx], ...patch };
      return next;
    });
    setDirty(true);
  };

  const handleSave = useCallback(async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveItems({ version, items });
      setVersion(res.data.version);
      setItems(res.data.items || items);
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(message, res.data, '物品表已保存并热生效！', '物品表已保存（待开服读取）。');
    } catch (err) {
      handleSaveError(err, message, modal, 'std_items.jsonc', loadAll);
    } finally {
      setBusy(false);
    }
  }, [version, items, message, modal, loadAll]);

  useUnsavedGuard(dirty, () => void handleSave());

  const renderFields = (fields: ItemFieldSpec[]) =>
    current && (
      <Row gutter={[12, 12]}>
        {fields.map(([key, label, type]) => (
          <Col xs={12} sm={8} md={6} key={key}>
            <span className="field-label">{label}</span>
            {type === 'text' ? (
              <Input
                value={String(current[key] ?? '')}
                onChange={(e) => updateCurrent({ [key]: e.target.value } as Partial<ItemDef>)}
              />
            ) : (
              <InputNumber
                className="tabular-nums"
                style={{ width: '100%' }}
                value={Number(current[key] ?? 0)}
                onChange={(v) => updateCurrent({ [key]: v ?? 0 } as Partial<ItemDef>)}
              />
            )}
          </Col>
        ))}
      </Row>
    );

  return (
    <div>
      <PageHeader
        title="物品与装备配置"
        description={`管理物品与装备基础属性（std_items.jsonc），共 ${items.length} 件物品。`}
        dirty={dirty}
        applied={applied}
        extra={
          <>
            <Button
              icon={<ReloadOutlined />}
              disabled={busy}
              onClick={() => {
                if (!dirty) return void loadAll();
                modal.confirm({
                  title: '丢弃未保存修改并重新加载？',
                  okText: '确认重载',
                  okButtonProps: { danger: true },
                  onOk: () => loadAll(),
                });
              }}
            >
              重新加载
            </Button>
            <Button
              type="primary"
              icon={<SaveOutlined />}
              loading={busy}
              disabled={!dirty}
              onClick={() => void handleSave()}
            >
              保存全部修改并热重载
            </Button>
          </>
        }
      />

      <div className="split-editor-grid">
        <Card
          size="small"
          className="gm-card"
          title={`物品列表 (${filteredIndices.length})`}
          extra={
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                const newItem: ItemDef = {
                  idx: nextIdx(),
                  name: '自定义神兵',
                  stdMode: 5,
                  shape: 1,
                  weight: 20,
                  looks: 1,
                  duraMax: 30000,
                  ac: 0,
                  acMax: 0,
                  mac: 0,
                  macMax: 0,
                  dc: 10,
                  dcMax: 35,
                  mc: 0,
                  mcMax: 0,
                  sc: 0,
                  scMax: 0,
                  need: 0,
                  needLevel: 35,
                  price: 50000,
                  source: 0,
                  aniCount: 0,
                  reserved: 0,
                  overLap: 0,
                  hp: 0,
                  mp: 0,
                  light: 0,
                };
                setItems((prev) => [newItem, ...prev]);
                setSelectedIdx(0);
                setModeFilter('');
                setSearch('');
                setDirty(true);
                setPage(1);
              }}
            >
              新增
            </Button>
          }
        >
          <Space direction="vertical" size={8} style={{ width: '100%', marginBottom: 10 }}>
            <Input.Search
              allowClear
              placeholder="搜索物品名 / 编号"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(1);
              }}
            />
            <Select
              style={{ width: '100%' }}
              value={modeFilter}
              onChange={(v) => {
                setModeFilter(v);
                setPage(1);
              }}
              options={[
                { value: '', label: '全部分类' },
                { value: 'weapon', label: '武器 (StdMode 5 / 6)' },
                { value: 'armor', label: '衣服 (StdMode 10 / 11)' },
                { value: 'helm', label: '头盔 (StdMode 15)' },
                { value: 'acc', label: '首饰 (StdMode 19–26)' },
                { value: 'drug', label: '药品 / 卷轴 (StdMode 0–3)' },
                { value: 'book', label: '技能书 (StdMode 4)' },
              ]}
            />
          </Space>
          <div className="editor-list-scroll" style={{ maxHeight: '52vh' }}>
            {pageSlice.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无匹配物品" style={{ padding: '24px 0' }} />
            ) : (
              pageSlice.map((idx) => {
                const it = items[idx];
                const badge = stdModeLabel(it.stdMode);
                return (
                  <button
                    key={`${it.idx}-${idx}`}
                    type="button"
                    className={`editor-list-item${idx === selectedIdx ? ' active' : ''}`}
                    onClick={() => setSelectedIdx(idx)}
                  >
                    <span className="editor-list-item-title">{it.name || '(未命名)'}</span>
                    <Space size={4} style={{ flexShrink: 0 }}>
                      <Tag color={badge.color} style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}>
                        {badge.label}
                      </Tag>
                      <Typography.Text type="secondary" className="tabular-nums" style={{ fontSize: 11.5 }}>
                        #{it.idx}
                      </Typography.Text>
                    </Space>
                  </button>
                );
              })
            )}
          </div>
          {filteredIndices.length > PAGE_SIZE && (
            <div style={{ marginTop: 10, textAlign: 'center' }}>
              <Pagination
                size="small"
                current={safePage}
                pageSize={PAGE_SIZE}
                total={filteredIndices.length}
                showSizeChanger={false}
                onChange={setPage}
              />
            </div>
          )}
        </Card>

        {!current ? (
          <Card size="small" className="gm-card">
            <Empty description="请在左侧选择物品" style={{ padding: '48px 0' }} />
          </Card>
        ) : (
          <Space direction="vertical" size={14} style={{ width: '100%' }}>
            <Card
              size="small"
              className="gm-card"
              title={
                <Space size={8}>
                  <span>基础信息与外观 · {current.name}</span>
                  <Tag color={stdModeLabel(current.stdMode).color} style={{ margin: 0 }}>
                    {stdModeLabel(current.stdMode).label} (#{current.idx})
                  </Tag>
                </Space>
              }
              extra={
                <Space>
                  <Button
                    size="small"
                    icon={<CopyOutlined />}
                    onClick={() => {
                      const copy: ItemDef = { ...current, idx: nextIdx(), name: `${current.name}(副本)` };
                      setItems((prev) => {
                        const next = [...prev];
                        next.splice(selectedIdx + 1, 0, copy);
                        return next;
                      });
                      setSelectedIdx(selectedIdx + 1);
                      setDirty(true);
                    }}
                  >
                    复制新增
                  </Button>
                  <Popconfirm
                    title={`确定删除「${current.name}」吗？`}
                    onConfirm={() => {
                      const nextLen = items.length - 1;
                      setItems((prev) => prev.filter((_, i) => i !== selectedIdx));
                      setSelectedIdx(nextLen === 0 ? -1 : Math.min(selectedIdx, nextLen - 1));
                      setDirty(true);
                    }}
                  >
                    <Button size="small" danger icon={<DeleteOutlined />}>
                      删除
                    </Button>
                  </Popconfirm>
                </Space>
              }
            >
              {renderFields(BASIC_FIELDS)}
            </Card>

            <Card size="small" className="gm-card" title="战斗攻防属性">
              {renderFields(COMBAT_FIELDS)}
            </Card>

            <Card size="small" className="gm-card" title="穿戴需求与扩展属性">
              {renderFields(EXTRA_FIELDS)}
            </Card>
          </Space>
        )}
      </div>
    </div>
  );
};
