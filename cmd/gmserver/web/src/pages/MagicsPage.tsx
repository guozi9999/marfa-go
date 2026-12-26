import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { App, Button, Card, Input, InputNumber, Popconfirm, Select, Space, Table } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { MagicDef } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { handleSaveError, notifySaveResult } from '../utils/saveFeedback';

interface IndexedMagic extends MagicDef {
  _idx: number;
}

export const MagicsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [version, setVersion] = useState('');
  const [magics, setMagics] = useState<MagicDef[]>([]);
  const [jobFilter, setJobFilter] = useState<string>('');
  const [search, setSearch] = useState('');
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getMagics();
      setVersion(data.version || '');
      setMagics(data.magic || []);
      setDirty(false);
    } catch (err) {
      message.error(`加载技能表失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [message]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const rows: IndexedMagic[] = useMemo(() => {
    const q = search.trim().toLowerCase();
    return magics
      .map((m, _idx) => ({ ...m, _idx }))
      .filter((m) => {
        if (jobFilter !== '' && String(m.job) !== jobFilter) return false;
        if (q && !(m.magName || '').toLowerCase().includes(q) && !String(m.magId).includes(q)) return false;
        return true;
      });
  }, [magics, jobFilter, search]);

  const updateField = (idx: number, patch: Partial<MagicDef>) => {
    setMagics((prev) => {
      const next = [...prev];
      next[idx] = { ...next[idx], ...patch };
      return next;
    });
    setDirty(true);
  };

  const handleSave = useCallback(async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveMagics({ version, magic: magics });
      setVersion(res.data.version);
      setMagics(res.data.magic || magics);
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(message, res.data, '技能表已保存并热生效！', '技能表已保存（待开服读取）。');
    } catch (err) {
      handleSaveError(err, message, modal, 'magic_db.jsonc', loadAll);
    } finally {
      setBusy(false);
    }
  }, [version, magics, message, modal, loadAll]);

  useUnsavedGuard(dirty, () => void handleSave());

  const numCol = (title: string, key: keyof MagicDef, min = 0, width = 80) => ({
    title,
    width,
    render: (_: unknown, r: IndexedMagic) => (
      <InputNumber
        size="small"
        min={min}
        className="tabular-nums"
        style={{ width: width - 16 }}
        value={Number(r[key] ?? 0)}
        onChange={(v) => updateField(r._idx, { [key]: v ?? 0 } as Partial<MagicDef>)}
      />
    ),
  });

  const columns: ColumnsType<IndexedMagic> = [
    numCol('编号', 'magId', 1, 68),
    {
      title: '技能名称',
      width: 136,
      render: (_, r) => (
        <Input
          size="small"
          value={r.magName}
          onChange={(e) => updateField(r._idx, { magName: e.target.value })}
        />
      ),
    },
    {
      title: '职业',
      width: 86,
      render: (_, r) => (
        <Select
          size="small"
          style={{ width: 72 }}
          value={r.job}
          options={[
            { value: 0, label: '战士' },
            { value: 1, label: '法师' },
            { value: 2, label: '道士' },
            { value: 3, label: '通用' },
          ]}
          onChange={(v) => updateField(r._idx, { job: v })}
        />
      ),
    },
    numCol('学习等级', 'needL1', 0, 80),
    numCol('威力', 'power', 0, 74),
    numCol('最大威力', 'maxPower', 0, 80),
    numCol('基础威力', 'defPower', 0, 80),
    numCol('基础最大', 'defMaxPower', 0, 80),
    numCol('蓝耗', 'spell', 0, 72),
    numCol('基础蓝耗', 'defSpell', 0, 80),
    numCol('冷却(ms)', 'delay', 0, 88),
    numCol('最高等级', 'maxTrainLv', 0, 80),
    {
      title: '操作',
      width: 56,
      align: 'center',
      fixed: 'right',
      render: (_, r) => (
        <Popconfirm
          title={`确定删除技能「${r.magName}」吗？`}
          onConfirm={() => {
            setMagics((prev) => prev.filter((_, i) => i !== r._idx));
            setDirty(true);
          }}
        >
          <Button size="small" type="text" danger icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title="技能数值配置"
        description={`调整各职业技能的威力、蓝耗、冷却与学习等级（magic_db.jsonc），共 ${magics.length} 个技能。`}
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
              保存修改并热重载
            </Button>
          </>
        }
      />

      <Card size="small" className="gm-card">
        <div className="toolbar-row">
          <Space wrap size={10}>
            <Select
              style={{ width: 140 }}
              value={jobFilter}
              onChange={setJobFilter}
              options={[
                { value: '', label: '全部职业' },
                { value: '0', label: '战士 (0)' },
                { value: '1', label: '法师 (1)' },
                { value: '2', label: '道士 (2)' },
                { value: '3', label: '通用 (3)' },
              ]}
            />
            <Input.Search
              allowClear
              placeholder="搜索技能名或编号"
              style={{ width: 220 }}
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </Space>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => {
              const nextId = magics.reduce((a, m) => Math.max(a, m.magId || 0), 0) + 1;
              setMagics((prev) => [
                {
                  magId: nextId,
                  magName: '新技能',
                  effectType: 0,
                  effect: 0,
                  job: 0,
                  needL1: 7,
                  power: 10,
                  maxPower: 20,
                  defPower: 5,
                  defMaxPower: 10,
                  spell: 10,
                  defSpell: 5,
                  delay: 1000,
                  maxTrainLv: 3,
                },
                ...prev,
              ]);
              setDirty(true);
            }}
          >
            新增技能
          </Button>
        </div>

        <Table<IndexedMagic>
          rowKey="_idx"
          size="small"
          className="compact-table"
          loading={busy}
          columns={columns}
          dataSource={rows}
          scroll={{ x: 1080 }}
          pagination={{ pageSize: 25, showSizeChanger: true, showTotal: (t) => `共 ${t} 个技能` }}
        />
      </Card>
    </div>
  );
};
