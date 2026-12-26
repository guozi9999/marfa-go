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
import type { AIOption, MonsterDef } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { handleSaveError, notifySaveResult } from '../utils/saveFeedback';

const PAGE_SIZE = 30;

const COMBAT_FIELDS: Array<[keyof MonsterDef, string, 'number' | 'text']> = [
  ['name', '怪物名称', 'text'],
  ['lvl', '等级 (lvl)', 'number'],
  ['hp', '生命值 (hp)', 'number'],
  ['exp', '经验值 (exp)', 'number'],
  ['ac', '防御 (ac)', 'number'],
  ['mac', '魔御 (mac)', 'number'],
  ['dc', '攻击下限 (dc)', 'number'],
  ['dcMax', '攻击上限 (dcMax)', 'number'],
  ['mc', '魔法 (mc)', 'number'],
  ['sc', '道术 (sc)', 'number'],
  ['speed', '敏捷 (speed)', 'number'],
  ['hit', '准确 (hit)', 'number'],
];

const EXTRA_FIELDS: Array<[keyof MonsterDef, string, 'number' | 'text']> = [
  ['race', 'Race', 'number'],
  ['raceImg', 'RaceImg', 'number'],
  ['appr', '外观编号 (appr)', 'number'],
  ['undead', '不死属性 (0/1)', 'number'],
  ['viewRange', '视野 (viewRange)', 'number'],
  ['coolEye', '反隐 (coolEye)', 'number'],
  ['walkSpeed', '移动间隔 ms', 'number'],
  ['attackSpd', '攻击间隔 ms', 'number'],
  ['walkStep', '步长 (walkStep)', 'number'],
  ['walkWait', '步停 ms', 'number'],
  ['slave', '召唤物名 (slave)', 'text'],
  ['magId', '技能编号 (magId)', 'number'],
];

