import React, { useCallback, useEffect, useState } from 'react';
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
  Typography,
} from 'antd';
import { DeleteOutlined, PlusOutlined, SaveOutlined } from '@ant-design/icons';
import { gmApi } from '../api/gm';
import type { ScriptSummary } from '../api/types';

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
  const { message } = App.useApp();
  const [scripts, setScripts] = useState<ScriptSummary[]>([]);
  const [currentName, setCurrentName] = useState('');
  const [content, setContent] = useState('');
  const [isNew, setIsNew] = useState(false);
  const [busy, setBusy] = useState(false);

  const loadList = useCallback(async () => {
    try {
      const data = await gmApi.listScripts();
      setScripts(data.scripts || []);
    } catch (err) {
      message.error(`加载脚本列表失败：${(err as Error).message}`);
    }
  }, [message]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const openScript = async (name: string) => {
    try {
      const data = await gmApi.getScript(name);
      setCurrentName(data.name);
      setContent(data.content || '');
      setIsNew(false);
    } catch (err) {
      message.error(`读取脚本失败：${(err as Error).message}`);
    }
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
      await loadList();
      if (res.data.reloadError) {
        message.error(`脚本已写入磁盘，但热重载报错：${res.data.reloadError}`, 6);
      } else {
        message.success(res.data.applied ? '脚本已保存并热重载生效！' : '脚本已保存（待开服加载）。');
      }
    } catch (err) {
      message.error(`保存脚本失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  }, [currentName, content, loadList, message]);

  const handleDelete = async () => {
    if (!currentName || isNew) return;
    setBusy(true);
    try {
      const res = await gmApi.deleteScript(currentName);
      setCurrentName('');
      setContent('');
      setIsNew(false);
      await loadList();
      message.success(res.applied ? '已删除脚本并热重载 Lua 引擎。' : '已删除脚本。');
    } catch (err) {
      message.error(`删除失败：${(err as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const active = isNew || currentName !== '';

  return (
    <div>
      <div className="page-header-row">
        <div>
          <Typography.Title level={3} className="page-title">
            Lua 后置脚本编辑器
          </Typography.Title>
          <Typography.Paragraph className="page-desc">
            在线编写、保存并原子热重载 serverconfig/scripts/*.lua；支持 Tab 缩进与 Ctrl+S 快捷保存。
          </Typography.Paragraph>
        </div>
      </div>

      <div className="split-editor-grid">
        <Card
          size="small"
          title={`脚本文件 (${scripts.length})`}
          extra={
            <Button
              size="small"
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => {
                setIsNew(true);
                setCurrentName('01_gameplay.lua');
                setContent(TEMPLATES.drop);
              }}
            >
              新建
            </Button>
          }
        >
          <div className="editor-list-scroll">
            {scripts.length === 0 ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无 Lua 脚本" />
            ) : (
              scripts.map((s) => (
                <button
                  key={s.name}
                  type="button"
                  className={`editor-list-item${!isNew && currentName === s.name ? ' active' : ''}`}
                  onClick={() => void openScript(s.name)}
                >
                  <span>{s.name}</span>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {s.size} B
                  </Typography.Text>
                </button>
              ))
            )}
          </div>
        </Card>

        <Card
          size="small"
          title={
            <Space wrap>
              <Input
                size="small"
                style={{ width: 220 }}
                placeholder="脚本文件名，如 01_drops.lua"
                disabled={!active}
                readOnly={!isNew}
                value={currentName}
                onChange={(e) => setCurrentName(e.target.value)}
              />
              <Select
                size="small"
                placeholder="插入常用模板…"
                style={{ width: 180 }}
                disabled={!active}
                value={undefined}
                options={[
                  { value: 'drop', label: '爆率保底 + 权重池模板' },
                  { value: 'item', label: '自定义礼包/卷轴模板' },
                  { value: 'boss', label: 'Boss 半血狂暴 + 召唤模板' },
                  { value: 'kill', label: '击杀经验加成 + 升级送礼' },
                ]}
                onChange={(k: string) => {
                  const tpl = TEMPLATES[k];
                  if (tpl) setContent((prev) => (prev ? `${prev}\n${tpl}` : tpl));
                }}
              />
            </Space>
          }
          extra={
            <Space>
              {!isNew && currentName && (
                <Popconfirm title={`确定删除脚本 ${currentName} 吗？`} onConfirm={handleDelete}>
                  <Button size="small" danger icon={<DeleteOutlined />} disabled={busy}>删除</Button>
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
            <Empty description="请在左侧选择脚本，或点击「新建」创建" />
          ) : (
            <Input.TextArea
              className="code-textarea"
              rows={20}
              spellCheck={false}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Tab') {
                  e.preventDefault();
                  const target = e.currentTarget;
                  const start = target.selectionStart;
                  const end = target.selectionEnd;
                  const next = `${content.slice(0, start)}  ${content.slice(end)}`;
                  setContent(next);
                  requestAnimationFrame(() => {
                    target.selectionStart = target.selectionEnd = start + 2;
                  });
                } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                  e.preventDefault();
                  void handleSave();
                }
              }}
            />
          )}
        </Card>
      </div>

      <Collapse
        size="small"
        style={{ marginTop: 16 }}
        items={[
          {
            key: 'api',
            label: 'Lua 钩子与内置 API 速查',
            children: (
              <Row gutter={[16, 12]} style={{ fontSize: 13 }}>
                <Col xs={24} md={8}>
                  <Typography.Text strong>6 大事件钩子（on(event, fn)）：</Typography.Text>
                  <ul style={{ paddingLeft: 18, margin: '6px 0 0' }}>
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
                  <ul style={{ paddingLeft: 18, margin: '6px 0 0' }}>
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
                  <ul style={{ paddingLeft: 18, margin: '6px 0 0' }}>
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
