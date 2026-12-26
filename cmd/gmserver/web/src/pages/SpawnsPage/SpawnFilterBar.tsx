import React from 'react';
import { Button, Input, Select, Space, Switch, Typography } from 'antd';
import { ClearOutlined, ColumnWidthOutlined, PlusOutlined } from '@ant-design/icons';

interface SpawnFilterBarProps {
  mapFilter: string;
  onMapFilterChange: (val: string) => void;
  monsterFilter: string;
  onMonsterFilterChange: (val: string) => void;
  onlyChanged: boolean;
  onOnlyChangedChange: (val: boolean) => void;
  mapOptions: Array<{ value: string; label: string }>;
  filteredCount: number;
  pendingCount: number;
  disabled: boolean;
  onOpenAdd: () => void;
  onOpenBatch: () => void;
  onClearFilters: () => void;
}

export const SpawnFilterBar: React.FC<SpawnFilterBarProps> = ({
  mapFilter,
  onMapFilterChange,
  monsterFilter,
  onMonsterFilterChange,
  onlyChanged,
  onOnlyChangedChange,
  mapOptions,
  filteredCount,
  pendingCount,
  disabled,
  onOpenAdd,
  onOpenBatch,
  onClearFilters,
}) => {
  const hasFilter = Boolean(mapFilter || monsterFilter.trim() || onlyChanged);

  return (
    <div
      style={{
        display: 'flex',
        flexWrap: 'wrap',
        alignItems: 'center',
        justifyContent: 'space-between',
        gap: 12,
        marginBottom: 12,
      }}
    >
      <Space wrap size={10}>
        <Select
          allowClear
          showSearch
          optionFilterProp="label"
          placeholder="筛选地图（支持中文/编号）"
          style={{ width: 240 }}
          value={mapFilter || undefined}
          onChange={(val) => onMapFilterChange(val || '')}
          options={mapOptions}
        />
        <Input.Search
          allowClear
          placeholder="搜索怪物名称"
          style={{ width: 210 }}
          value={monsterFilter}
          onChange={(e) => onMonsterFilterChange(e.target.value)}
        />
        <Space size={6}>
          <Switch
            size="small"
            checked={onlyChanged}
            onChange={onOnlyChangedChange}
          />
          <Typography.Text style={{ fontSize: 13 }}>
            仅看未保存变更{pendingCount > 0 ? `（${pendingCount}）` : ''}
          </Typography.Text>
        </Space>
        {hasFilter && (
          <Button type="link" size="small" icon={<ClearOutlined />} onClick={onClearFilters}>
            重置筛选
          </Button>
        )}
      </Space>

      <Space wrap size={8}>
        <Button
          icon={<ColumnWidthOutlined />}
          disabled={disabled || filteredCount === 0}
          onClick={onOpenBatch}
        >
          批量调整（{filteredCount} 条）
        </Button>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={disabled}
          onClick={onOpenAdd}
        >
          新增刷新点
        </Button>
      </Space>
    </div>
  );
};
