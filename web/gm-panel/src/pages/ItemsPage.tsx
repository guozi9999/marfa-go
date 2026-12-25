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
  Typography,
} from 'antd';
import { CopyOutlined, DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { ItemDef } from '../api/types';

const ITEM_FIELDS: Array<[keyof ItemDef, string, 'number' | 'text']> = [
  ['idx', '编号 Idx', 'number'],
  ['name', '名称 Name', 'text'],
  ['stdMode', '分类 StdMode', 'number'],
  ['shape', '外观形态 Shape', 'number'],
  ['looks', '图标 Looks', 'number'],
  ['weight', '重量 Weight', 'number'],
  ['duraMax', '最大持久 DuraMax', 'number'],
  ['price', '基础价格 Price', 'number'],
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
  ['need', '穿戴条件 Need', 'number'],
  ['needLevel', '需求数值 NeedLevel', 'number'],
  ['hp', '附加 HP', 'number'],
  ['mp', '附加 MP', 'number'],
  ['overLap', '叠加数量 OverLap', 'number'],
  ['aniCount', '脚本触发 AniCount', 'number'],
  ['source', 'Source', 'number'],
  ['light', '发光 Light', 'number'],
];

const PAGE_SIZE = 30;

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

  const pageSlice = filteredIndices.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  const current = selectedIdx >= 0 && selectedIdx < items.length ? items[selectedIdx] : null;

  const nextIdx = () => items.reduce((m, it) => Math.max(m, it.idx || 0), 0) + 1;

  const handleSave = async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveItems({ version, items });
      setVersion(res.data.version);
      setItems(res.data.items || items);
      setDirty(false);
      message.success(res.data.applied ? '物品表已保存并热生效！' : '物品表已保存（待开服读取）。');
    } catch (err) {
      message.error(`保存失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            物品与装备配置
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            管理物品与装备基础属性（std_items.jsonc），共 {items.length} 件物品。
          </Typography.Paragraph>
        </div>
        <Space>
          <Button
            icon={<ReloadOutlined />}
            disabled={busy}
            onClick={() => {
              if (!dirty) return void loadAll();
              modal.confirm({ title: '丢弃未保存修改并重新加载？', onOk: () => loadAll() });
            }}
          >
            重新加载
          </Button>
          <Button type="primary" icon={<SaveOutlined />} loading={busy} disabled={!dirty} onClick={() => void handleSave()}>
            保存全部修改并热重载
          </Button>
        </Space>
      </div>

      <div className="split-editor-grid">
        <Card
          size="small"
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
                setDirty(true);
                setPage(1);
              }}
            >
              新增
            </Button>
          }
        >
          <Space direction="vertical" size={8} style={{ width: '100%', marginBottom: 8 }}>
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
                { value: 'weapon', label: '武器 (5/6)' },
                { value: 'armor', label: '衣服 (10/11)' },
                { value: 'helm', label: '头盔 (15)' },
                { value: 'acc', label: '首饰 (19–26)' },
                { value: 'drug', label: '药品/卷轴 (0–3)' },
                { value: 'book', label: '技能书 (4)' },
              ]}
            />
          </Space>
          <div className="editor-list-scroll" style={{ maxHeight: '52vh' }}>
            {pageSlice.map((idx) => {
              const it = items[idx];
              return (
                <button
                  key={`${it.idx}-${idx}`}
                  type="button"
                  className={`editor-list-item${idx === selectedIdx ? ' active' : ''}`}
                  onClick={() => setSelectedIdx(idx)}
                >
                  <span>{it.name || '(未命名)'}</span>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    #{it.idx} · 模式{it.stdMode}
                  </Typography.Text>
                </button>
              );
            })}
          </div>
          <div style={{ marginTop: 10, textAlign: 'center' }}>
            <Pagination
              size="small"
              current={page}
              pageSize={PAGE_SIZE}
              total={filteredIndices.length}
              showSizeChanger={false}
              onChange={setPage}
            />
          </div>
        </Card>

        <Card
          size="small"
          title={current ? `编辑物品：${current.name} (#${current.idx})${dirty ? ' *' : ''}` : '物品属性'}
          extra={
            current && (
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
                    setItems((prev) => prev.filter((_, i) => i !== selectedIdx));
                    setSelectedIdx((prev) => Math.max(0, prev - 1));
                    setDirty(true);
                  }}
                >
                  <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
                </Popconfirm>
              </Space>
            )
          }
        >
          {!current ? (
            <Empty description="请在左侧选择物品" />
          ) : (
            <Row gutter={[12, 12]}>
              {ITEM_FIELDS.map(([key, label, type]) => (
                <Col xs={12} sm={8} md={6} key={key}>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    {label}
                  </Typography.Text>
                  {type === 'text' ? (
                    <Input
                      value={String(current[key] ?? '')}
                      onChange={(e) => {
                        setItems((prev) => {
                          const next = [...prev];
                          next[selectedIdx] = { ...next[selectedIdx], [key]: e.target.value };
                          return next;
                        });
                        setDirty(true);
                      }}
                    />
                  ) : (
                    <InputNumber
                      style={{ width: '100%' }}
                      value={Number(current[key] ?? 0)}
                      onChange={(v) => {
                        setItems((prev) => {
                          const next = [...prev];
                          next[selectedIdx] = { ...next[selectedIdx], [key]: v ?? 0 };
                          return next;
                        });
                        setDirty(true);
                      }}
                    />
                  )}
                </Col>
              ))}
            </Row>
          )}
        </Card>
      </div>
    </div>
  );
};
