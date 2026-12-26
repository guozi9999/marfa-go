import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  App,
  Button,
  Card,
  Col,
  Collapse,
  Empty,
  Input,
  Popconfirm,
  Row,
  Select,
  Space,
  Tag,
  Typography,
} from 'antd';
import { CodeOutlined, DeleteOutlined, PlusOutlined, ReloadOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { ScriptSummary } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { useUnsavedGuard } from '../hooks/useUnsavedGuard';
import { notifySaveResult } from '../utils/saveFeedback';

const TEMPLATES: Record<string, string> = {
  drop: `-- 爆率保底与权重掉落池示例
on("monster_drop", function(player, monster, ctx)
  if monster.name == "白野猪" then
    local n = world.inc_var("boar_pity", 1)
    if n >= 10 then
      world.set_var("boar_pity", 0)
      ctx:add_pool({
        { item = "裁决之杖", weight = 5, broadcast = true },
        { item = "井中月",   weight = 20, broadcast = true },
      }, 1)
    end
  end
end)
`,
  item: `-- 自定义道具/礼包使用钩子示例
on("use_item", function(player, item)
  if item.name == "新手大礼包" then
    player:add_gold(50000)
    player:give_item("祝福油", 2)
    player:green_msg("开启新手大礼包成功！")
    return true
  end
  return false
end)
`,
  boss: `-- Boss 专属 AI 示例（在怪物配置里将 script 设为 "boss_flame_ai"）
function boss_flame_ai(monster, target, dist, now)
  if monster.hp_percent <= 50 and monster:get_var("phase2") == nil then
    monster:set_var("phase2", "1")
    monster:set_speed(500, 600)
    monster:spawn_minion("黑野猪", 3)
    world.broadcast("【" .. monster.name .. "】进入狂暴状态，召唤了护卫！")
  end
  return false -- 继续执行内置 AI
end
`,
  kill: `-- 击杀经验与升级奖励示例
on("monster_kill", function(player, monster, exp)
  if player and player.level < 35 then
    return math.floor(exp * 1.5)
  end
  return exp
end)

on("player_levelup", function(player, old_lv, new_lv)
  if new_lv == 40 then
    player:add_gold(100000)
    world.broadcast("恭喜 " .. player.name .. " 达到 40 级！")
  end
end)
`,
};

export const ScriptsPage: React.FC = () => {
  const { message, modal } = App.useApp();
  const [scripts, setScripts] = useState<ScriptSummary[]>([]);
  const [search, setSearch] = useState('');
  const [currentName, setCurrentName] = useState('');
  const [content, setContent] = useState('');
  const [isNew, setIsNew] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [applied, setApplied] = useState<boolean | null>(null);
  const [loadingList, setLoadingList] = useState(false);
  const [busy, setBusy] = useState(false);

  const loadList = useCallback(async () => {
    setLoadingList(true);
    try {
      const data = await gmApi.listScripts();
      setScripts(data.scripts || []);
    } catch (err) {
      message.error(`加载脚本列表失败：${(err as Error).message}`);
    } finally {
      setLoadingList(false);
    }
  }, [message]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const openScriptRaw = async (name: string) => {
    try {
      const data = await gmApi.getScript(name);
      setCurrentName(data.name);
      setContent(data.content || '');
      setIsNew(false);
      setDirty(false);
    } catch (err) {
      message.error(`读取脚本失败：${(err as Error).message}`);
    }
  };

  const openScript = (name: string) => {
    if (!dirty) return void openScriptRaw(name);
    modal.confirm({
      title: '切换脚本文件？',
      content: '当前编辑器中有未保存代码，切换将丢弃更改。',
      okText: '放弃并切换',
      okButtonProps: { danger: true },
      onOk: () => openScriptRaw(name),
    });
  };

  const handleSave = useCallback(async () => {
    const name = currentName.trim();
    if (!name) {
      message.warning('请填写脚本文件名（例如 01_gameplay.lua）');
      return;
    }
    setBusy(true);
    try {
      const res = await gmApi.saveScript(name, content);
      setCurrentName(res.data.name);
      setIsNew(false);
      setDirty(false);
      setApplied(res.data.applied);
      await loadList();
      if (res.data.reloadError) {
        message.error(`脚本已写入磁盘，但热重载报错：${res.data.reloadError}`, 6);
      } else {
        notifySaveResult(message, res.data, '脚本已保存并热重载生效！', '脚本已保存（待开服加载）。');
      }
    } catch (err) {
      message.error(`保存脚本失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [currentName, content, loadList, message]);

  const active = isNew || currentName !== '';
  useUnsavedGuard(dirty, () => {
    if (active) void handleSave();
  });

  const handleDelete = async () => {
    if (!currentName || isNew) return;
    setBusy(true);
    try {
      const res = await gmApi.deleteScript(currentName);
      setCurrentName('');
      setContent('');
      setIsNew(false);
      setDirty(false);
      await loadList();
      message.success(res.applied ? '已删除脚本并热重载 Lua 引擎。' : '已删除脚本。');
    } catch (err) {
      message.error(`删除失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const filteredScripts = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return scripts;
    return scripts.filter((s) => s.name.toLowerCase().includes(q));
  }, [scripts, search]);

  const lineCount = useMemo(() => (content ? content.split('\n').length : 0), [content]);

  return (
    <div>
      <PageHeader
        title="Lua 后置脚本编辑器"
        description="在线编写、保存并原子热重载 serverconfig/scripts/*.lua；支持 Tab 缩进与 Ctrl+S 快捷保存。"
        dirty={dirty}
        applied={applied}
        extra={
          <Button icon={<ReloadOutlined />} loading={loadingList} onClick={() => void loadList()}>
            刷新脚本列表
          </Button>
        }
      />

      <div className="split-editor-grid">
        <Card
          size="small"
          className="gm-card"
          title={`脚本文件 (${filteredScripts.length})`}
          extra={
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                const startNew = () => {
                  setIsNew(true);
                  setCurrentName('01_gameplay.lua');
                  setContent(TEMPLATES.drop);
                  setDirty(true);
                };
                if (!dirty) return startNew();
                modal.confirm({
                  title: '新建脚本？',
                  content: '当前编辑器中有未保存代码，新建将丢弃更改。',
                  okText: '继续新建',
                  okButtonProps: { danger: true },
                  onOk: startNew,
                });
              }}
            >
              新建
            </Button>
          }
        >
          <Input.Search
            allowClear
            placeholder="搜索脚本文件名"
            style={{ marginBottom: 10 }}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <div className="editor-list-scroll">
            {filteredScripts.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无匹配 Lua 脚本" style={{ padding: '24px 0' }} />
            ) : (
              filteredScripts.map((s) => (
                <button
                  key={s.name}
                  type="button"
                  className={`editor-list-item${!isNew && currentName === s.name ? ' active' : ''}`}
                  onClick={() => openScript(s.name)}
                >
                  <Space size={6} style={{ minWidth: 0 }}>
                    <CodeOutlined style={{ color: '#64748b', flexShrink: 0 }} />
                    <span className="editor-list-item-title">{s.name}</span>
                  </Space>
                  <Typography.Text type="secondary" className="tabular-nums" style={{ fontSize: 12, flexShrink: 0 }}>
                    {s.size} B
                  </Typography.Text>
                </button>
              ))
            )}
          </div>
        </Card>

        <Card
          size="small"
          className="gm-card"
          title={
            <Space size={8}>
              <span>{active ? (isNew ? '新建脚本' : currentName) : '代码编辑器'}</span>
              {dirty && (
                <Tag color="processing" style={{ margin: 0 }}>
                  未保存
                </Tag>
              )}
            </Space>
          }
          extra={
            <Space>
              {!isNew && currentName && (
                <Popconfirm title={`确定删除脚本 ${currentName} 吗？`} onConfirm={handleDelete}>
                  <Button size="small" danger icon={<DeleteOutlined />} disabled={busy}>
                    删除
                  </Button>
                </Popconfirm>
              )}
              <Button
                size="small"
                type="primary"
                icon={<SaveOutlined />}
                loading={busy}
                disabled={!active}
                onClick={() => void handleSave()}
              >
                保存并热重载 (Ctrl+S)
              </Button>
            </Space>
          }
        >
          {!active ? (
            <Empty description="请在左侧选择脚本，或点击「新建」创建" style={{ padding: '64px 0' }} />
          ) : (
            <Space direction="vertical" size={12} style={{ width: '100%' }}>
              <div className="toolbar-row" style={{ marginBottom: 0 }}>
                <Space wrap size={8}>
                  <Input
                    size="small"
                    style={{ width: 220 }}
                    placeholder="脚本文件名，如 01_drops.lua"
                    readOnly={!isNew}
                    value={currentName}
                    onChange={(e) => {
                      setCurrentName(e.target.value);
                      setDirty(true);
                    }}
                  />
                  <Select
                    size="small"
                    placeholder="插入常用模板…"
                    style={{ width: 200 }}
                    value={null}
                    options={[
                      { value: 'drop', label: '爆率保底 + 权重池模板' },
                      { value: 'item', label: '自定义礼包 / 卷轴模板' },
                      { value: 'boss', label: 'Boss 半血狂暴 + 召唤模板' },
                      { value: 'kill', label: '击杀经验加成 + 升级送礼' },
                    ]}
                    onChange={(k: string | null) => {
                      if (!k) return;
                      const tpl = TEMPLATES[k];
                      if (tpl) {
                        setContent((prev) => (prev ? `${prev}\n${tpl}` : tpl));
                        setDirty(true);
                      }
                    }}
                  />
                </Space>
                <Typography.Text type="secondary" className="tabular-nums" style={{ fontSize: 12 }}>
                  {lineCount} 行 · {content.length} 字符 · Tab 缩进 2 空格
                </Typography.Text>
              </div>

              <Input.TextArea
                className="code-textarea"
                rows={20}
                spellCheck={false}
                value={content}
                onChange={(e) => {
                  setContent(e.target.value);
                  setDirty(true);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Tab') {
                    e.preventDefault();
                    const target = e.currentTarget;
                    const start = target.selectionStart;
                    const end = target.selectionEnd;
                    const next = `${content.slice(0, start)}  ${content.slice(end)}`;
                    setContent(next);
                    setDirty(true);
                    requestAnimationFrame(() => {
                      target.selectionStart = target.selectionEnd = start + 2;
                    });
                  } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                    e.preventDefault();
                    void handleSave();
                  }
                }}
              />
            </Space>
          )}
        </Card>
      </div>

      <Collapse
        size="small"
        style={{ marginTop: 16, background: '#ffffff', borderColor: '#e5eaf2', borderRadius: 10 }}
        items={[
          {
            key: 'api',
            label: <span style={{ fontWeight: 500 }}>Lua 钩子与内置 API 速查</span>,
            children: (
              <Row gutter={[16, 12]} style={{ fontSize: 13 }}>
                <Col xs={24} md={8}>
                  <Typography.Text strong>6 大事件钩子（on(event, fn)）：</Typography.Text>
                  <ul style={{ paddingLeft: 18, margin: '6px 0 0', lineHeight: 1.8 }}>
                    <li><code>monster_drop(player, monster, ctx)</code></li>
                    <li><code>monster_kill(player, monster, base_exp)</code></li>
                    <li><code>use_item(player, item)</code></li>
                    <li><code>player_levelup(player, old_lv, new_lv)</code></li>
                    <li><code>player_login(player)</code></li>
                    <li><code>monster_ai(monster, target, dist, now)</code></li>
                  </ul>
                </Col>
                <Col xs={24} md={8}>
                  <Typography.Text strong>world 与 ctx：</Typography.Text>
                  <ul style={{ paddingLeft: 18, margin: '6px 0 0', lineHeight: 1.8 }}>
                    <li><code>world.broadcast(msg)</code> / <code>world.rand(a, b)</code></li>
                    <li><code>world.spawn_monster(map, x, y, name)</code></li>
                    <li><code>world.get_var(k)</code> / <code>set_var</code> / <code>inc_var</code></li>
                    <li><code>ctx:add_item(name, cnt, bcast)</code></li>
                    <li><code>ctx:add_pool(entries, rolls)</code></li>
                    <li><code>ctx:remove_item</code> / <code>clear</code> / <code>has_item</code></li>
                  </ul>
                </Col>
                <Col xs={24} md={8}>
                  <Typography.Text strong>player 与 monster：</Typography.Text>
                  <ul style={{ paddingLeft: 18, margin: '6px 0 0', lineHeight: 1.8 }}>
                    <li><code>player:msg</code> / <code>player:green_msg</code></li>
                    <li><code>player:give_item</code> / <code>take_item</code> / <code>has_item</code></li>
                    <li><code>player:add_gold</code> / <code>add_exp</code> / <code>teleport</code></li>
                    <li><code>player:summon_pet</code> / <code>upgrade_pets</code></li>
                    <li><code>monster:heal</code> / <code>set_speed</code> / <code>spawn_minion</code></li>
                    <li><code>monster:get_var</code> / <code>set_var</code></li>
                  </ul>
                </Col>
              </Row>
            ),
          },
        ]}
      />
    </div>
  );
};