export const MonstersPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [version, setVersion] = useState('');
  const [monsters, setMonsters] = useState<MonsterDef[]>([]);
  const [aiOptions, setAIOptions] = useState<AIOption[]>([]);
  const [selectedIdx, setSelectedIdx] = useState<number>(-1);
  const [search, setSearch] = useState('');
  const [tagFilter, setTagFilter] = useState<'all' | 'boss' | 'ai' | 'lua'>('all');
  const [page, setPage] = useState(1);
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    setBusy(true);
    try {
      const data = await gmApi.getMonsters();
      setVersion(data.version || '');
      const list = data.monsters || [];
      setMonsters(list);
      setAIOptions(data.aiOptions || []);
      setSelectedIdx(list.length ? 0 : -1);
      setDirty(false);
    } catch (err) {
      message.error(`加载怪物配置失败：${(err as Error).message}`);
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
    monsters.forEach((m, i) => {
      if (tagFilter === 'ai' && !m.ai) return;
      if (tagFilter === 'lua' && !m.script) return;
      if (tagFilter === 'boss' && !(m.announceSpawn || m.announceKill || (m.dropMultiplier ?? 0) > 1 || m.hp >= 2000)) {
        return;
      }
      const hay = `${m.name} ${m.ai || ''} ${m.script || ''}`.toLowerCase();
      if (!q || hay.includes(q)) out.push(i);
    });
    return out;
  }, [monsters, search, tagFilter]);

  const maxPage = Math.max(1, Math.ceil(filteredIndices.length / PAGE_SIZE));
  const safePage = Math.min(page, maxPage);
  const pageSlice = filteredIndices.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE);
  const current = selectedIdx >= 0 && selectedIdx < monsters.length ? monsters[selectedIdx] : null;

  const updateCurrent = (patch: Partial<MonsterDef>) => {
    if (selectedIdx < 0) return;
    setMonsters((prev) => {
      const next = [...prev];
      next[selectedIdx] = { ...next[selectedIdx], ...patch };
      return next;
    });
    setDirty(true);
  };

  const handleSave = useCallback(async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveMonsters({ version, monsters });
      setVersion(res.data.version);
      setDirty(false);
      setApplied(res.data.applied);
      notifySaveResult(
        message,
        res.data,
        '怪物表已保存并热生效（新刷出怪物立即应用）！',
        '怪物表已保存（待开服读取）。',
      );
    } catch (err) {
      handleSaveError(err, message, modal, 'monster_db.jsonc', loadAll);
    } finally {
      setBusy(false);
    }
  }, [version, monsters, message, modal, loadAll]);

  useUnsavedGuard(dirty, () => void handleSave());

  return (
    <div>
      <PageHeader
        title="怪物属性配置"
        description={`编辑怪物基础数值、AI 行为覆盖、Lua 脚本绑定与刷新/击杀全服公告（monster_db.jsonc），共 ${monsters.length} 种怪物。`}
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
              保存并热重载
            </Button>
          </>
        }
      />

      <div className="split-editor-grid">
        <Card
          size="small"
          className="gm-card"
          title={`怪物列表 (${filteredIndices.length})`}
          extra={
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                const m: MonsterDef = {
                  name: `新怪物_${monsters.length + 1}`,
                  race: 81,
                  raceImg: 50,
                  appr: 190,
                  lvl: 30,
                  undead: 0,
                  hp: 1000,
                  exp: 500,
                  ac: 0,
                  mac: 0,
                  dc: 20,
                  dcMax: 35,
                  mc: 0,
                  sc: 0,
                  speed: 12,
                  hit: 10,
                  viewRange: 8,
                  coolEye: 0,
                  walkSpeed: 1000,
                  attackSpd: 1500,
                  walkStep: 3,
                  walkWait: 1000,
                  slave: '',
                  magId: 0,
                };
                setMonsters((prev) => [m, ...prev]);
                setSelectedIdx(0);
                setTagFilter('all');
                setSearch('');
                setPage(1);
                setDirty(true);
              }}
            >
              新建
            </Button>
          }
        >
          <Space direction="vertical" size={8} style={{ width: '100%', marginBottom: 10 }}>
            <Input.Search
              allowClear
              placeholder="搜索怪物名 / AI / 脚本"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(1);
              }}
            />
            <Select
              style={{ width: '100%' }}
              value={tagFilter}
              onChange={(v) => {
                setTagFilter(v);
                setPage(1);
              }}
              options={[
                { value: 'all', label: '全部怪物' },
                { value: 'boss', label: 'BOSS / 高血量 / 公告怪' },
                { value: 'ai', label: '已覆盖自定义 AI' },
                { value: 'lua', label: '已绑定 Lua 脚本' },
              ]}
            />
          </Space>
          <div className="editor-list-scroll" style={{ maxHeight: '52vh' }}>
            {pageSlice.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无匹配怪物" style={{ padding: '24px 0' }} />
            ) : (
              pageSlice.map((idx) => {
                const m = monsters[idx];
                return (
                  <button
                    key={`${m.name}-${idx}`}
                    type="button"
                    className={`editor-list-item${idx === selectedIdx ? ' active' : ''}`}
                    onClick={() => setSelectedIdx(idx)}
                  >
                    <span className="editor-list-item-title">{m.name || '(未命名)'}</span>
                    <Space size={4} style={{ flexShrink: 0 }}>
                      {m.ai && (
                        <Tag color="blue" style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}>
                          {m.ai}
                        </Tag>
                      )}
                      {m.script && (
                        <Tag color="geekblue" style={{ margin: 0, fontSize: 11, lineHeight: '16px' }}>
                          Lua
                        </Tag>
                      )}
                      <Typography.Text type="secondary" className="tabular-nums" style={{ fontSize: 11.5 }}>
                        Lv{m.lvl} · {m.hp}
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
            <Empty description="请在左侧选择怪物进行编辑" style={{ padding: '48px 0' }} />
          </Card>
        ) : (
          <Space direction="vertical" size={14} style={{ width: '100%' }}>
            <Card
              size="small"
              className="gm-card"
              title={`基础战斗属性 · ${current.name}`}
              extra={
                <Space>
                  <Button
                    size="small"
                    icon={<CopyOutlined />}
                    onClick={() => {
                      const copy: MonsterDef = { ...current, name: `${current.name}_精英` };
                      setMonsters((prev) => {
                        const next = [...prev];
                        next.splice(selectedIdx + 1, 0, copy);
                        return next;
                      });
                      setSelectedIdx(selectedIdx + 1);
                      setDirty(true);
                      message.info(`已复制为「${copy.name}」`);
                    }}
                  >
                    复制为新怪
                  </Button>
                  <Popconfirm
                    title={`确定删除「${current.name}」吗？`}
                    onConfirm={() => {
                      const nextLen = monsters.length - 1;
                      setMonsters((prev) => prev.filter((_, i) => i !== selectedIdx));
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
              <Row gutter={[12, 12]}>
                {COMBAT_FIELDS.map(([key, label, type]) => (
                  <Col xs={12} sm={8} md={6} key={key}>
                    <span className="field-label">{label}</span>
                    {type === 'text' ? (
                      <Input
                        value={String(current[key] ?? '')}
                        onChange={(e) => updateCurrent({ [key]: e.target.value } as Partial<MonsterDef>)}
                      />
                    ) : (
                      <InputNumber
                        min={key === 'hp' ? 1 : 0}
                        className="tabular-nums"
                        style={{ width: '100%' }}
                        value={Number(current[key] ?? 0)}
                        onChange={(v) => updateCurrent({ [key]: v ?? 0 } as Partial<MonsterDef>)}
                      />
                    )}
                  </Col>
                ))}
              </Row>
            </Card>

            <Card size="small" className="gm-card" title="Boss 扩展配置（免改代码）">
              <Row gutter={[12, 12]}>
                <Col xs={24} sm={12}>
                  <span className="field-label">AI 行为覆盖 (ai)</span>
                  <Select
                    style={{ width: '100%' }}
                    showSearch
                    optionFilterProp="label"
                    value={current.ai ?? ''}
                    options={aiOptions}
                    onChange={(v) => updateCurrent({ ai: v })}
                  />
                </Col>
                <Col xs={24} sm={12}>
                  <span className="field-label">专属 Lua AI 函数 (script)</span>
                  <Input
                    placeholder="例如 boss_flame_ai"
                    value={current.script || ''}
                    onChange={(e) => updateCurrent({ script: e.target.value })}
                  />
                </Col>
                <Col xs={24} sm={8}>
                  <span className="field-label">单怪独立爆率倍率</span>
                  <InputNumber
                    min={0}
                    className="tabular-nums"
                    style={{ width: '100%' }}
                    placeholder="0 或 1 = 不翻倍"
                    value={current.dropMultiplier ?? 0}
                    onChange={(v) => updateCurrent({ dropMultiplier: v ?? 0 })}
                  />
                </Col>
                <Col xs={24} sm={8}>
                  <span className="field-label">刷新全服公告 (announceSpawn)</span>
                  <Input
                    placeholder="true 或 {name}/{map}/{x}/{y}"
                    value={current.announceSpawn || ''}
                    onChange={(e) => updateCurrent({ announceSpawn: e.target.value })}
                  />
                </Col>
                <Col xs={24} sm={8}>
                  <span className="field-label">击杀全服公告 (announceKill)</span>
                  <Input
                    placeholder="true 或 {killer}/{name}/{map}"
                    value={current.announceKill || ''}
                    onChange={(e) => updateCurrent({ announceKill: e.target.value })}
                  />
                </Col>
              </Row>
            </Card>

            <Card size="small" className="gm-card" title="外观、速度与召唤参数">
              <Row gutter={[12, 12]}>
                {EXTRA_FIELDS.map(([key, label, type]) => (
                  <Col xs={12} sm={8} md={6} key={key}>
                    <span className="field-label">{label}</span>
                    {type === 'text' ? (
                      <Input
                        value={String(current[key] ?? '')}
                        onChange={(e) => updateCurrent({ [key]: e.target.value } as Partial<MonsterDef>)}
                      />
                    ) : (
                      <InputNumber
                        min={0}
                        max={key === 'undead' ? 1 : undefined}
                        className="tabular-nums"
                        style={{ width: '100%' }}
                        value={Number(current[key] ?? 0)}
                        onChange={(v) => updateCurrent({ [key]: v ?? 0 } as Partial<MonsterDef>)}
                      />
                    )}
                  </Col>
                ))}
              </Row>
            </Card>
          </Space>
        )}
      </div>
    </div>
  );
};
