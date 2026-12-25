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
  const [page, setPage] = useState(1);
  const [dirty, setDirty] = useState(false);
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
      const hay = `${m.name} ${m.ai || ''} ${m.script || ''}`.toLowerCase();
      if (!q || hay.includes(q)) out.push(i);
    });
    return out;
  }, [monsters, search]);

  const pageSlice = filteredIndices.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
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

  const handleSave = async () => {
    setBusy(true);
    try {
      const res = await gmApi.saveMonsters({ version, monsters });
      setVersion(res.data.version);
      setDirty(false);
      if (res.data.reloadError) {
        message.warning(`已保存，但热重载失败：${res.data.reloadError}`);
      } else {
        message.success(
          res.data.applied
            ? '怪物表已保存并热生效（新刷出怪物立即应用）！'
            : '怪物表已保存（待开服读取）。',
        );
      }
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
            怪物属性配置
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            编辑怪物基础数值、AI 行为覆盖、Lua 脚本绑定与刷新/击杀全服公告（monster_db.jsonc）。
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
            保存并热重载
          </Button>
        </Space>
      </div>

      <div className="split-editor-grid">
        <Card
          size="small"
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
                setPage(1);
                setDirty(true);
              }}
            >
              新建
            </Button>
          }
        >
          <Input.Search
            allowClear
            placeholder="搜索怪物名 / AI / 脚本"
            style={{ marginBottom: 8 }}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
          />
          <div className="editor-list-scroll" style={{ maxHeight: '54vh' }}>
            {pageSlice.map((idx) => {
              const m = monsters[idx];
              return (
                <button
                  key={`${m.name}-${idx}`}
                  type="button"
                  className={`editor-list-item${idx === selectedIdx ? ' active' : ''}`}
                  onClick={() => setSelectedIdx(idx)}
                >
                  <span>{m.name || '(未命名)'}</span>
                  <Space size={4}>
                    {m.ai && <Tag color="blue" style={{ margin: 0 }}>{m.ai}</Tag>}
                    {m.script && <Tag color="purple" style={{ margin: 0 }}>Lua</Tag>}
                    <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                      Lv{m.lvl} · {m.hp}
                    </Typography.Text>
                  </Space>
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

        {!current ? (
          <Card size="small">
            <Empty description="请在左侧选择怪物进行编辑" />
          </Card>
        ) : (
          <Space direction="vertical" size={14} style={{ width: '100%' }}>
            <Card
              size="small"
              title={`编辑怪物：${current.name}${dirty ? ' *' : ''}`}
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
                      setMonsters((prev) => prev.filter((_, i) => i !== selectedIdx));
                      setSelectedIdx((prev) => Math.max(0, prev - 1));
                      setDirty(true);
                    }}
                  >
                    <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
                  </Popconfirm>
                </Space>
              }
            >
              <Row gutter={[12, 12]}>
                {COMBAT_FIELDS.map(([key, label, type]) => (
                  <Col xs={12} sm={8} md={6} key={key}>
                    <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                      {label}
                    </Typography.Text>
                    {type === 'text' ? (
                      <Input
                        value={String(current[key] ?? '')}
                        onChange={(e) => updateCurrent({ [key]: e.target.value } as Partial<MonsterDef>)}
                      />
                    ) : (
                      <InputNumber
                        min={key === 'hp' ? 1 : 0}
                        style={{ width: '100%' }}
                        value={Number(current[key] ?? 0)}
                        onChange={(v) => updateCurrent({ [key]: v ?? 0 } as Partial<MonsterDef>)}
                      />
                    )}
                  </Col>
                ))}
              </Row>
            </Card>

            <Card size="small" title="Boss 扩展配置（免改代码）">
              <Row gutter={[12, 12]}>
                <Col xs={24} sm={12}>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    AI 行为覆盖 (ai)
                  </Typography.Text>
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
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    专属 Lua AI 函数 (script)
                  </Typography.Text>
                  <Input
                    placeholder="例如 boss_flame_ai"
                    value={current.script || ''}
                    onChange={(e) => updateCurrent({ script: e.target.value })}
                  />
                </Col>
                <Col xs={24} sm={8}>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    单怪独立爆率倍率
                  </Typography.Text>
                  <InputNumber
                    min={0}
                    style={{ width: '100%' }}
                    placeholder="0 或 1 = 不翻倍"
                    value={current.dropMultiplier ?? 0}
                    onChange={(v) => updateCurrent({ dropMultiplier: v ?? 0 })}
                  />
                </Col>
                <Col xs={24} sm={8}>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    刷新全服公告 (announceSpawn)
                  </Typography.Text>
                  <Input
                    placeholder="true 或 {name}/{map}/{x}/{y}"
                    value={current.announceSpawn || ''}
                    onChange={(e) => updateCurrent({ announceSpawn: e.target.value })}
                  />
                </Col>
                <Col xs={24} sm={8}>
                  <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                    击杀全服公告 (announceKill)
                  </Typography.Text>
                  <Input
                    placeholder="true 或 {killer}/{name}/{map}"
                    value={current.announceKill || ''}
                    onChange={(e) => updateCurrent({ announceKill: e.target.value })}
                  />
                </Col>
              </Row>
            </Card>

            <Card size="small" title="外观、速度与召唤参数">
              <Row gutter={[12, 12]}>
                {EXTRA_FIELDS.map(([key, label, type]) => (
                  <Col xs={12} sm={8} md={6} key={key}>
                    <Typography.Text type="secondary" style={{ fontSize: 12, display: 'block', marginBottom: 4 }}>
                      {label}
                    </Typography.Text>
                    {type === 'text' ? (
                      <Input
                        value={String(current[key] ?? '')}
                        onChange={(e) => updateCurrent({ [key]: e.target.value } as Partial<MonsterDef>)}
                      />
                    ) : (
                      <InputNumber
                        min={0}
                        max={key === 'undead' ? 1 : undefined}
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
